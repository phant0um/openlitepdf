// Package store guarda, no disco, os backups de um Documento antes do primeiro save
// (AC4.4 e AC4.13). Fica fora do domínio de propósito: resolve caminho, toca disco e
// mexe em permissão, e o domínio não pode fazer nenhuma dessas coisas.
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

// MaxBackups é o teto de backups por Documento. Sem teto, cada save somaria um PDF
// inteiro ao disco do usuário para sempre; ao passar, sai o backup mais antigo.
const MaxBackups = 5

// maxCollisions limita quantos backups podem cair no mesmo instante de relógio. Passou
// disso, algo está errado (loop, relógio parado), e é melhor falhar do que girar sem fim.
const maxCollisions = 999

// backupNameRe casa só o nome final de um backup. A rotação usa este padrão para
// escolher o que conta: .tmp parcial e arquivo estranho não entram na contagem, então
// não empurram um backup bom para fora nem somem com ele.
var backupNameRe = regexp.MustCompile(`^\d{8}T\d{6}\.\d{9}Z(_\d{3})?\.pdf$`)

// Canonical devolve o caminho que identifica o Documento no disco. Resolve symlinks
// porque o mesmo arquivo pode ser aberto por dois caminhos (o real e um atalho), e os
// dois precisam cair no mesmo subdiretório de backup. Só aceita arquivo regular: um
// diretório ou um caminho inexistente não é Documento e não deve gerar backup.
func Canonical(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("caminho absoluto de %s: %w", path, err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("resolver symlinks de %s: %w", path, err)
	}
	fi, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("verificar %s: %w", path, err)
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%s não é arquivo regular", path)
	}
	return resolved, nil
}

// DefaultRoot monta a raiz dos backups, no mesmo padrão de readstate.DefaultPath.
// Usa os.UserHomeDir e não ~ literal, porque o teste troca HOME por um diretório
// temporário e precisa que a raiz acompanhe essa troca.
func DefaultRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("pasta pessoal: %w", err)
	}
	return filepath.Join(home, "Library", "Application Support", "OpenLitePDF"), nil
}

// BackupDir devolve o subdiretório de um Documento: root/backups/<sha256 do caminho
// canônico em hex>. Usa o hash inteiro (64 hex), igual a keyFor do readstate: o nome
// da pasta não revela qual PDF era, e o mesmo caminho sempre cai na mesma pasta.
func BackupDir(root, canonical string) string {
	sum := sha256.Sum256([]byte(canonical))
	return filepath.Join(root, "backups", hex.EncodeToString(sum[:]))
}

// Backup copia o original do Documento para o subdiretório dele e devolve o caminho do
// backup criado. Em caso de erro devolve string vazia, exceto se o backup já foi
// publicado e só a rotação falhou: aí devolve o caminho junto com o erro.
//
// Os retornos são nomeados porque o defer que limpa o temporário lê o err da função:
// com retorno anônimo, um return que não atribui err deixaria o defer sem saber do erro.
func Backup(root, canonical string, now time.Time) (out string, err error) {
	// Abre o original antes de criar qualquer pasta. Assim, original ausente falha sem
	// deixar diretório vazio para trás, e o erro aparece na causa e não no MkdirAll.
	src, err := os.Open(canonical)
	if err != nil {
		return "", fmt.Errorf("abrir original: %w", err)
	}
	defer func() { _ = src.Close() }()

	fi, err := src.Stat()
	if err != nil {
		return "", fmt.Errorf("verificar original: %w", err)
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("original %s não é arquivo regular", canonical)
	}

	dir := BackupDir(root, canonical)
	for _, d := range []string{root, filepath.Join(root, "backups"), dir} {
		if err := mkdirPrivate(d); err != nil {
			return "", err
		}
	}

	// Temporário no MESMO diretório do destino: rename e link só são atômicos dentro de
	// um mesmo sistema de arquivos. Se o temporário ficasse em /tmp, a publicação
	// poderia virar cópia e não ficaria atômica.
	tmp, err := os.CreateTemp(dir, ".backup-*.tmp")
	if err != nil {
		return "", fmt.Errorf("criar temporário do backup: %w", err)
	}
	tmpPath := tmp.Name()
	// Qualquer erro daqui para baixo apaga o temporário. O WHY: backup parcial nunca
	// pode sobrar com cara de backup; o nome .tmp até o exclui da rotação, mas limpar
	// evita lixo com cópia de PDF no disco.
	defer func() {
		if err != nil {
			_ = os.Remove(tmpPath)
		}
	}()

	// CreateTemp já cria com 0600, mas o umask pode só estreitar, nunca alargar. O
	// Chmod explícito deixa o modo fixo independentemente do ambiente.
	if err = tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("permissão do temporário: %w", err)
	}
	if err = copyDurable(tmp, src); err != nil {
		return "", fmt.Errorf("copiar original: %w", err)
	}

	dst, err := publish(dir, tmpPath, now)
	if err != nil {
		return "", err
	}

	// Remover o temporário depois de publicar: o nome final já aponta para o mesmo
	// conteúdo (link duro), então o .tmp é só uma entrada extra a tirar.
	if err = os.Remove(tmpPath); err != nil {
		return dst, fmt.Errorf("remover temporário do backup: %w", err)
	}

	if err = rotate(dir, filepath.Base(dst)); err != nil {
		return dst, err
	}
	return dst, nil
}

// mkdirPrivate cria o diretório com 0700 e aperta o modo depois. O WHY do Chmod: MkdirAll
// aplica o umask ao criar e não mexe em diretório que já existe. Sem o Chmod, uma
// pasta `backups` com 0755 criada antes ficaria aberta para outros usuários.
func mkdirPrivate(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("criar %s: %w", dir, err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("permissão de %s: %w", dir, err)
	}
	return nil
}

// copyDurable copia, força o conteúdo ao disco e fecha. O Sync vem antes do rename/link
// para que um crash logo após o backup não deixe um arquivo publicado com zeros no lugar
// do PDF. O Close é sempre chamado, mesmo se a cópia falhar, para não vazar o descritor.
// Mutante equivalente conhecido: tirar o Sync passa nos testes, porque provar durabilidade
// exige derrubar a máquina no meio do save. O Sync fica por contrato (constitution §5).
func copyDurable(dst *os.File, src io.Reader) error {
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		return err
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		return err
	}
	return dst.Close()
}

// publish dá ao temporário o nome final sem nunca sobrescrever um backup existente.
// Usa os.Link e não os.Rename: rename substitui o destino em silêncio, e dois saves no
// mesmo instante perderiam um backup. Link falha com EEXIST quando o nome já existe, e
// aí o loop tenta o próximo sufixo.
//
// Nome: <instante UTC>.pdf, e na colisão <instante>_001.pdf, _002.pdf... O separador é
// "_" e não "-" de propósito: na ordenação lexicográfica "." (0x2E) vem antes de "-"
// (0x2D), então "-001" sairia ANTES do backup base e a ordem de criação quebraria. "_"
// (0x5F) vem depois de ".", então o backup base sempre ordena primeiro. Largura fixa de
// 3 dígitos mantém _009 antes de _010.
func publish(dir, tmpPath string, now time.Time) (string, error) {
	base := now.UTC().Format("20060102T150405.000000000Z")
	for i := 0; i <= maxCollisions; i++ {
		name := base + ".pdf"
		if i > 0 {
			name = fmt.Sprintf("%s_%03d.pdf", base, i)
		}
		final := filepath.Join(dir, name)
		err := os.Link(tmpPath, final)
		if err == nil {
			return final, nil
		}
		// Só EEXIST justifica tentar outro sufixo. Qualquer outro erro (disco cheio,
		// permissão) para na hora, senão o loop mascararia a causa real.
		if !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("publicar backup: %w", err)
		}
	}
	return "", fmt.Errorf("publicar backup: mais de %d backups no mesmo instante", maxCollisions)
}

// rotate apaga os backups mais antigos até sobrarem MaxBackups. Só conta arquivo regular
// que casa o padrão de nome; o resto do diretório fica intocado. A ordem é a do nome, e
// o nome já é ordenável pelo tempo, então ordenar strings basta.
//
// keep é o backup recém-publicado e nunca sai. WHY (achado da revisão T033): o nome vem
// do relógio, e relógio volta (ajuste de NTP, data trocada à mão). Com o relógio atrasado,
// o backup novo ordena como o mais antigo, e sem esta exceção a rotação o apagaria logo
// depois de criar. O save seguiria sem backup do estado atual, que é o que o AC4.4 proíbe.
// Com a exceção, sai o mais antigo entre os outros.
func rotate(dir, keep string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("listar backups: %w", err)
	}
	var names []string
	for _, e := range entries {
		if e.Name() == keep || !e.Type().IsRegular() || !backupNameRe.MatchString(e.Name()) {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	// MaxBackups-1 porque keep ficou fora da lista e já ocupa uma das vagas.
	for len(names) > MaxBackups-1 {
		old := filepath.Join(dir, names[0])
		if err := os.Remove(old); err != nil {
			return fmt.Errorf("apagar backup antigo: %w", err)
		}
		names = names[1:]
	}
	return nil
}

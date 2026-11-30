package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
	"testing"
	"time"
)

// instante fixo para os testes que não dependem de ordem entre saves.
var instante = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

// writeFile grava conteúdo num arquivo do teste; qualquer falha para o teste na hora,
// porque sem o arquivo nenhuma asserção abaixo significa alguma coisa.
func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("gravar %s: %v", path, err)
	}
}

// mustMode confere o modo de permissão, ignorando os bits de tipo do FileMode.
func mustMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if got := fi.Mode().Perm(); got != want {
		t.Errorf("%s: modo %o, quer %o", path, got, want)
	}
}

// names lista os nomes do diretório já ordenados pela ordem de leitura do Go.
func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("listar %s: %v", dir, err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// backupNames devolve só os arquivos que a rotação enxerga (casam o padrão de backup),
// para o teste contar backups sem contar lixo.
func backupNames(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for _, n := range names(t, dir) {
		if backupNameRe.MatchString(n) {
			out = append(out, n)
		}
	}
	return out
}

// TestBackupCaminhoPadraoEmHOMETemporario cobre AC4.4: com HOME trocado, o backup cai
// em ~/Library/Application Support/OpenLitePDF/backups/<sha256>/ com os modos da spec.
func TestBackupCaminhoPadraoEmHOMETemporario(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	root, err := DefaultRoot()
	if err != nil {
		t.Fatalf("DefaultRoot: %v", err)
	}
	wantRoot := filepath.Join(home, "Library", "Application Support", "OpenLitePDF")
	if root != wantRoot {
		t.Fatalf("DefaultRoot = %q, quer %q", root, wantRoot)
	}

	doc := filepath.Join(t.TempDir(), "doc.pdf")
	original := []byte("%PDF-1.4\n\x00\x01\xffbytes binários\n%%EOF\n")
	writeFile(t, doc, original)
	canon, err := Canonical(doc)
	if err != nil {
		t.Fatalf("Canonical: %v", err)
	}

	dst, err := Backup(root, canon, instante)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}

	sum := sha256.Sum256([]byte(canon))
	wantDir := filepath.Join(root, "backups", hex.EncodeToString(sum[:]))
	if filepath.Dir(dst) != wantDir {
		t.Fatalf("backup em %q, quer dentro de %q", dst, wantDir)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("ler backup: %v", err)
	}
	if !bytes.Equal(got, original) {
		t.Errorf("conteúdo do backup difere do original (%d x %d bytes)", len(got), len(original))
	}
	mustMode(t, root, 0o700)
	mustMode(t, filepath.Join(root, "backups"), 0o700)
	mustMode(t, wantDir, 0o700)
	mustMode(t, dst, 0o600)
}

// TestBackupFixaModoSobUmaskPermissivo cobre o Chmod explícito. A pasta `backups` é
// criada com 0755 ANTES; com umask 0, só o Chmod pode trazê-la para 0700. A pré-condição
// 0755 é o negativo plantado: sem ela, o teste passaria mesmo sem o Chmod.
func TestBackupFixaModoSobUmaskPermissivo(t *testing.T) {
	old := syscall.Umask(0)
	defer syscall.Umask(old)

	base := t.TempDir()
	root := filepath.Join(base, "OpenLitePDF")
	backups := filepath.Join(root, "backups")
	if err := os.MkdirAll(backups, 0o755); err != nil {
		t.Fatalf("pré-criar backups: %v", err)
	}
	if err := os.Chmod(backups, 0o755); err != nil {
		t.Fatalf("chmod pré-criado: %v", err)
	}
	mustMode(t, backups, 0o755)

	doc := filepath.Join(base, "doc.pdf")
	writeFile(t, doc, []byte("conteúdo"))
	canon, err := Canonical(doc)
	if err != nil {
		t.Fatalf("Canonical: %v", err)
	}

	dst, err := Backup(root, canon, instante)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	mustMode(t, root, 0o700)
	mustMode(t, backups, 0o700)
	mustMode(t, BackupDir(root, canon), 0o700)
	mustMode(t, dst, 0o600)
}

// TestRotacaoSeisSavesSeguidosMantemCinco cobre AC4.13: seis saves com instantes
// crescentes deixam exatamente cinco arquivos; o primeiro conteúdo sai e o último fica.
func TestRotacaoSeisSavesSeguidosMantemCinco(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	doc := filepath.Join(base, "doc.pdf")
	canon := mustCanonical(t, doc, []byte("v0"))

	for i := 0; i < 6; i++ {
		writeFile(t, doc, []byte(fmt.Sprintf("v%d", i)))
		if _, err := Backup(root, canon, instante.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatalf("Backup %d: %v", i, err)
		}
	}

	dir := BackupDir(root, canon)
	files := backupNames(t, dir)
	if len(files) != MaxBackups {
		t.Fatalf("%d backups, quer %d", len(files), MaxBackups)
	}
	if got := readAll(t, dir, files); !equalStrings(got, []string{"v1", "v2", "v3", "v4", "v5"}) {
		t.Errorf("conteúdos restantes = %v, quer [v1 v2 v3 v4 v5]", got)
	}
}

// TestRotacaoMesmoInstanteNaoSobrescreve cobre a colisão de nome. Seis saves com o MESMO
// `now` precisam gerar seis arquivos distintos antes da rotação: se algum backup fosse
// sobrescrito, a contagem e a sequência de conteúdos denunciariam.
func TestRotacaoMesmoInstanteNaoSobrescreve(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	doc := filepath.Join(base, "doc.pdf")
	canon := mustCanonical(t, doc, []byte("v0"))

	for i := 0; i < 6; i++ {
		writeFile(t, doc, []byte(fmt.Sprintf("v%d", i)))
		if _, err := Backup(root, canon, instante); err != nil {
			t.Fatalf("Backup %d: %v", i, err)
		}
	}

	dir := BackupDir(root, canon)
	files := backupNames(t, dir)
	if len(files) != MaxBackups {
		t.Fatalf("%d backups, quer %d (sobrescrita reduziria a contagem)", len(files), MaxBackups)
	}
	// A ordem lexicográfica dos nomes precisa coincidir com a ordem de criação, senão a
	// rotação apagaria um backup mais novo.
	if got := readAll(t, dir, files); !equalStrings(got, []string{"v1", "v2", "v3", "v4", "v5"}) {
		t.Errorf("conteúdos = %v, quer [v1 v2 v3 v4 v5] na ordem de criação", got)
	}
}

// TestRotacaoIgnoraArquivosEstranhos cobre o filtro de nome. notas.txt e um temporário
// .backup-x.tmp ficam no subdiretório e não contam no limite; um backup a mais continua
// sendo apagado, e os estranhos continuam lá.
func TestRotacaoIgnoraArquivosEstranhos(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	doc := filepath.Join(base, "doc.pdf")
	canon := mustCanonical(t, doc, []byte("v0"))

	if _, err := Backup(root, canon, instante); err != nil {
		t.Fatalf("Backup inicial: %v", err)
	}
	dir := BackupDir(root, canon)
	writeFile(t, filepath.Join(dir, "notas.txt"), []byte("nota"))
	writeFile(t, filepath.Join(dir, ".backup-x.tmp"), []byte("parcial"))

	for i := 1; i < 6; i++ {
		writeFile(t, doc, []byte(fmt.Sprintf("v%d", i)))
		if _, err := Backup(root, canon, instante.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatalf("Backup %d: %v", i, err)
		}
	}

	if got := len(backupNames(t, dir)); got != MaxBackups {
		t.Errorf("%d backups contados, quer %d", got, MaxBackups)
	}
	all := names(t, dir)
	for _, want := range []string{"notas.txt", ".backup-x.tmp"} {
		if !contains(all, want) {
			t.Errorf("%s foi apagado pela rotação; estranhos não podem sumir", want)
		}
	}
}

// TestCaminhoSymlinkECaminhoRealCaemNoMesmoSubdiretorio cobre AC4.13 para symlinks. Um
// symlink de diretório no meio do caminho e um symlink de arquivo precisam resolver para
// o mesmo canônico, portanto para o mesmo BackupDir.
func TestCaminhoSymlinkECaminhoRealCaemNoMesmoSubdiretorio(t *testing.T) {
	tmp := t.TempDir()
	// t.TempDir fica sob /var, que no macOS é link para /private/var. O canônico sai
	// resolvido, então o esperado também precisa estar resolvido.
	tmpResolved, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		t.Fatalf("resolver tmp: %v", err)
	}

	reale := filepath.Join(tmp, "real")
	if err := os.Mkdir(reale, 0o755); err != nil {
		t.Fatalf("mkdir real: %v", err)
	}
	doc := filepath.Join(reale, "doc.pdf")
	writeFile(t, doc, []byte("conteúdo"))

	atalhoDir := filepath.Join(tmp, "atalho")
	if err := os.Symlink(reale, atalhoDir); err != nil {
		t.Fatalf("symlink de diretório: %v", err)
	}
	atalhoArq := filepath.Join(tmp, "doc-link.pdf")
	if err := os.Symlink(doc, atalhoArq); err != nil {
		t.Fatalf("symlink de arquivo: %v", err)
	}

	cReal, err := Canonical(doc)
	if err != nil {
		t.Fatalf("Canonical real: %v", err)
	}
	cDir, err := Canonical(filepath.Join(atalhoDir, "doc.pdf"))
	if err != nil {
		t.Fatalf("Canonical via symlink de diretório: %v", err)
	}
	cArq, err := Canonical(atalhoArq)
	if err != nil {
		t.Fatalf("Canonical via symlink de arquivo: %v", err)
	}

	wantCanon := filepath.Join(tmpResolved, "real", "doc.pdf")
	if cReal != wantCanon {
		t.Fatalf("Canonical = %q, quer %q", cReal, wantCanon)
	}
	if cDir != cReal || cArq != cReal {
		t.Fatalf("canônicos divergem: real=%q dir=%q arq=%q", cReal, cDir, cArq)
	}

	root := filepath.Join(tmp, "root")
	dReal, err := Backup(root, cReal, instante)
	if err != nil {
		t.Fatalf("Backup real: %v", err)
	}
	dArq, err := Backup(root, cArq, instante.Add(time.Second))
	if err != nil {
		t.Fatalf("Backup via symlink: %v", err)
	}
	if filepath.Dir(dReal) != filepath.Dir(dArq) {
		t.Errorf("subdiretórios divergem: %q x %q", filepath.Dir(dReal), filepath.Dir(dArq))
	}

	// Negativo plantado: symlink para OUTRO arquivo precisa dar subdiretório diferente.
	// Se Canonical não resolvesse symlinks, o caso de arquivo já teria divergido acima;
	// este caso prova que o hash depende do arquivo, e não de qualquer caminho.
	outro := filepath.Join(reale, "outro.pdf")
	writeFile(t, outro, []byte("outro"))
	atalhoOutro := filepath.Join(tmp, "outro-link.pdf")
	if err := os.Symlink(outro, atalhoOutro); err != nil {
		t.Fatalf("symlink para outro: %v", err)
	}
	cOutro, err := Canonical(atalhoOutro)
	if err != nil {
		t.Fatalf("Canonical outro: %v", err)
	}
	if BackupDir(root, cOutro) == BackupDir(root, cReal) {
		t.Error("symlink para outro arquivo caiu no mesmo BackupDir: hash não depende do arquivo")
	}
}

// TestCanonicalRecusaDiretorioEInexistente cobre o erro de Canonical: diretório e caminho
// inexistente não são Documento.
func TestCanonicalRecusaDiretorioEInexistente(t *testing.T) {
	tmp := t.TempDir()
	if _, err := Canonical(tmp); err == nil {
		t.Error("Canonical(diretório) não deu erro")
	}
	if _, err := Canonical(filepath.Join(tmp, "nao-existe.pdf")); err == nil {
		t.Error("Canonical(inexistente) não deu erro")
	}
}

// TestBackupOriginalAusenteFalhaSemArquivo cobre AC4.4 no caso de erro: original ausente
// falha e o subdiretório não ganha nenhum backup.
func TestBackupOriginalAusenteFalhaSemArquivo(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "root")
	ausente := filepath.Join(tmp, "nao-existe.pdf")

	if _, err := Backup(root, ausente, instante); err == nil {
		t.Fatal("Backup de original ausente não deu erro")
	}
	dir := BackupDir(root, ausente)
	if _, err := os.Stat(dir); err == nil {
		if got := backupNames(t, dir); len(got) != 0 {
			t.Errorf("subdiretório ganhou backups mesmo com original ausente: %v", got)
		}
	}
}

// TestBackupDirUsaSHA256DoCaminhoCanonico confere o hash contra um caminho literal. O
// hash é calculado aqui, de forma independente, e comparado com o que BackupDir monta.
func TestBackupDirUsaSHA256DoCaminhoCanonico(t *testing.T) {
	const literal = "/Users/exemplo/Documentos/livro.pdf"
	root := "/raiz/de/teste"

	sum := sha256.Sum256([]byte(literal))
	want := filepath.Join(root, "backups", hex.EncodeToString(sum[:]))
	got := BackupDir(root, literal)
	if got != want {
		t.Fatalf("BackupDir = %q, quer %q", got, want)
	}
	if n := len(filepath.Base(got)); n != 64 {
		t.Errorf("hash tem %d caracteres, quer 64 (hex completo)", n)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(filepath.Base(got)) {
		t.Errorf("nome do subdiretório %q não é hex minúsculo de 64", filepath.Base(got))
	}
}

// mustCanonical cria o documento com conteúdo inicial e devolve o canônico dele. Juntar
// as duas coisas num helper evita o teste esquecer de criar o arquivo antes do Canonical.
func mustCanonical(t *testing.T, doc string, conteudo []byte) string {
	t.Helper()
	writeFile(t, doc, conteudo)
	canon, err := Canonical(doc)
	if err != nil {
		t.Fatalf("Canonical: %v", err)
	}
	return canon
}

// readAll lê os arquivos do diretório na ordem dada e devolve os conteúdos como texto.
func readAll(t *testing.T, dir string, files []string) []string {
	t.Helper()
	var out []string
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatalf("ler %s: %v", f, err)
		}
		out = append(out, string(b))
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func contains(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// Relógio que volta: 5 backups com instantes futuros e depois um backup com instante
// anterior. O recém-criado tem de sobreviver, e sai o mais antigo dos outros. Negativo
// plantado é a própria ordem: o backup novo é o primeiro na ordenação por nome, então uma
// rotação que não protege o recém-criado apaga justamente ele.
func TestRotacaoComRelogioAtrasadoPreservaORecemCriado(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	doc := filepath.Join(base, "doc.pdf")
	canon := mustCanonical(t, doc, []byte("v0"))

	for i := 0; i < 5; i++ {
		writeFile(t, doc, []byte(fmt.Sprintf("v%d", i)))
		if _, err := Backup(root, canon, instante.Add(time.Duration(10+i)*time.Second)); err != nil {
			t.Fatalf("Backup %d: %v", i, err)
		}
	}
	writeFile(t, doc, []byte("atual"))
	dst, err := Backup(root, canon, instante)
	if err != nil {
		t.Fatalf("Backup com relógio atrasado: %v", err)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatalf("backup recém-criado sumiu na rotação: %v", err)
	}

	dir := BackupDir(root, canon)
	files := backupNames(t, dir)
	if len(files) != MaxBackups {
		t.Fatalf("%d backups, quer %d", len(files), MaxBackups)
	}
	got := readAll(t, dir, files)
	if !contains(got, "atual") || contains(got, "v0") {
		t.Errorf("conteúdos restantes = %v, quer \"atual\" presente e v0 fora", got)
	}
}

package ui

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"openlitepdf/internal/anotacoes"
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/ui/macbridge"
	"openlitepdf/internal/vault"
)

// Este arquivo é Arquivo > Exportar Anotações… (AC11.7). A regra de montagem do .md fica no domínio
// (ExportaAnotacoes); aqui ficam o nome sugerido, a extensão, a gravação atômica e o fluxo que liga
// o diálogo do sistema ao disco.

// nomePadraoExport monta o nome que o diálogo sugere: "<Documento> - anotações.md".
// HOW tira a extensão do PDF pelo último ponto; sem extensão, o nome inteiro vale.
// WHY limpaNome e o fallback: o nome vem do disco e pode trazer caractere que o diálogo não aceita
// bem, e um nome só de extensão (".pdf") deixaria um arquivo oculto sem nome.
func nomePadraoExport(pdf string) string {
	base := filepath.Base(pdf)
	stem := limpaNome(strings.TrimSuffix(base, filepath.Ext(base)))
	if stem == "" {
		stem = "Documento"
	}
	return stem + " - anotações.md"
}

// limpaNome troca o que não pode ir num nome de arquivo por "_", tira espaço e ponto das pontas e
// corta em 200 runas, para o nome final caber no limite do sistema de arquivos.
// WHY "/" e ":" viram "_": "/" separa caminho e ":" o Finder mostra como "/", então ambos confundem
// quem lê o nome. Controle (quebra de linha, tab) não cabe numa linha do diálogo.
func limpaNome(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '/' || r == ':' || unicode.IsControl(r) {
			return '_'
		}
		return r
	}, s)
	s = strings.Trim(s, " .")
	if rs := []rune(s); len(rs) > 200 {
		s = string(rs[:200])
	}
	return s
}

// garantiaMd põe a extensão .md quando a pessoa digitou outra no diálogo (AC11.7).
// WHY no Go e não no NSSavePanel: a regra fica testável sem AppKit, e o diálogo não precisa de
// allowedFileTypes, que o macOS marca como obsoleto.
func garantiaMd(caminho string) string {
	if strings.EqualFold(filepath.Ext(caminho), ".md") {
		return caminho
	}
	return caminho + ".md"
}

// gravaAtomico grava o texto em caminho sem deixar arquivo parcial (AC11.7).
func gravaAtomico(caminho, texto string) error {
	return gravaAtomicoCom(caminho, func(w io.Writer) error {
		_, err := io.WriteString(w, texto)
		return err
	})
}

// gravaAtomicoCom escreve num temporário no mesmo diretório e só troca pelo nome final com rename.
// WHY o mesmo diretório: rename só é atômico dentro do mesmo sistema de arquivos; um temporário em
// outro disco viraria cópia, e a queda no meio deixaria o arquivo pela metade.
// WHY o escreve é parâmetro: o teste precisa falhar no meio da escrita para provar que nada parcial
// sobra, e isso não dá para forçar pelo caminho normal.
// HOW em falha, o temporário é fechado e removido; o arquivo de destino não foi tocado.
func gravaAtomicoCom(caminho string, escreve func(io.Writer) error) (err error) {
	tmp, err := criaTemporario(filepath.Dir(caminho))
	if err != nil {
		return err
	}
	nome := tmp.Name()
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(nome)
		}
	}()
	if err = escreve(tmp); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	// WHY Chmod só quando o destino existe: a substituição mantém o modo que a pessoa já tinha.
	// Arquivo novo já nasceu com 0666 menos a umask (criaTemporario), sem Chmod fixo que a ignore.
	if info, errStat := os.Stat(caminho); errStat == nil {
		if err = os.Chmod(nome, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return os.Rename(nome, caminho)
}

// finalizaExport leva o texto ao disco só se a pessoa escolheu um caminho. Cancelar devolve
// (false, nil) e não chama grava: nenhum arquivo nasce (AC11.7).
// WHY pede e grava são parâmetros: o teste de cancelar passa um pede que devolve falso e um grava que
// falha se for chamado, sem abrir diálogo nem tocar disco.
func finalizaExport(pede func(nome string) (string, bool), nome, texto string, grava func(caminho, texto string) error) (bool, error) {
	caminho, ok := pede(nome)
	if !ok {
		return false, nil
	}
	destino := garantiaMd(caminho)
	// WHY esta checagem: o NSSavePanel só perguntou sobre o nome que a pessoa viu. Se garantiaMd
	// trocou o caminho ("notas" -> "notas.md") e esse ".md" já existe, a pessoa nunca confirmou
	// essa sobrescrita; o rename a faria em silêncio. Recusar aqui deixa o arquivo como está.
	// HOW Lstat e não Stat: um link simbólico no destino também conta como existente, e o rename
	// o trocaria sem avisar.
	if destino != caminho {
		if _, err := os.Lstat(destino); err == nil {
			return false, errDestinoExiste
		} else if !os.IsNotExist(err) {
			return false, err
		}
	}
	if err := grava(destino, texto); err != nil {
		return false, err
	}
	return true, nil
}

// exportaAnotacoes roda Arquivo > Exportar Anotações… (AC11.7). Roda numa goroutine, com e.mu solto:
// a leitura das linhas passa pelo dono do motor (Faz) e o diálogo é modal na main thread, então
// nenhum dos dois pode esperar a trava.
// HOW as linhas vêm do que está gravado no arquivo, sem pendentes. WHY: é o mesmo conteúdo que o
// `export-annots` da CLI gera, então a UI e a CLI não divergem para o mesmo PDF.
func (e *estado) exportaAnotacoes() {
	e.mu.Lock()
	a := e.anota
	caminho := e.caminhoDoDocumentoLocked()
	e.mu.Unlock()
	if a == nil || caminho == "" {
		return
	}
	linhas, cortou, err := e.leLinhasExport(a.infos)
	if err != nil {
		log.Printf("exporta anotações: %v", err)
		macbridge.Pergunta(Texto("exporta_erro"), Texto("exporta_aviso_botao"))
		return
	}
	meta := domain.MetaExporta{
		Fonte:     filepath.Base(caminho),
		Paginas:   len(a.infos),
		Exportado: time.Now().UTC().Format(time.RFC3339),
	}
	// WHY o mesmo critério da citação: vault achado e PDF dentro dele vira link do Obsidian; o resto
	// sai no formato simples, sem link quebrado.
	if raiz, achou := vault.Acha(caminho); achou {
		if rel, dentro := vault.Relativo(raiz, caminho); dentro {
			meta.RelVault = rel
		}
	}
	texto := domain.ExportaAnotacoes(meta, linhas, cortou)
	gravou, err := finalizaExport(macbridge.SalvaComo, nomePadraoExport(caminho), texto, gravaAtomico)
	if err != nil {
		log.Printf("exporta anotações: %v", err)
		macbridge.Pergunta(Texto("exporta_erro"), Texto("exporta_aviso_botao"))
		return
	}
	// WHY o aviso de corte sai depois de gravado: o arquivo já tem o aviso no corpo (ExportaAnotacoes);
	// este alerta só diz à pessoa, na tela, que a lista parou no teto.
	if gravou && cortou {
		macbridge.Pergunta(Texto("exporta_corte"), Texto("exporta_aviso_botao"))
	}
}

// leLinhasExport lê as linhas do painel pelo motor do render. O corte no teto (ErrAnnotsTruncated) não
// é falha: devolve a lista parcial e marca cortou, como o export da CLI.
func (e *estado) leLinhasExport(infos []engine.PageInfo) ([]domain.PanelRow, bool, error) {
	var linhas []domain.PanelRow
	err := e.rend.Faz(func(eng engine.Engine) error {
		var err error
		linhas, err = anotacoes.Linhas(eng, infos, nil)
		return err
	})
	if errors.Is(err, engine.ErrAnnotsTruncated) {
		return linhas, true, nil
	}
	return linhas, false, err
}

// errDestinoExiste é o erro de finalizaExport quando garantiaMd trocou o caminho e o destino novo já
// existe. WHY um erro próprio: a UI mostra o aviso de erro e a mensagem deixa claro que nada foi
// sobrescrito.
var errDestinoExiste = errors.New("exporta anotações: o arquivo .md já existe; nada foi sobrescrito")

// criaTemporario cria ".export-<aleatório>.tmp" no diretório do destino com modo 0666.
// WHY não os.CreateTemp: ele fixa 0600, e trocar depois exige saber a umask. Ler a umask em Go só
// dá com syscall.Umask, que troca a umask do processo inteiro por um instante: outra goroutine que
// criasse arquivo nesse instante sairia sem a proteção da umask. Com OpenFile(0666) o próprio kernel
// aplica a umask na criação, sem janela nenhuma.
// HOW O_EXCL garante que nunca abrimos um arquivo que já existe (nem um link plantado ali); em
// colisão de nome, tenta outro aleatório.
func criaTemporario(dir string) (*os.File, error) {
	for range 100 {
		var b [8]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, err
		}
		nome := filepath.Join(dir, ".export-"+hex.EncodeToString(b[:])+".tmp")
		f, err := os.OpenFile(nome, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return f, err
	}
	return nil, errors.New("exporta anotações: não achei nome livre para o temporário")
}

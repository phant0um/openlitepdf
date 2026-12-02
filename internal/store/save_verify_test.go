package store

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"openlitepdf/internal/engine"
)

// vfLista é o motor falso da conferência: conta páginas e anotações pelo texto do arquivo, para
// o teste planta o que quer no temporário sem precisar de um PDF válido nem do PDFium.
type vfLista struct {
	paginas int
	anots   int
}

func (l vfLista) Annotations(int) ([]engine.AnnotInfo, error) {
	return make([]engine.AnnotInfo, l.anots), nil
}

func (l vfLista) PageInfo(int) (engine.PageInfo, error) { return engine.PageInfo{}, nil }

func (l vfLista) PageCount() (int, error) { return l.paginas, nil }

// vfInspector conta "/Type /Page" e "/Annot" no conteúdo lido. WHY ler tudo: o Inspector real
// também lê o documento inteiro para o PDFium, então o fake cobre o mesmo caminho de leitura.
func vfInspector(t *testing.T) Inspector {
	t.Helper()
	return func(_ context.Context, r io.ReadSeeker) (AnnotLister, func() error, error) {
		data, err := io.ReadAll(r)
		if err != nil {
			return nil, nil, err
		}
		s := string(data)
		l := vfLista{paginas: strings.Count(s, "/Type /Page"), anots: strings.Count(s, "/Annot")}
		return l, func() error { return nil }, nil
	}
}

// vfOriginal tem uma página e nenhuma anotação: a base que o worker estende.
var vfOriginal = []byte("%PDF-1.4\n/Type /Page\n%%EOF\n")

func vfSaver(t *testing.T, root string, w *svWriter) Saver {
	s := svSaver(t, root, w)
	s.Verify = vfInspector(t)
	return s
}

// F-12 positivo: incremento com uma anotação a mais, mesma página, passa e publica.
func TestVerificaIncrementoValidoPublica(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", vfOriginal)
	w := &svWriter{cuida: svIncremento([]byte("/Annot\n%%EOF\n"))}

	if _, err := vfSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReq); err != nil {
		t.Fatalf("Save: %v", err)
	}
	novo, _ := os.ReadFile(p)
	if !strings.Contains(string(novo), "/Annot") {
		t.Fatal("o arquivo publicado não tem a anotação")
	}
}

// F-12 negativo plantado: o worker diz ok mas não gravou anotação nenhuma. A conferência tem
// de reprovar, o original ficar igual e o temporário sair.
func TestVerificaSemAnotacaoRecusaENaoRenomeia(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", vfOriginal)
	sha := svSHA(t, p)
	w := &svWriter{cuida: svIncremento([]byte("lixo\n%%EOF\n"))}

	_, err := vfSaver(t, root, w).Save(context.Background(), p, sha, svReq)
	if !errors.Is(err, ErrVerificacaoTemporario) {
		t.Fatalf("erro = %v; quer ErrVerificacaoTemporario", err)
	}
	if svSHA(t, p) != sha {
		t.Fatal("o original mudou apesar da verificação reprovar")
	}
	if tmps := svTemporarios(t, dir); len(tmps) != 0 {
		t.Fatalf("temporário sobrando: %v", tmps)
	}
}

// F-12 negativo: o worker gravou duas anotações (contagem +2). Também reprova: +1 exato.
func TestVerificaDuasAnotacoesRecusa(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", vfOriginal)
	w := &svWriter{cuida: svIncremento([]byte("/Annot /Annot\n%%EOF\n"))}

	if _, err := vfSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReq); !errors.Is(err, ErrVerificacaoTemporario) {
		t.Fatalf("erro = %v; quer ErrVerificacaoTemporario", err)
	}
}

// F-13 negativo: no caminho incremental o worker acrescentou uma página. O original não é mais
// o mesmo documento, então a conferência de páginas reprova mesmo com a anotação presente.
func TestVerificaPaginaExtraRecusaNoIncremento(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", vfOriginal)
	w := &svWriter{cuida: svIncremento([]byte("/Type /Page /Annot\n%%EOF\n"))}

	if _, err := vfSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReq); !errors.Is(err, ErrVerificacaoTemporario) {
		t.Fatalf("erro = %v; quer ErrVerificacaoTemporario", err)
	}
}

// F-12 no ramo de reescrita: com consentimento, a reescrita precisa ter a anotação, não só bytes.
func TestVerificaReescritaSemAnotacaoRecusa(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", vfOriginal)
	w := &svWriter{cuida: svReescrita([]byte("%PDF-1.4\n/Type /Page\n%%EOF\n")), reescreve: true}

	if _, err := vfSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReqReescrita()); !errors.Is(err, ErrVerificacaoTemporario) {
		t.Fatalf("erro = %v; quer ErrVerificacaoTemporario", err)
	}
}

// F-12 positivo no ramo de reescrita: a reescrita com a anotação certa publica.
func TestVerificaReescritaComAnotacaoPublica(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", vfOriginal)
	w := &svWriter{cuida: svReescrita([]byte("%PDF-1.4\n/Type /Page\n/Annot\n%%EOF\n")), reescreve: true}

	if _, err := vfSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReqReescrita()); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

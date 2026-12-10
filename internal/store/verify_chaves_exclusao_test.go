package store

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/worker"
)

// Achado T407-1: a conferência da exclusão só contava anotações. Um temporário que tira a anotação
// ERRADA e mantém a contagem certa passava. Estes testes usam um documento de texto em que cada
// anotação tem id e retângulo, e um incremento "DEL id" a remove. Assim o teste controla exatamente
// qual anotação saiu, e o motor falso devolve as mesmas coordenadas que o PDFium devolveria.

// exTexto é o texto de todas as notas do teste. WHY um só: a geometria (Rect) é o que separa A de B.
const exTexto = "nota"

// exAnot é uma anotação do documento de teste: id para o DEL, subtipo e Rect.
// WHY Rect e não Quads: a chave de nota (Text) usa o Rect (domain.NoteRect), que é o caso mais simples.
type exAnot struct {
	id      int
	subtype string
	rect    [4]float64
}

// exLista lê as anotações que sobram depois dos DEL do arquivo. Formato de cada linha:
// "ANOT <id> <Subtype> x0 y0 x1 y1" e "DEL <id>". WHY texto e não PDF: o teste fixa a remoção, e o
// pdfcpu/PDFium ficam de fora (o store não os importa).
type exLista struct {
	anots []exAnot
}

func (l exLista) Annotations(int) ([]engine.AnnotInfo, error) {
	out := make([]engine.AnnotInfo, 0, len(l.anots))
	for _, a := range l.anots {
		out = append(out, engine.AnnotInfo{
			Page:    1,
			Subtype: a.subtype,
			// WHY Contents fixo: a nota exige texto no pedido, e a chave compara o texto dos dois lados.
			Contents: exTexto,
			Rect:     domain.Rect{X0: a.rect[0], Y0: a.rect[1], X1: a.rect[2], Y1: a.rect[3]},
		})
	}
	return out, nil
}

func (l exLista) PageInfo(int) (engine.PageInfo, error) {
	return engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}}, nil
}

func (l exLista) PageCount() (int, error) { return 1, nil }

// exInspector lê o arquivo inteiro e aplica as linhas ANOT e DEL. WHY ler tudo: o Inspector real também
// lê o documento para o PDFium, e a prova de prefixo do Save depende do conteúdo gravado.
func exInspector(t *testing.T) Inspector {
	t.Helper()
	return func(_ context.Context, r io.ReadSeeker) (AnnotLister, func() error, error) {
		data, err := io.ReadAll(r)
		if err != nil {
			return nil, nil, err
		}
		anots := map[int]exAnot{}
		var ordem []int
		removidos := map[int]bool{}
		sc := bufio.NewScanner(strings.NewReader(string(data)))
		for sc.Scan() {
			campos := strings.Fields(sc.Text())
			if len(campos) == 0 {
				continue
			}
			switch campos[0] {
			case "ANOT":
				id, _ := strconv.Atoi(campos[1])
				a := exAnot{id: id, subtype: campos[2]}
				for i := 0; i < 4; i++ {
					a.rect[i], _ = strconv.ParseFloat(campos[3+i], 64)
				}
				if _, ja := anots[id]; !ja {
					ordem = append(ordem, id)
				}
				anots[id] = a
			case "DEL":
				id, _ := strconv.Atoi(campos[1])
				removidos[id] = true
			}
		}
		var vivas []exAnot
		for _, id := range ordem {
			if !removidos[id] {
				vivas = append(vivas, anots[id])
			}
		}
		return exLista{anots: vivas}, func() error { return nil }, nil
	}
}

// exOriginal tem duas notas no mesmo documento: A (alvo da exclusão no teste) e B (outra nota).
// WHY Rects distintos: se as duas tivessem a mesma geometria, a escolha errada não mudaria a chave.
var exOriginal = []byte("%PDF-1.4\n/Type /Page\n" +
	"ANOT 1 Text 100 680 120 700\n" + // A: é a nota pedida (NoteRect de 100,700)
	"ANOT 2 Text 300 680 320 700\n" + // B: outra nota na mesma página
	"%%EOF\n")

// exReq é o pedido de exclusão da nota A: a mesma forma que o app manda (tipo, quads, página).
var exReq = worker.Request{
	Page:    1,
	Type:    "note",
	Quads:   []float64{100, 700, 120, 700, 100, 680, 120, 680},
	Text:    exTexto,
	Date:    "D:20261210120000Z",
	Excluir: true,
}

// exWriter faz o papel do worker: copia o original e acrescenta o incremento que o teste planta.
// removidas é o que o worker declara no Outcome (o delta que a conferência usa).
type exWriter struct {
	incremento string
	removidas  int
}

func (w exWriter) Write(_ context.Context, in, tmp *os.File, _ worker.Request) (worker.Outcome, error) {
	orig, err := io.ReadAll(in)
	if err != nil {
		return worker.Outcome{}, err
	}
	if _, err := tmp.Write(append(append([]byte(nil), orig...), w.incremento...)); err != nil {
		return worker.Outcome{}, err
	}
	return worker.Outcome{Removidas: w.removidas}, nil
}

// exSaver monta o Saver com relógio fixo e a conferência real do store ligada (Verify), como em
// produção. O escritor entra depois, porque cada teste planta um incremento diferente.
func exSaver(t *testing.T, root string, w exWriter) Saver {
	t.Helper()
	s := svSaver(t, root, &svWriter{})
	s.Writer = w
	s.Verify = exInspector(t)
	return s
}

// TestVerificaExclusaoRemoveAnotacaoErradaRecusa: o temporário tira a nota B, mas o worker declara
// Removidas=1 e a contagem (2 -> 1) bate. Só a comparação de chaves vê que a nota pedida (A) ficou e
// a errada saiu. Sem o fix o Save renomeia e a exclusão passa.
func TestVerificaExclusaoRemoveAnotacaoErradaRecusa(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", exOriginal)
	sha := svSHA(t, p)

	s := exSaver(t, root, exWriter{incremento: "DEL 2\n%%EOF\n", removidas: 1})

	_, err := s.Save(context.Background(), p, sha, exReq)
	if !errors.Is(err, ErrVerificacaoTemporario) {
		t.Fatalf("erro = %v; quer ErrVerificacaoTemporario (saiu a nota errada)", err)
	}
	if svSHA(t, p) != sha {
		t.Fatal("o original mudou apesar da conferência reprovar")
	}
}

// TestVerificaExclusaoRemoveAnotacaoCertaPassa: o caso certo. A nota A sai, B fica, Removidas=1.
// Sem este teste o negativo acima poderia ser "verde" por reprovar tudo.
func TestVerificaExclusaoRemoveAnotacaoCertaPassa(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", exOriginal)

	s := exSaver(t, root, exWriter{incremento: "DEL 1\n%%EOF\n", removidas: 1})

	if _, err := s.Save(context.Background(), p, svSHA(t, p), exReq); err != nil {
		t.Fatalf("exclusão certa reprovou: %v", err)
	}
}

// TestVerificaExclusaoComPopupJuntoPassa: a nota A sai junto com o Popup dela (um subtipo Popup
// extra), Removidas=2. O Popup é a única outra anotação que a exclusão pode tirar.
func TestVerificaExclusaoComPopupJuntoPassa(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	orig := append([]byte(nil), exOriginal...)
	orig = append(orig, []byte("ANOT 3 Popup 100 600 200 650\n")...)
	p := svDoc(t, dir, "doc.pdf", orig)

	s := exSaver(t, root, exWriter{incremento: "DEL 1\nDEL 3\n%%EOF\n", removidas: 2})

	if _, err := s.Save(context.Background(), p, svSHA(t, p), exReq); err != nil {
		t.Fatalf("exclusão com Popup reprovou: %v", err)
	}
}

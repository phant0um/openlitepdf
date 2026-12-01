//go:build integration

package pdfium

import (
	"bytes"
	"context"
	"errors"
	"math"
	"testing"

	"openlitepdf/internal/domain"
)

// selLinePDF tem duas linhas de Helvetica 12 pt, uma em y=760 e outra em y=740. Sintético e
// em código, no estilo de probePDF: sem xref certo, o PDFium reconstrói ao abrir.
// WHY duas linhas em y diferentes: a seleção precisa separar linha por linha; uma só não
// provaria a junção com "\n".
const selLinePDF = "%PDF-1.4\n" +
	"1 0 obj << /Type /Catalog /Pages 2 0 R >> endobj\n" +
	"2 0 obj << /Type /Pages /Kids [3 0 R] /Count 1 >> endobj\n" +
	"3 0 obj << /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >> endobj\n" +
	"4 0 obj << /Length 91 >> stream\n" +
	"BT /F1 12 Tf 72 760 Td (primeira linha) Tj ET\nBT /F1 12 Tf 72 740 Td (segunda linha) Tj ET\n" +
	"endstream endobj\n" +
	"5 0 obj << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> endobj\n" +
	"trailer << /Root 1 0 R /Size 6 >>\n%%EOF\n"

// rectQuad converte um retângulo (left, bottom, right, top) no quad de quatro pontos, na
// ordem do QuadPoints do PDF. Um quad de exemplo do que a UI manda ao selecionar.
func rectQuad(l, b, r, t float64) domain.Quad {
	return domain.Quad{l, b, r, b, l, t, r, t}
}

// AC9.8a, caso 1: o retângulo do golden de busca ("termo-conhecido", basic.pdf p2) tem de
// devolver o mesmo texto, sem o espaço final que o PDFium inclui na borda.
func TestSelectionTermoConhecido(t *testing.T) {
	e := openRenderFixture(t, "basic.pdf")
	q := rectQuad(72.17, 759.83, 160.94, 768.62)

	got, err := e.SelectionText(2, []domain.Quad{q})
	if err != nil {
		t.Fatalf("SelectionText: %v", err)
	}
	// O PDFium devolve "termo-conhecido " (o espaço seguinte começa na borda do quad);
	// joinLines tira o espaço do fim da linha, então a seleção sai igual ao termo (AC9.8a).
	if got != "termo-conhecido" {
		t.Fatalf("SelectionText = %q; quer %q", got, "termo-conhecido")
	}
}

// AC9.8a, caso 2: dois quads, um por linha, juntos com "\n". Cada quad cobre só uma linha:
// o de cima vai de 755 a 772 e o de baixo de 735 a 752, sem tocar a outra linha.
func TestSelectionDuasLinhas(t *testing.T) {
	e := newEngine(t)
	if err := e.Open(context.Background(), bytes.NewReader([]byte(selLinePDF))); err != nil {
		t.Fatalf("Open: %v", err)
	}
	quads := []domain.Quad{
		rectQuad(70, 755, 200, 772),
		rectQuad(70, 735, 200, 752),
	}

	got, err := e.SelectionText(1, quads)
	if err != nil {
		t.Fatalf("SelectionText: %v", err)
	}
	if want := "primeira linha\nsegunda linha"; got != want {
		t.Fatalf("SelectionText = %q; quer %q", got, want)
	}
}

// AC9.8a, caso 3: área sem texto devolve "" sem erro. O aviso ao usuário é da UI (T059).
func TestSelectionAreaVazia(t *testing.T) {
	e := openRenderFixture(t, "basic.pdf")

	got, err := e.SelectionText(2, []domain.Quad{rectQuad(300, 300, 350, 320)})
	if err != nil {
		t.Fatalf("SelectionText em área vazia: %v", err)
	}
	if got != "" {
		t.Fatalf("SelectionText em área vazia = %q; quer vazio", got)
	}
}

// AC9.8a, caso 4: página 0 e página acima da contagem caem em ErrPageRange, como nos outros
// métodos. Contrato 1-based: 0 é fora.
func TestSelectionPaginaForaDoIntervalo(t *testing.T) {
	e := openRenderFixture(t, "basic.pdf")
	n, err := e.PageCount()
	if err != nil {
		t.Fatalf("PageCount: %v", err)
	}
	q := []domain.Quad{rectQuad(72, 750, 160, 770)}
	for _, p := range []int{0, n + 1} {
		if _, err := e.SelectionText(p, q); !errors.Is(err, domain.ErrPageRange) {
			t.Errorf("página %d: err = %v; quer ErrPageRange", p, err)
		}
	}
}

// AC8.3, arrasto sobre a primeira linha: de o início da linha e ate depois do fim dela. O quad
// que sai tem de virar, por SelectionText, exatamente o texto da linha. Round trip: o que a UI
// recebe do motor é o que ela manda de volta para copiar ou anotar.
func TestTextQuadsLinhaConhecida(t *testing.T) {
	e := newEngine(t)
	if err := e.Open(context.Background(), bytes.NewReader([]byte(selLinePDF))); err != nil {
		t.Fatalf("Open: %v", err)
	}
	quads, err := e.TextQuads(1, domain.Point{X: 72.5, Y: 764}, domain.Point{X: 300, Y: 764})
	if err != nil {
		t.Fatalf("TextQuads: %v", err)
	}
	if len(quads) != 1 {
		t.Fatalf("TextQuads = %d quads; quer 1 (uma linha)", len(quads))
	}
	got, err := e.SelectionText(1, quads)
	if err != nil {
		t.Fatalf("SelectionText: %v", err)
	}
	if got != "primeira linha" {
		t.Fatalf("SelectionText dos quads = %q; quer %q", got, "primeira linha")
	}
}

// AC8.3, arrasto que cruza duas linhas: um quad por linha, na ordem do texto, e o round trip
// junta as duas com "\n". Também prova que o arrasto de baixo para cima dá o mesmo resultado
// que o de cima para baixo (de e ate trocados não mudam o intervalo).
func TestTextQuadsCruzaDuasLinhas(t *testing.T) {
	e := newEngine(t)
	if err := e.Open(context.Background(), bytes.NewReader([]byte(selLinePDF))); err != nil {
		t.Fatalf("Open: %v", err)
	}
	for _, par := range [][2]domain.Point{
		{{X: 72.5, Y: 764}, {X: 300, Y: 744}},
		{{X: 300, Y: 744}, {X: 72.5, Y: 764}},
	} {
		quads, err := e.TextQuads(1, par[0], par[1])
		if err != nil {
			t.Fatalf("TextQuads(%v, %v): %v", par[0], par[1], err)
		}
		got, err := e.SelectionText(1, quads)
		if err != nil {
			t.Fatalf("SelectionText: %v", err)
		}
		if want := "primeira linha\nsegunda linha"; got != want {
			t.Fatalf("arrasto %v→%v: texto = %q; quer %q", par[0], par[1], got, want)
		}
	}
}

// AC8.3, negativo: área sem texto (y=400, longe das duas linhas) devolve vazio e erro nil.
// Arrastar sobre a margem é gesto normal; erro aqui travaria a seleção a cada clique em branco.
func TestTextQuadsAreaSemTexto(t *testing.T) {
	e := openRenderFixture(t, "basic.pdf")

	quads, err := e.TextQuads(2, domain.Point{X: 300, Y: 300}, domain.Point{X: 350, Y: 320})
	if err != nil {
		t.Fatalf("TextQuads em área vazia: %v", err)
	}
	if len(quads) != 0 {
		t.Fatalf("TextQuads em área vazia = %d quads; quer 0", len(quads))
	}
}

// AC8.3, negativo de pontos: NaN e infinito são ErrQuadNonFinite, e página fora do intervalo é
// ErrPageRange. Sem isso um ponto NaN viraria seleção vazia calada.
func TestTextQuadsEntradaInvalida(t *testing.T) {
	e := openRenderFixture(t, "basic.pdf")
	ok := domain.Point{X: 72, Y: 760}

	if _, err := e.TextQuads(2, domain.Point{X: math.NaN(), Y: 760}, ok); !errors.Is(err, domain.ErrQuadNonFinite) {
		t.Errorf("NaN: err = %v; quer ErrQuadNonFinite", err)
	}
	if _, err := e.TextQuads(2, ok, domain.Point{X: 72, Y: math.Inf(1)}); !errors.Is(err, domain.ErrQuadNonFinite) {
		t.Errorf("Inf: err = %v; quer ErrQuadNonFinite", err)
	}
	if _, err := e.TextQuads(0, ok, ok); !errors.Is(err, domain.ErrPageRange) {
		t.Errorf("página 0: err = %v; quer ErrPageRange", err)
	}
}

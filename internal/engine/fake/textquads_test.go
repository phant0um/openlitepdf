package fake

import (
	"context"
	"errors"
	"math"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// fakeComDuasLinhas abre um Fake com uma página e duas linhas de texto, em y=760 e y=740.
func fakeComDuasLinhas(t *testing.T) *Fake {
	t.Helper()
	f := &Fake{Pages: []FakePage{{
		Info: engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 595, Y1: 842}},
		Lines: []FakeLine{
			{Quad: domain.Quad{72, 758, 150, 758, 72, 770, 150, 770}, Text: "primeira linha"},
			{Quad: domain.Quad{72, 738, 150, 738, 72, 750, 150, 750}, Text: "segunda linha"},
		},
	}}}
	if err := f.Open(context.Background(), nil); err != nil {
		t.Fatalf("Open: %v", err)
	}
	return f
}

// Arrasto que cobre só a primeira linha devolve só o quad dela.
func TestFakeTextQuadsUmaLinha(t *testing.T) {
	f := fakeComDuasLinhas(t)
	quads, err := f.TextQuads(1, domain.Point{X: 80, Y: 764}, domain.Point{X: 120, Y: 764})
	if err != nil {
		t.Fatalf("TextQuads: %v", err)
	}
	if len(quads) != 1 || quads[0][1] != 758 {
		t.Fatalf("TextQuads = %v; quer só o quad da primeira linha", quads)
	}
}

// Negativo: o arrasto cruza as duas linhas e tem de trazer as duas, na ordem da página.
// Se o fake só olhasse o ponto inicial, este teste reprovaria.
func TestFakeTextQuadsCruzaAsDuas(t *testing.T) {
	f := fakeComDuasLinhas(t)
	quads, err := f.TextQuads(1, domain.Point{X: 80, Y: 764}, domain.Point{X: 120, Y: 744})
	if err != nil {
		t.Fatalf("TextQuads: %v", err)
	}
	if len(quads) != 2 {
		t.Fatalf("TextQuads = %d quads; quer 2", len(quads))
	}
}

// Área sem texto devolve lista vazia e erro nil, como o adapter real.
func TestFakeTextQuadsAreaVazia(t *testing.T) {
	f := fakeComDuasLinhas(t)
	quads, err := f.TextQuads(1, domain.Point{X: 300, Y: 400}, domain.Point{X: 350, Y: 420})
	if err != nil {
		t.Fatalf("TextQuads em área vazia: %v", err)
	}
	if len(quads) != 0 {
		t.Fatalf("TextQuads em área vazia = %d quads; quer 0", len(quads))
	}
}

// Negativo de entrada: NaN é ErrQuadNonFinite e página 0 é ErrPageRange, como no adapter.
func TestFakeTextQuadsEntradaInvalida(t *testing.T) {
	f := fakeComDuasLinhas(t)
	ok := domain.Point{X: 80, Y: 760}
	if _, err := f.TextQuads(1, domain.Point{X: math.NaN(), Y: 760}, ok); !errors.Is(err, domain.ErrQuadNonFinite) {
		t.Errorf("NaN: err = %v; quer ErrQuadNonFinite", err)
	}
	if _, err := f.TextQuads(0, ok, ok); !errors.Is(err, domain.ErrPageRange) {
		t.Errorf("página 0: err = %v; quer ErrPageRange", err)
	}
}

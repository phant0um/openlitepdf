package edicao

import (
	"testing"

	"openlitepdf/internal/domain"
)

// quadRet monta um quad retangular de (x0,y0) a (x1,y1), na ordem que o PDF usa.
func quadRet(x0, y0, x1, y1 float64) domain.Quad {
	return domain.Quad{x0, y1, x1, y1, x0, y0, x1, y0}
}

// TestDentroDeQuadsAcertaMarca cobre o acerto de clique sobre a marca (AC19.2): dentro, na borda e fora.
func TestDentroDeQuadsAcertaMarca(t *testing.T) {
	qs := []domain.Quad{quadRet(10, 10, 50, 20)}
	casos := []struct {
		nome string
		p    domain.Point
		want bool
	}{
		{"centro", domain.Point{X: 30, Y: 15}, true},
		{"borda", domain.Point{X: 50, Y: 20}, true},
		{"fora à direita", domain.Point{X: 51, Y: 15}, false},
		{"fora abaixo", domain.Point{X: 30, Y: 9}, false},
	}
	for _, c := range casos {
		if got := DentroDeQuads(qs, c.p); got != c.want {
			t.Errorf("%s: DentroDeQuads = %v, quer %v", c.nome, got, c.want)
		}
	}
}

// TestDentroDeQuadsSemGeometria: anotação sem quad nunca acerta (negativo plantado do vazio).
func TestDentroDeQuadsSemGeometria(t *testing.T) {
	if DentroDeQuads(nil, domain.Point{X: 1, Y: 1}) {
		t.Fatal("lista vazia de quads acertou um clique")
	}
}

// TestDentroDeQuadsNegativoPlantado: se a checagem de Y fosse removida, o ponto abaixo da marca
// passaria. Este teste reprova essa mutação.
func TestDentroDeQuadsNegativoPlantado(t *testing.T) {
	qs := []domain.Quad{quadRet(10, 10, 50, 20)}
	if DentroDeQuads(qs, domain.Point{X: 30, Y: 5}) {
		t.Fatal("ponto abaixo da marca acertou: checagem de Y ausente")
	}
}

package domain

import (
	"math"
	"testing"
)

// Finito aceita coordenadas comuns, incluindo negativas e zero.
func TestPointFinito(t *testing.T) {
	for _, p := range []Point{{0, 0}, {-12.5, 841.9}} {
		if !p.Finito() {
			t.Errorf("%v: Finito = false; quer true", p)
		}
	}
}

// Negativo: NaN e infinito em qualquer eixo reprovam. Sem isso um clique inválido viraria
// seleção vazia calada, porque NaN nunca passa numa comparação.
func TestPointFinitoNegativos(t *testing.T) {
	for _, p := range []Point{
		{math.NaN(), 0},
		{0, math.NaN()},
		{math.Inf(1), 0},
		{0, math.Inf(-1)},
	} {
		if p.Finito() {
			t.Errorf("%v: Finito = true; quer false", p)
		}
	}
}

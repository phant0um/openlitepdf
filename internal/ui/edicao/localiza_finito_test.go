package edicao

import (
	"math"
	"testing"

	"openlitepdf/internal/engine"
)

// Clique não finito não cai em página nenhuma. WHY o teste: NaN é falso em toda comparação, então
// sem a guarda de finitos o teste de limites de Localiza deixava NaN passar com ok = true, e o
// ponto NaN seguia para a anotação. Inf entra junto porque a conversão de tela gera NaN com ele.
func TestLocalizaRecusaCliqueNaoFinito(t *testing.T) {
	infos := []engine.PageInfo{paginaCarta(0)}
	m := modeloCom(t, infos...)
	nan, inf := math.NaN(), math.Inf(1)
	for _, c := range [][3]float64{{nan, 20, 0}, {10, nan, 0}, {10, 20, nan}, {inf, 20, 0}, {10, -inf, 0}} {
		if n, p, ok := Localiza(m, infos, c[0], c[1], c[2]); ok {
			t.Fatalf("Localiza(%v) = pág %d, %v, ok true; quer ok false", c, n, p)
		}
	}
}

package edicao

import (
	"testing"

	"openlitepdf/internal/domain"
)

// TestArrastoCurto: clique (mesmo ponto ou tremor de 1 pt) não vira marca; arrasto de verdade sim.
func TestArrastoCurto(t *testing.T) {
	casos := []struct {
		de, ate domain.Point
		curto   bool
	}{
		{domain.Point{X: 100, Y: 700}, domain.Point{X: 100, Y: 700}, true},
		{domain.Point{X: 100, Y: 700}, domain.Point{X: 101, Y: 701}, true},
		{domain.Point{X: 100, Y: 700}, domain.Point{X: 103, Y: 700}, false},
		{domain.Point{X: 100, Y: 700}, domain.Point{X: 160, Y: 700}, false},
		{domain.Point{X: 100, Y: 700}, domain.Point{X: 100, Y: 690}, false},
	}
	for _, c := range casos {
		if got := ArrastoCurto(c.de, c.ate); got != c.curto {
			t.Errorf("ArrastoCurto(%v, %v) = %v; quer %v", c.de, c.ate, got, c.curto)
		}
	}
}

package anotacoes

import (
	"errors"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/engine/fake"
)

// Uma única página com mais de 10.000 Anotações: o motor corta nela mesma e devolve exatamente
// 10.000 com ErrAnnotsTruncated. O total acumulado fica igual ao teto, não acima, então só o aviso
// do motor prova o corte. WHY este teste: sem ele, ignorar o aviso por página passava verde e o
// export diria "completo" sobre uma lista cortada.
func TestLinhasCorteDentroDeUmaPaginaAvisa(t *testing.T) {
	f := abreFake(t, fake.FakePage{
		Info:   engine.PageInfo{MediaBox: domain.Rect{X1: 200, Y1: 100}},
		Annots: anotsSinteticas(1, domain.MaxAnnotsListed+1),
	})
	rows, err := Linhas(f, paginaCom(0), nil)
	if !errors.Is(err, engine.ErrAnnotsTruncated) {
		t.Fatalf("err = %v; quer ErrAnnotsTruncated", err)
	}
	if len(rows) != domain.MaxAnnotsListed {
		t.Errorf("linhas = %d; quer %d", len(rows), domain.MaxAnnotsListed)
	}
}

//go:build darwin

package macbridge

import (
	"errors"
	"testing"
)

// AC8.7 (ponte): as recusas de Imprime acontecem antes de qualquer chamada ao AppKit. O painel nunca
// abre para documento sem página nem para tamanho que o PDF não admite, então o teste roda sem tela.
func TestImprimeRecusaAntesDoPainel(t *testing.T) {
	desenha := func(int) (Raster, bool) {
		t.Fatal("desenha chamado antes de recusar a impressão")
		return Raster{}, false
	}
	if err := Imprime("x", nil, desenha); !errors.Is(err, ErrSemPagina) {
		t.Fatalf("sem página: err = %v; quer ErrSemPagina", err)
	}
	if err := Imprime("x", []Tamanho{{W: 595, H: 0}}, desenha); !errors.Is(err, ErrPaginaInvalida) {
		t.Fatalf("tamanho zero: err = %v; quer ErrPaginaInvalida", err)
	}
}

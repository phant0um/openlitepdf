package macbridge

import (
	"math"
	"testing"
)

// AC8.7 (ponte): o índice de página vem do lado C e não é confiável. Fora do intervalo, a resposta
// é vazia; só 1..N chega ao motor.
func TestPaginaValida(t *testing.T) {
	casos := []struct {
		pagina int
		quer   bool
	}{
		{0, false}, {-1, false}, {1, true}, {3, true}, {4, false}, {1 << 30, false},
	}
	for _, c := range casos {
		if got := paginaValida(3, c.pagina); got != c.quer {
			t.Errorf("paginaValida(3, %d) = %v; quer %v", c.pagina, got, c.quer)
		}
	}
}

// AC8.7 (ponte): tamanho de página ruim (zero, NaN, infinito, acima de 14400 pt) é recusado antes
// do painel. Tamanho normal de A4 passa.
func TestTamanhoValido(t *testing.T) {
	bons := []Tamanho{{595, 842}, {14400, 14400}}
	for _, b := range bons {
		if !tamanhoValido(b) {
			t.Errorf("tamanhoValido(%v) = falso; quer verdadeiro", b)
		}
	}
	ruins := []Tamanho{
		{0, 842}, {595, 0}, {-1, 842}, {math.NaN(), 842}, {595, math.Inf(1)}, {14401, 842},
	}
	for _, r := range ruins {
		if tamanhoValido(r) {
			t.Errorf("tamanhoValido(%v) = verdadeiro; quer falso", r)
		}
	}
}

// AC8.7 (ponte): o raster precisa de w*h*4 bytes exatos e área dentro do teto. Buffer curto ou
// dimensão que estoura o teto não sai do Go.
func TestRasterValido(t *testing.T) {
	if !rasterValido(Raster{W: 2, H: 2, RGBA: make([]byte, 16)}) {
		t.Fatal("raster 2x2 com 16 bytes foi recusado")
	}
	recusados := map[string]Raster{
		"buffer curto":    {W: 2, H: 2, RGBA: make([]byte, 15)},
		"buffer longo":    {W: 2, H: 2, RGBA: make([]byte, 17)},
		"largura zero":    {W: 0, H: 2, RGBA: nil},
		"altura negativa": {W: 2, H: -1, RGBA: nil},
		"acima do teto":   {W: 1 << 20, H: 1 << 20, RGBA: nil},
	}
	for nome, r := range recusados {
		if rasterValido(r) {
			t.Errorf("%s: rasterValido = verdadeiro; quer falso", nome)
		}
	}
}

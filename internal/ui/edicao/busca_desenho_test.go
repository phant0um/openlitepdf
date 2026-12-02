package edicao

import (
	"testing"

	"openlitepdf/internal/domain"
)

// Retângulo 30x10 (não quadrado: num quadrado trocar os eixos não muda nada) numa página carta
// (200x300 pt). Com rotação de 90 graus a caixa precisa ter largura e altura trocadas.
func TestFormasDaBuscaRespeitaRotacao(t *testing.T) {
	r := domain.Rect{X0: 10, Y0: 20, X1: 40, Y1: 30}
	f0 := FormasDaBusca(paginaCarta(0), []domain.Rect{r}, false, 1)
	f90 := FormasDaBusca(paginaCarta(90), []domain.Rect{r}, false, 1)
	if len(f0) != 1 || len(f90) != 1 {
		t.Fatalf("esperava 1 forma em cada rotação, veio %d e %d", len(f0), len(f90))
	}
	l0 := f0[0].R.X1 - f0[0].R.X0
	a0 := f0[0].R.Y1 - f0[0].R.Y0
	l90 := f90[0].R.X1 - f90[0].R.X0
	a90 := f90[0].R.Y1 - f90[0].R.Y0
	if !cercaIgual(Retangulo{X0: 0, X1: l90}, Retangulo{X0: 0, X1: a0}) || !cercaIgual(Retangulo{X0: 0, X1: a90}, Retangulo{X0: 0, X1: l0}) {
		t.Fatalf("a 90 graus largura e altura deveriam trocar: 0°=%vx%v, 90°=%vx%v", l0, a0, l90, a90)
	}
}

func TestFormasDaBuscaEstiloDaAtual(t *testing.T) {
	r := domain.Rect{X0: 10, Y0: 20, X1: 30, Y1: 40}
	if FormasDaBusca(paginaCarta(0), []domain.Rect{r}, true, 1)[0].Estilo != EstiloBuscaAtual {
		t.Fatal("ocorrência atual deve usar EstiloBuscaAtual")
	}
	if FormasDaBusca(paginaCarta(0), []domain.Rect{r}, false, 1)[0].Estilo != EstiloBusca {
		t.Fatal("ocorrência comum deve usar EstiloBusca")
	}
}

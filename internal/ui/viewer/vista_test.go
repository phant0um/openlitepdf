package viewer

import (
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// TestDeslocamentoParaVerTresCasos cobre os três casos do AC15.4: ocorrência abaixo da vista, acima
// da vista e dentro da vista. Vista de 100 dp no topo 0 (rolagem 0 e altura 100).
func TestDeslocamentoParaVerTresCasos(t *testing.T) {
	// abaixo: trecho 300..320, vista 0..100. Centro do trecho 310, centro da vista 50: desce 260.
	if got := DeslocamentoParaVer(0, 100, 300, 320); got != 260 {
		t.Errorf("abaixo: %v, quero 260", got)
	}
	// acima: vista rolada em 500 (500..600), trecho 100..120. Centro 110 - 50 = 60.
	if got := DeslocamentoParaVer(500, 100, 100, 120); got != 60 {
		t.Errorf("acima: %v, quero 60", got)
	}
	// dentro: trecho 40..60 cabe em 0..100. A vista não mexe.
	if got := DeslocamentoParaVer(0, 100, 40, 60); got != 0 {
		t.Errorf("dentro: %v, quero 0 (vista não deve mexer)", got)
	}
}

// TestDeslocamentoParaVerBordaCabe: trecho encostado na borda da vista já está visível, então a vista
// não pode se mover por um pixel.
func TestDeslocamentoParaVerBordaCabe(t *testing.T) {
	if got := DeslocamentoParaVer(50, 100, 50, 150); got != 50 {
		t.Fatalf("trecho na borda de cima mexeu a vista: %v", got)
	}
	if got := DeslocamentoParaVer(50, 100, 100, 150); got != 50 {
		t.Fatalf("trecho na borda de baixo mexeu a vista: %v", got)
	}
}

// TestDeslocamentoParaVerSemAltura: antes de o viewport ser medido a altura é zero, e a conta de
// centralizar daria um número sem sentido. Fica como está.
func TestDeslocamentoParaVerSemAltura(t *testing.T) {
	if got := DeslocamentoParaVer(30, 0, 300, 320); got != 30 {
		t.Fatalf("sem altura, rolagem mudou: %v", got)
	}
}

// TestRolagemParaTrechoUsaTopoDaPagina: o trecho é relativo ao topo da página. Página 2 começa em
// 1000 dp (a página 1 tem 1000 dp com o espaço), então um trecho de 10..30 dentro dela tem de cair
// perto de 1000, e não perto de 10.
func TestRolagemParaTrechoUsaTopoDaPagina(t *testing.T) {
	m := Novo([]engine.PageInfo{
		{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 500, Y1: 1000}},
		{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 500, Y1: 1000}},
	})
	m.DefineViewport(200)
	// Topo da página 2 = 1000 + 16 (espaço entre páginas) = 1016. Trecho 10..30 dentro dela:
	// 1026..1046, centro 1036; vista de 200, então o topo vai a 1036 - 100 = 936, limitado ao documento.
	got := m.RolagemParaTrecho(2, 10, 30)
	if got != 936 {
		t.Fatalf("RolagemParaTrecho(2, 10, 30) = %v, quero 936 (topo da página 2 + centro)", got)
	}
}

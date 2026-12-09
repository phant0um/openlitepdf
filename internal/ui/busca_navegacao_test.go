package ui

import (
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/ui/edicao"
)

// TestFaixaVerticalJuntaLinhas: uma ocorrência que quebra linha tem um retângulo por linha. A faixa
// tem de ir do topo do primeiro ao fundo do último, senão a vista centraliza só uma linha.
func TestFaixaVerticalJuntaLinhas(t *testing.T) {
	rs := []edicao.Retangulo{
		{Y0: 200, Y1: 214},
		{Y0: 214, Y1: 228},
		{Y0: 190, Y1: 205}, // fora de ordem: o mínimo e o máximo não dependem da ordem da lista
	}
	y0, y1, ok := faixaVertical(rs)
	if !ok || y0 != 190 || y1 != 228 {
		t.Fatalf("faixa = (%v, %v, %v); quer (190, 228, true)", y0, y1, ok)
	}
}

// TestFaixaVerticalSemRetangulo: sem retângulo não há faixa; o chamador cai no topo da página.
func TestFaixaVerticalSemRetangulo(t *testing.T) {
	if _, _, ok := faixaVertical(nil); ok {
		t.Fatal("lista vazia devolveu faixa")
	}
}

// TestAcoesDeBuscaHabilitamComDocumento: o menu Próxima e Anterior só exige documento aberto, como
// Buscar. Sem documento o item fica cinza; com documento ele fica ativo, mesmo sem resultado (o
// Próxima sem resultado não faz nada, e cinza sem documento é o que a barra já faz para as demais).
func TestAcoesDeBuscaHabilitamComDocumento(t *testing.T) {
	for _, a := range []domain.Action{domain.ActNextMatch, domain.ActPrevMatch} {
		if acaoHabilitadaEm(a, estadoAcoes{}) {
			t.Errorf("%v habilitada sem documento", a)
		}
		if !acaoHabilitadaEm(a, estadoAcoes{temDocumento: true}) {
			t.Errorf("%v desabilitada com documento", a)
		}
	}
}

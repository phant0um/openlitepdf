package domain

import "testing"

// Cascata do AC9.4: cada critério só decide quando o anterior empata. Os testes de
// panel_test.go provam cada critério isolado; aqui o critério de baixo contradiz o de cima
// (a linha de cima tem chave e índice maiores), então uma ordem com o desempate na
// posição errada inverte o resultado e reprova.
//
// WHY entradas invertidas: a ordem esperada aparece por último na lista de entrada, para que
// a ordenação estável não passe por acaso.

// Mesma página, topo diferente: a linha mais alta vem primeiro, mesmo com x, chave e índice
// piores. Negativo plantado: trocar topo desc por asc, ou remover o topo, reprova.
func TestSortPanelCascataTopoVenceX(t *testing.T) {
	rows := []PanelRow{
		linha(1, Rect{X0: 10, X1: 20, Y0: 10, Y1: 20}, "a", 0),   // embaixo, x menor
		linha(1, Rect{X0: 300, X1: 310, Y0: 80, Y1: 90}, "z", 9), // em cima, x maior
	}
	SortPanel(rows)
	if got := ordem(rows); !igualOrdem(got, []string{"z", "a"}) {
		t.Fatalf("ordem = %v; quer a linha de cima (topo maior) antes, mesmo com x maior", got)
	}
}

// Mesmo topo, x diferente: o x esquerdo menor vem primeiro, mesmo com chave e índice piores.
// Negativo plantado: remover o desempate por x, ou pô-lo depois da chave, reprova.
func TestSortPanelCascataXVenceChave(t *testing.T) {
	rows := []PanelRow{
		linha(1, Rect{X0: 300, X1: 310, Y0: 50, Y1: 60}, "a", 0), // direita, chave menor
		linha(1, Rect{X0: 10, X1: 20, Y0: 50, Y1: 60}, "z", 9),   // esquerda, chave maior
	}
	SortPanel(rows)
	if got := ordem(rows); !igualOrdem(got, []string{"z", "a"}) {
		t.Fatalf("ordem = %v; quer o x esquerdo menor antes, mesmo com chave maior", got)
	}
}

// Mesmo topo e x: a chave decide, mesmo com o índice em /Annots contrário.
// Negativo plantado: pôr o índice antes da chave reprova.
func TestSortPanelCascataChaveVenceIndice(t *testing.T) {
	r := Rect{X0: 10, X1: 20, Y0: 50, Y1: 60}
	rows := []PanelRow{
		linha(1, r, "zeta", 0),
		linha(1, r, "alfa", 9),
	}
	SortPanel(rows)
	if got := ordem(rows); !igualOrdem(got, []string{"alfa", "zeta"}) {
		t.Fatalf("ordem = %v; quer chave asc antes do índice", got)
	}
}

// Tudo igual exceto a posição em /Annots: o menor índice vem primeiro, mesmo entrando por último.
// Negativo plantado: remover o último desempate deixa a ordem de entrada e reprova.
func TestSortPanelCascataIndiceUltimo(t *testing.T) {
	r := Rect{X0: 10, X1: 20, Y0: 50, Y1: 60}
	rows := []PanelRow{
		linha(1, r, "mesma", 9),
		linha(1, r, "mesma", 2),
	}
	SortPanel(rows)
	if rows[0].AnnotsIndex != 2 || rows[1].AnnotsIndex != 9 {
		t.Fatalf("AnnotsIndex = %d,%d; quer 2,9", rows[0].AnnotsIndex, rows[1].AnnotsIndex)
	}
}

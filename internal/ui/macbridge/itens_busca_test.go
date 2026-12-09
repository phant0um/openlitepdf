package macbridge

import (
	"testing"

	"openlitepdf/internal/domain"
)

// TestMenuVisualizarTemProximaEAnterior cobre o AC15.3: Visualizar tem os dois itens de caminhar pela
// busca, ligados às ações que já existiam no keymap (Cmd+G e Cmd+Shift+G). Arquivo próprio porque o
// teste de contagem commitado (itens_test.go) não sabe dos dois itens novos.
func TestMenuVisualizarTemProximaEAnterior(t *testing.T) {
	bs := domain.DefaultKeymap()
	var visualizar []Item
	for _, m := range MenusDoApp(bs) {
		if m.Titulo == "menu_visualizar" {
			visualizar = m.Itens
		}
	}
	quer := map[string]domain.Action{
		"menu_visualizar_proxima":  domain.ActNextMatch,
		"menu_visualizar_anterior": domain.ActPrevMatch,
	}
	achou := map[string]bool{}
	for _, it := range visualizar {
		if a, ok := quer[it.Titulo]; ok {
			if it.Acao != a {
				t.Fatalf("%s liga %v; quer %v", it.Titulo, it.Acao, a)
			}
			achou[it.Titulo] = true
		}
	}
	for id := range quer {
		if !achou[id] {
			t.Fatalf("Visualizar não tem %s", id)
		}
	}
}

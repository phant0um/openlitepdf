package busca

import (
	"testing"

	"openlitepdf/internal/domain"
)

// TestFocoDesfazerPelaCadeiaDaUI prova o caminho que a janela percorre: o campo de busca focado
// vira FocusTextField por Foco, e o keymap então deixa Cmd+Z e Cmd+Shift+Z com o texto do campo.
// Com a janela no documento, os mesmos atalhos chegam como desfazer e refazer da anotação. WHY
// testar pela Foco e não só pelo keymap: a janela não passa FocusTextField direto, ela passa o
// resultado de Foco(campoAberto), e é esse elo que este teste fixa.
func TestFocoDesfazerPelaCadeiaDaUI(t *testing.T) {
	km, err := domain.NewKeymap(domain.DefaultKeymap())
	if err != nil {
		t.Fatal(err)
	}
	desfazer := domain.Key{Mods: domain.ModCmd, Name: "Z"}
	refazer := domain.Key{Mods: domain.ModCmd | domain.ModShift, Name: "Z"}

	for _, k := range []domain.Key{desfazer, refazer} {
		if act, ok := km.Resolve(k, Foco(true)); ok {
			t.Errorf("%s com campo de busca aberto virou %v; o texto do campo deve receber a tecla", k, act)
		}
	}
	if act, ok := km.Resolve(desfazer, Foco(false)); !ok || act != domain.ActUndo {
		t.Errorf("Cmd+Z com o documento focado = (%v, %v); quer ActUndo", act, ok)
	}
	if act, ok := km.Resolve(refazer, Foco(false)); !ok || act != domain.ActRedo {
		t.Errorf("Cmd+Shift+Z com o documento focado = (%v, %v); quer ActRedo", act, ok)
	}
}

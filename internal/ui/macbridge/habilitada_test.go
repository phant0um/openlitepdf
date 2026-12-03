package macbridge

import (
	"testing"

	"openlitepdf/internal/domain"
)

// A regra da ponte: sem callback o item fica ativo (o comportamento de antes), com callback a
// resposta do Go manda. Negativo plantado: um callback que devolve false TEM de apagar o item;
// se AcaoHabilitada ignorasse o callback, o caso "callback nega" reprovaria.
func TestAcaoHabilitada(t *testing.T) {
	nega := &Callbacks{Habilitada: func(domain.Action) bool { return false }}
	aceita := &Callbacks{Habilitada: func(domain.Action) bool { return true }}
	casos := []struct {
		nome string
		cb   *Callbacks
		quer bool
	}{
		{"callbacks nil", nil, true},
		{"Habilitada nil", &Callbacks{}, true},
		{"callback nega", nega, false},
		{"callback aceita", aceita, true},
	}
	for _, c := range casos {
		if got := AcaoHabilitada(c.cb, domain.ActPrint); got != c.quer {
			t.Errorf("%s: AcaoHabilitada = %v; quero %v", c.nome, got, c.quer)
		}
	}
}

package store

import (
	"errors"
	"testing"

	"openlitepdf/internal/worker"
)

// Gravação espera sempre +1; exclusão espera -Removidas, só para 1 ou 2.
func TestDeltaEsperado(t *testing.T) {
	cases := []struct {
		nome      string
		excluir   bool
		removidas int
		quer      int
		falha     bool
	}{
		{"gravação", false, 0, 1, false},
		{"exclusão sem Popup", true, 1, -1, false},
		{"exclusão com Popup", true, 2, -2, false},
		// Negativo: worker que não excluiu nada e declara 0 faria a conferência esperar delta 0
		// e aprovar o arquivo intacto.
		{"worker declara zero", true, 0, 0, true},
		{"worker declara três", true, 3, 0, true},
		{"worker declara negativo", true, -1, 0, true},
	}
	for _, c := range cases {
		got, err := deltaEsperado(worker.Request{Excluir: c.excluir}, worker.Outcome{Removidas: c.removidas})
		if c.falha {
			if !errors.Is(err, ErrVerificacaoTemporario) {
				t.Errorf("%s: erro = %v; quer ErrVerificacaoTemporario", c.nome, err)
			}
			continue
		}
		if err != nil || got != c.quer {
			t.Errorf("%s: delta = %d, err = %v; quer %d", c.nome, got, err, c.quer)
		}
	}
}

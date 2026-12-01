package main

import "testing"

func TestEhAbertura(t *testing.T) {
	casos := []struct {
		nome string
		args []string
		want bool
	}{
		{"sem args abre a janela", nil, true},
		{"psn do macOS abre a janela", []string{"-psn_0_12345"}, true},
		{"psn com outro argumento é CLI", []string{"-psn_0_1", "doctor"}, false},
		{"subcomando é CLI", []string{"doctor"}, false},
		{"--version é CLI", []string{"--version"}, false},
	}
	for _, c := range casos {
		if got := ehAbertura(c.args); got != c.want {
			t.Errorf("%s: ehAbertura = %v, esperado %v", c.nome, got, c.want)
		}
	}
}

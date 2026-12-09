package busca

import "testing"

// TestDecideEnterTresCasos cobre os três casos do AC15.2: mesmo termo com Enter, mesmo termo com
// Shift+Enter, e termo novo. O quarto caso fixa que termo novo com Shift ainda refaz a busca,
// porque Shift só muda a direção quando o termo já foi procurado.
func TestDecideEnterTresCasos(t *testing.T) {
	casos := []struct {
		nome         string
		atual, campo string
		shift        bool
		esperado     Acao
	}{
		{"mesmo termo, Enter vai à próxima", "trilha", "trilha", false, Proxima},
		{"mesmo termo, Shift+Enter vai à anterior", "trilha", "trilha", true, Anterior},
		{"termo novo refaz a busca", "trilha", "parágrafo", false, Buscar},
		{"termo novo com Shift ainda refaz", "trilha", "parágrafo", true, Buscar},
	}
	for _, c := range casos {
		if got := DecideEnter(c.atual, c.campo, c.shift); got != c.esperado {
			t.Errorf("%s: DecideEnter(%q, %q, %v) = %v, quero %v", c.nome, c.atual, c.campo, c.shift, got, c.esperado)
		}
	}
}

// TestDecideEnterIgnoraEspacoDasBordas: buscaDoCampo grava o termo sem espaços das bordas, então o
// campo com espaço sobrando precisa ser o mesmo termo, e não uma busca nova.
func TestDecideEnterIgnoraEspacoDasBordas(t *testing.T) {
	if got := DecideEnter("trilha", "  trilha ", false); got != Proxima {
		t.Fatalf("espaço nas bordas virou busca nova: %v", got)
	}
}

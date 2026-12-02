package domain

import "testing"

// AC9.8b: o texto copiado remove C0 (exceto \n e \t), C1 e bidi; sem texto visível, não há
// o que copiar e o chamador mostra o aviso.
func TestTextoParaCopiar(t *testing.T) {
	casos := []struct {
		nome    string
		entrada string
		quer    string
		ok      bool
	}{
		{"texto simples", "termo-conhecido", "termo-conhecido", true},
		{"quebra e tab mantidos", "primeira linha\nsegunda\tcol", "primeira linha\nsegunda\tcol", true},
		{"CRLF vira \\n", "a\r\nb", "a\nb", true},
		{"C0 e DEL somem", "a\x00b\x1bc\x7fd", "abcd", true},
		{"C1 some", "a\u0085b\u009bc", "abc", true},
		{"bidi some (Trojan Source)", "abc\u202Etxt.exe", "abctxt.exe", true},
		{"espaço da ponta preservado", "  x  ", "  x  ", true},
		{"vazio não copia", "", "", false},
		{"só espaço não copia", "   ", "", false},
		{"só quebras e tabs não copia", "\n\t\n", "", false},
		{"só controle não copia", "\x00\x1b\u202E", "", false},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got, ok := TextoParaCopiar(c.entrada)
			if ok != c.ok || got != c.quer {
				t.Fatalf("TextoParaCopiar(%q) = (%q, %v); quer (%q, %v)", c.entrada, got, ok, c.quer, c.ok)
			}
		})
	}
}

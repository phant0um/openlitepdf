package domain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestTextoCopia fixa o helper que a citação e o export dividem. HOW: cada caso confere um efeito
// (contagem de runas, sumiço de bidi, quebra preservada), não só que a função roda.
func TestTextoCopia(t *testing.T) {
	casos := []struct {
		nome  string
		entra string
		quer  string
	}{
		{"texto curto passa igual", "trecho curto", "trecho curto"},
		{"NEL vira quebra, não some", "a\u0085b", "a\nb"},
		{"bidi RLO sai", "abc\u202etxt", "abctxt"},
		{"quebra CRLF vira quebra", "a\r\nb", "a\nb"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := TextoCopia(c.entra); got != c.quer {
				t.Errorf("TextoCopia(%q) = %q, quer %q", c.entra, got, c.quer)
			}
		})
	}
}

// TestTextoCopiaCorta confere o teto: 5.000 runas viram 4.096 mais "…". HOW: conta runas, não
// bytes; o texto usa "é" de 2 bytes para o corte cair no meio de um byte se a conta fosse errada.
func TestTextoCopiaCorta(t *testing.T) {
	got := TextoCopia(strings.Repeat("é", 5000))
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("falta a reticência no corte")
	}
	if n := utf8.RuneCountInString(got); n != limiteTrechoRunas+1 {
		t.Errorf("tamanho = %d runas, quer %d", n, limiteTrechoRunas+1)
	}
	if !utf8.ValidString(got) {
		t.Errorf("corte deixou UTF-8 inválido")
	}
}

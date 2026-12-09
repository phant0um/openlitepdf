package domain

import (
	"strings"
	"testing"
)

// TestReferenciaPaginaNomeComQuebraFicaEmUmaLinha confere que um nome com quebra não parte a
// referência. WHY: quem monta a citação põe "> " só no começo de cada linha; uma quebra dentro
// do nome deixaria a segunda parte sem ">" e fora do blockquote.
func TestReferenciaPaginaNomeComQuebraFicaEmUmaLinha(t *testing.T) {
	nomes := []struct{ nome, arquivo string }{
		{"LF", "a\nb.pdf"},
		{"CRLF", "a\r\nb.pdf"},
		{"CR", "a\rb.pdf"},
		{"U+2028", "a b.pdf"},
		{"U+0085", "a\u0085b.pdf"},
	}
	for _, c := range nomes {
		t.Run(c.nome, func(t *testing.T) {
			ref, _ := referencia(Citacao{Trecho: "t", Arquivo: c.arquivo, Alvo: "x.pdf", Pagina: 2, Formato: FormatoSimples})
			if strings.ContainsAny(ref, "\n\r  \u0085") {
				t.Fatalf("referência com quebra crua: %q", ref)
			}
			for _, l := range strings.Split("> "+ref, "\n") {
				if !strings.HasPrefix(l, ">") {
					t.Errorf("linha sem '>': %q", l)
				}
			}
		})
	}
}

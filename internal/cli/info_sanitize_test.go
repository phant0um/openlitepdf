package cli

import (
	"strings"
	"testing"

	"openlitepdf/internal/engine"
)

// F-18: título de bookmark vem do PDF hostil. Um \n no título não pode virar linha de sumário
// falsa. O negativo: sem SingleLine o texto teria 4 quebras (3 esperadas), e o teste pega.
func TestInfoTexto_TituloComQuebraForjadaFicaNumaLinha(t *testing.T) {
	items := []engine.OutlineItem{{Title: "Capítulo\nFALSO (página 99)", Page: 1}}
	out := infoTexto(1, items, nil)
	if n := strings.Count(out, "\n"); n != 3 {
		t.Fatalf("saída com %d quebras; quer 3 (páginas, sumário, uma linha de item):\n%s", n, out)
	}
	if strings.Contains(out, "\nFALSO") {
		t.Fatalf("quebra forjada virou linha:\n%s", out)
	}
}

// F-18 no subtipo de anotação: o mesmo corte vale para o subtipo impresso.
func TestInfoTexto_SubtipoComQuebraForjadaFicaNumaLinha(t *testing.T) {
	anots := []annotJSON{{Page: 2, Subtype: "Highlight\nFALSO"}}
	out := infoTexto(2, nil, &anots)
	if strings.Contains(out, "\nFALSO") {
		t.Fatalf("subtipo com quebra forjada:\n%s", out)
	}
}

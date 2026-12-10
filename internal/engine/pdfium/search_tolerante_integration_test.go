//go:build integration

package pdfium

import (
	"context"
	"strings"
	"testing"
)

// TestTrechoSemHifenInvisivel prova a AC26.1 e a AC26.2 com o motor real: o PDFium entrega o hífen
// de fim de linha como U+FFFE, e o trecho da lista precisa mostrar "proto-tipo", sem o caractere
// inválido. acentos.pdf: "proto-" no fim de uma linha e "tipo de papel" na seguinte
// (testdata/gen/fixtures.go). Negativo plantado: o trecho sem a troca traz U+FFFE e reprova.
func TestTrechoSemHifenInvisivel(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "acentos.pdf")
	hits, err := e.Search(context.Background(), "papel")
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 {
		t.Fatalf("%d ocorrências de papel; quer 1", len(hits))
	}
	if a := hits[0].Antes; strings.ContainsRune(a, 0xFFFE) || !strings.Contains(a, "proto-tipo") {
		t.Fatalf("Antes = %q; quer \"proto-tipo\" sem U+FFFE", a)
	}
}

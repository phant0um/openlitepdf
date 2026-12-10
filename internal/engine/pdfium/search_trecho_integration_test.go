//go:build integration

package pdfium

import (
	"context"
	"testing"
)

// TestSearchTrazTrecho prova que cada ocorrência chega com o texto em volta, lido pelo motor real
// (AC20.1, AC20.3). basic.pdf, página 2: "termo-conhecido na pagina 2" (testdata/gen/fixtures.go).
// O termo no começo da página tem Antes vazio. Negativo plantado: um readHit que não preenche o
// trecho deixa Termo vazio e reprova.
func TestSearchTrazTrecho(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "basic.pdf")
	ctx := context.Background()

	hits, err := e.Search(ctx, "TERMO-conhecido")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("hits = %+v, quer 1", hits)
	}
	// WHY Termo em minúscula com a busca em caixa mista: o Termo é o texto do PDF, não a busca.
	if h := hits[0]; h.Antes != "" || h.Termo != "termo-conhecido" || h.Depois != " na pagina 2" {
		t.Fatalf("trecho = %q|%q|%q, quer \"\"|\"termo-conhecido\"|\" na pagina 2\"", h.Antes, h.Termo, h.Depois)
	}

	hits, err = e.Search(ctx, "na pagina")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("hits = %+v, quer 1", hits)
	}
	if h := hits[0]; h.Antes != "termo-conhecido " || h.Termo != "na pagina" || h.Depois != " 2" {
		t.Fatalf("trecho = %q|%q|%q, quer \"termo-conhecido \"|\"na pagina\"|\" 2\"", h.Antes, h.Termo, h.Depois)
	}
}

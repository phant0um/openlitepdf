package fake

import (
	"context"
	"testing"

	"openlitepdf/internal/domain"
)

// TestSearchPreencheTrecho prova que o fake devolve o texto em volta do termo, como o motor real
// (AC20.4). A caixa do Termo é a do texto, não a da busca. Negativo plantado: um fake sem trecho
// deixa Termo vazio e reprova.
func TestSearchPreencheTrecho(t *testing.T) {
	f := newDoc(t)
	f.Pages[0].Lines = []FakeLine{{Quad: domain.Quad{5, 5, 15, 5, 5, 9, 15, 9}, Text: "antes Alvo depois"}}
	hits, err := f.Search(context.Background(), "alvo")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("hits = %+v, quer 1", hits)
	}
	if h := hits[0]; h.Antes != "antes " || h.Termo != "Alvo" || h.Depois != " depois" {
		t.Fatalf("trecho = %q|%q|%q", h.Antes, h.Termo, h.Depois)
	}
}

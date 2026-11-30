//go:build integration

package pdfium

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"openlitepdf/internal/domain"
)

// goldenSearch espelha testdata/golden/search.json. Campos com tag para o JSON casar sem
// depender da ordem das chaves.
type goldenSearch struct {
	Version    int    `json:"version"`
	Query      string `json:"query"`
	Derivation string `json:"derivation"`
	Hits       []struct {
		Page  int         `json:"page"`
		Rects [][]float64 `json:"rects"`
	} `json:"hits"`
}

// tolerancePt: o golden vem da caixa dos glifos no AFM da Helvetica (campo derivation do
// JSON), que é a mesma conta que o PDFium faz no FPDFText_GetRect. Sobra só o arredondamento
// do golden em 2 casas, então 0,05 pt basta. Uma tolerância larga (2 pt, a primeira versão)
// aceitaria o descender da fonte no lugar da caixa dos glifos e esconderia modelo errado.
const tolerancePt = 0.05

func loadGolden(t *testing.T) goldenSearch {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "..", "testdata", "golden", "search.json"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var g goldenSearch
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatalf("golden inválido: %v", err)
	}
	return g
}

// AC3.1: página e posição de cada ocorrência batem com o golden, derivado do gerador
// (Td 72 760, Helvetica 12 pt, largura de "termo-conhecido" pela métrica AFM).
func TestSearchBateComGolden(t *testing.T) {
	// WHY: as posições do golden foram medidas com este pdfium.wasm; se o binário mudar, o golden
	// de busca deixa de valer e a falha deve apontar o pin, não um deslocamento de rect sem causa.
	requireWasmPin(t)
	e := newEngine(t)
	openFixture(t, e, "basic.pdf")
	g := loadGolden(t)

	hits, err := e.Search(context.Background(), g.Query)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) != len(g.Hits) {
		t.Fatalf("ocorrências = %d, golden tem %d", len(hits), len(g.Hits))
	}
	for i, want := range g.Hits {
		got := hits[i]
		if got.Page != want.Page {
			t.Fatalf("ocorrência %d na página %d, golden diz %d", i, got.Page, want.Page)
		}
		if len(got.Rects) != len(want.Rects) {
			t.Fatalf("ocorrência %d tem %d rects, golden tem %d", i, len(got.Rects), len(want.Rects))
		}
		for j, wr := range want.Rects {
			r := got.Rects[j]
			obtido := []float64{r.X0, r.Y0, r.X1, r.Y1}
			for k := range wr {
				if math.Abs(obtido[k]-wr[k]) > tolerancePt {
					t.Fatalf("rect %d/%d coord %d = %.2f, golden %.2f (tolerância %.2f pt); obtido %v", i, j, k, obtido[k], wr[k], tolerancePt, obtido)
				}
			}
		}
	}
}

// AC3.2: maiúsculas e minúsculas devolvem as mesmas páginas e os mesmos rects.
func TestSearchIgnoraCaixa(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "basic.pdf")
	ctx := context.Background()
	minus, err := e.Search(ctx, "termo-conhecido")
	if err != nil {
		t.Fatal(err)
	}
	maius, err := e.Search(ctx, "TERMO-CONHECIDO")
	if err != nil {
		t.Fatal(err)
	}
	if len(minus) != 1 || !reflect.DeepEqual(minus, maius) {
		t.Fatalf("minúscula %+v != maiúscula %+v", minus, maius)
	}
}

// AC3.3: termo ausente dá lista vazia e nenhum erro.
func TestSearchTermoAusente(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "basic.pdf")
	hits, err := e.Search(context.Background(), "nao-existe-nesta-pagina")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("hits = %+v, quer vazio", hits)
	}
}

// Query inválida é recusada com o sentinela, antes de tocar no motor.
func TestSearchQueryInvalida(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "basic.pdf")
	for _, q := range []string{"", "   ", strings.Repeat("a", 257), "termo" + string(rune(0x202E)) + "txt"} {
		_, err := e.Search(context.Background(), q)
		if !errors.Is(err, domain.ErrSearchQuery) {
			t.Fatalf("Search(%q) = %v, quer ErrSearchQuery", q, err)
		}
	}
}

// Cancelamento do chamador devolve o erro dele, não um resultado parcial.
func TestSearchCtxCancelado(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "basic.pdf")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := e.Search(ctx, "termo-conhecido")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Search com ctx cancelado = %v, quer context.Canceled", err)
	}
}

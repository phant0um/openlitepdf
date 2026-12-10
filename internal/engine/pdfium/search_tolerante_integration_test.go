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

// TestBuscaTolerante é a tabela do Diagnóstico da spec 006 (AC25.3) com o motor real, em
// acentos.pdf. Negativo plantado: voltar ao FPDFText_FindStart do PDFium reprova as linhas acao,
// prototipo e "aspas", que ele não acha.
func TestBuscaTolerante(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "acentos.pdf")
	casos := []struct {
		termo, querTermo string
		quer, rects      int
	}{
		{"ação", "ação", 1, 1},
		{"AÇÃO", "ação", 1, 1},
		{"acao", "ação", 1, 1},
		// A palavra partida ocupa duas linhas, então tem dois retângulos (AC25.2).
		{"prototipo", "proto-tipo", 1, 2},
		{"proto-tipo", "", 0, 0},
		{`"aspas"`, "“aspas”", 1, 1},
		{"comeca aqui proto", "comeca aqui proto", 1, 2},
		{"ausente", "", 0, 0},
	}
	for _, c := range casos {
		hits, err := e.Search(context.Background(), c.termo)
		if err != nil {
			t.Fatalf("Search(%q): %v", c.termo, err)
		}
		if len(hits) != c.quer {
			t.Errorf("Search(%q): %d ocorrências; quer %d", c.termo, len(hits), c.quer)
			continue
		}
		if c.quer == 0 {
			continue
		}
		if h := hits[0]; h.Termo != c.querTermo || len(h.Rects) != c.rects || h.Page != 1 {
			t.Errorf("Search(%q): Termo %q, %d rects, Página %d; quer %q, %d, 1", c.termo, h.Termo, len(h.Rects), h.Page, c.querTermo, c.rects)
		}
	}
}

// TestBuscaToleranteTetoEPaginaGigante: o teto de ocorrências continua valendo com a busca nova
// (AC25.4), e a Página gigante não quebra a leitura do texto inteiro.
func TestBuscaToleranteTetoEPaginaGigante(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "hostile-giant-page.pdf")
	hits, err := e.Search(context.Background(), "gigante")
	if err != nil || len(hits) != 1 {
		t.Fatalf("Página gigante: %d ocorrências, err %v; quer 1 sem erro", len(hits), err)
	}
}

// TestSearchPageRespeitaTeto: o teto de ocorrências continua valendo com a busca nova (AC25.4).
// HOW pela searchPage com room 1: o teto real (maxSearchHits, 10.000) pediria uma fixture enorme, e
// a regra é a mesma para qualquer room. "a" aparece várias vezes em acentos.pdf. Negativo plantado:
// tirar a checagem do teto devolve todas e reprova.
func TestSearchPageRespeitaTeto(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "acentos.pdf")
	hits, over, err := e.searchPage(1, "a", 1)
	if err != nil || len(hits) != 1 || !over {
		t.Fatalf("searchPage(room 1) = %d ocorrências, over %v, err %v; quer 1, true, nil", len(hits), over, err)
	}
	hits, over, err = e.searchPage(1, "papel", 5)
	if err != nil || len(hits) != 1 || over {
		t.Fatalf("searchPage(papel, room 5) = %d, over %v, err %v; quer 1, false, nil", len(hits), over, err)
	}
}

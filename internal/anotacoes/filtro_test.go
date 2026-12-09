package anotacoes

import (
	"errors"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/engine/fake"
)

// popupsSinteticos gera n Popups com índice distinto, como o PDF traz para cada realce com comentário.
func popupsSinteticos(pagina, n int) []engine.AnnotInfo {
	out := make([]engine.AnnotInfo, n)
	for i := range out {
		out[i] = engine.AnnotInfo{Page: pagina, Subtype: "Popup", AnnotsIndex: i,
			Rect: domain.Rect{X0: float64(i % 150), Y0: 20, X1: float64(i%150) + 1, Y1: 21}}
	}
	return out
}

// AC14.1: realce com Popup filho e um Link vira uma linha só, a do realce, com o trecho e o comentário
// que vieram da pai. Negativo plantado: sem o filtro em Monta, saem três linhas e este teste reprova.
func TestMontaRealcePopupLinkVirouUmaLinha(t *testing.T) {
	doc := []engine.AnnotInfo{
		{Page: 1, Subtype: "Highlight", AnnotsIndex: 0, Contents: "comentário",
			Quads: []domain.Quad{quadEm(10, 10, 50, 20)}},
		{Page: 1, Subtype: "Popup", AnnotsIndex: 1, Rect: domain.Rect{X0: 60, Y0: 60, X1: 90, Y1: 80}},
		{Page: 1, Subtype: "Link", AnnotsIndex: 2, Rect: domain.Rect{X0: 0, Y0: 0, X1: 5, Y1: 5}},
	}
	rows, cortou := Monta(doc, nil, paginaCom(0), leituraFixa("texto marcado"))
	if cortou {
		t.Fatal("cortou = true com 3 anotações; quer false")
	}
	if len(rows) != 1 {
		t.Fatalf("linhas = %d (%+v); quer 1", len(rows), rows)
	}
	if rows[0].Subtype != "Highlight" || rows[0].Excerpt != "texto marcado" || rows[0].Comment != "comentário" {
		t.Errorf("linha = %+v; quer realce com trecho e comentário da pai", rows[0])
	}
}

// AC14.1: um Link sozinho não vira linha, nem mesmo com quads. Sem o filtro ele entraria como linha
// com trecho indisponível, que é o defeito do Michel.
func TestMontaLinkSozinhoNaoVira(t *testing.T) {
	doc := []engine.AnnotInfo{{Page: 1, Subtype: "Link", AnnotsIndex: 0, Quads: []domain.Quad{quadEm(0, 0, 5, 5)}}}
	rows, _ := Monta(doc, nil, paginaCom(0), leituraFixa(""))
	if len(rows) != 0 {
		t.Fatalf("linhas = %+v; quer nenhuma", rows)
	}
}

// AC14.3: o teto conta só as linhas que ficam. MaxAnnotsListed Popups seguidos de um realce: o realce
// entra e nada é cortado. Sem o filtro antes do teto, os Popups enchem o limite e o realce some.
// Negativo plantado: sem entraNoPainel na frente do teto, rows fica cheia e cortou vira true.
func TestMontaTetoConsomeSoLinhasQueFicam(t *testing.T) {
	doc := append(popupsSinteticos(1, domain.MaxAnnotsListed),
		engine.AnnotInfo{Page: 1, Subtype: "Highlight", AnnotsIndex: domain.MaxAnnotsListed,
			Contents: "último", Quads: []domain.Quad{quadEm(10, 10, 50, 20)}})
	rows, cortou := Monta(doc, nil, paginaCom(0), leituraFixa("trecho"))
	if cortou {
		t.Fatal("cortou = true; quer false, porque só 1 linha ficou")
	}
	if len(rows) != 1 || rows[0].Subtype != "Highlight" {
		t.Fatalf("linhas = %+v; quer só o realce", rows)
	}
}

// AC14.3 no caminho de Linhas: a leitura não para antes do realce. A primeira página tem exatamente
// MaxAnnotsListed Popups (o motor não corta), a segunda tem um realce. Sem a contagem que ignora
// Popup, Linhas soma o total bruto, passa do teto na segunda página e devolve ErrAnnotsTruncated.
// Negativo plantado: contar doc bruto em Linhas reprova.
func TestLinhasTetoContaSoLinhasQueFicam(t *testing.T) {
	pags := []fake.FakePage{
		{Info: engine.PageInfo{MediaBox: domain.Rect{X1: 200, Y1: 100}},
			Annots: popupsSinteticos(1, domain.MaxAnnotsListed)},
		{Info: engine.PageInfo{MediaBox: domain.Rect{X1: 200, Y1: 100}},
			Annots: []engine.AnnotInfo{{Page: 2, Subtype: "Highlight", AnnotsIndex: 0,
				Quads: []domain.Quad{quadEm(10, 10, 50, 20)}}}},
	}
	f := abreFake(t, pags...)
	info := []engine.PageInfo{paginaCom(0)[0], paginaCom(0)[0]}
	rows, err := Linhas(f, info, nil)
	if err != nil {
		t.Fatalf("err = %v; quer nil, porque só 1 linha ficou", err)
	}
	if len(rows) != 1 || rows[0].Subtype != "Highlight" {
		t.Fatalf("linhas = %+v; quer só o realce", rows)
	}
}

// Tabela do predicado: marcações e as demais anotações ficam; Popup e Link saem. Negativo plantado:
// trocar a condição por "só Highlight" reprova o Text e o Ink.
func TestEntraNoPainel(t *testing.T) {
	casos := map[string]bool{
		"Highlight": true, "Underline": true, "Text": true, "Ink": true, "Square": true,
		"Popup": false, "Link": false,
	}
	for subtipo, want := range casos {
		if got := entraNoPainel(subtipo); got != want {
			t.Errorf("entraNoPainel(%q) = %v; quer %v", subtipo, got, want)
		}
	}
}

// Sem anotação alguma o caminho segue igual: nenhum erro e nenhuma linha.
func TestLinhasSemAnotacoes(t *testing.T) {
	f := abreFake(t, fake.FakePage{Info: engine.PageInfo{MediaBox: domain.Rect{X1: 200, Y1: 100}}})
	rows, err := Linhas(f, paginaCom(0), nil)
	if err != nil && !errors.Is(err, engine.ErrAnnotsTruncated) {
		t.Fatalf("err = %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("linhas = %d; quer 0", len(rows))
	}
}

package anotacoes

import (
	"strings"
	"testing"
	"unicode/utf8"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// TestMontaPreencheTextoCompleto prova que Monta leva o texto inteiro para PanelRow.Texto. WHY 120
// runas: passa do teto do painel (80), então um Texto que fosse o Excerpt cortado reprovaria aqui.
// Negativo plantado: Monta sem TextoCopia deixa Texto vazio e este teste reprova.
func TestMontaPreencheTextoCompleto(t *testing.T) {
	texto := strings.Repeat("a", 120)
	doc := []engine.AnnotInfo{{
		Page: 1, Subtype: "Highlight", AnnotsIndex: 0,
		Rect:  domain.Rect{X0: 0, Y0: 10, X1: 5, Y1: 15},
		Quads: []domain.Quad{quadEm(0, 10, 5, 15)},
	}}
	rows, _ := Monta(doc, nil, paginaCom(0), leituraFixa(texto))
	if len(rows) != 1 {
		t.Fatalf("linhas = %d, quer 1", len(rows))
	}
	if rows[0].Texto != texto {
		t.Errorf("Texto = %d runas, quer %d", utf8.RuneCountInString(rows[0].Texto), len(texto))
	}
	if n := utf8.RuneCountInString(rows[0].Excerpt); n > domain.ExcerptMax {
		t.Errorf("Excerpt = %d runas, passou do painel (%d)", n, domain.ExcerptMax)
	}
}

// TestMontaTextoCortaEmLimite confere o teto de 4.096 runas em Texto, com "…" no fim. WHY o
// mesmo teto da citação: o export e a citação não podem divergir sobre quanto texto copiam.
func TestMontaTextoCortaEmLimite(t *testing.T) {
	doc := []engine.AnnotInfo{{
		Page: 1, Subtype: "Underline", AnnotsIndex: 0,
		Rect:  domain.Rect{X0: 0, Y0: 10, X1: 5, Y1: 15},
		Quads: []domain.Quad{quadEm(0, 10, 5, 15)},
	}}
	rows, _ := Monta(doc, nil, paginaCom(0), leituraFixa(strings.Repeat("b", 5000)))
	if n := utf8.RuneCountInString(rows[0].Texto); n != 4097 {
		t.Errorf("Texto = %d runas, quer 4097 (4096 + reticência)", n)
	}
}

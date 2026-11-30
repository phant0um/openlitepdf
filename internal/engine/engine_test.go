package engine

import (
	"reflect"
	"testing"

	"openlitepdf/internal/domain"
)

// Visible segue ADR 0005 Emenda 1. Cada caso muda um campo sozinho para provar que a regra
// é independente e que nenhum campo "mascara" o outro por engano.
func TestAnnotInfoVisible(t *testing.T) {
	base := AnnotInfo{
		Subtype: "Highlight",
		Rect:    domain.Rect{X0: 0, Y0: 0, X1: 10, Y1: 10},
		CA:      1,
	}
	cases := []struct {
		name string
		edit func(a *AnnotInfo)
		want bool
	}{
		{"base visível", func(a *AnnotInfo) {}, true},
		{"Invisible sozinho esconde", func(a *AnnotInfo) { a.Flags = FlagInvisible }, false},
		{"Hidden sozinho esconde", func(a *AnnotInfo) { a.Flags = FlagHidden }, false},
		{"NoView sozinho esconde", func(a *AnnotInfo) { a.Flags = FlagNoView }, false},
		{"Print sozinho não esconde", func(a *AnnotInfo) { a.Flags = FlagPrint }, true},
		{"CA 0 esconde", func(a *AnnotInfo) { a.CA = 0 }, false},
		{"CA 0,09 esconde (abaixo de 0,1)", func(a *AnnotInfo) { a.CA = 0.09 }, false},
		{"CA 0,1 visível (limite não é < 0,1)", func(a *AnnotInfo) { a.CA = 0.1 }, true},
		{"CA 0,5 visível", func(a *AnnotInfo) { a.CA = 0.5 }, true},
		{"HasOC esconde", func(a *AnnotInfo) { a.HasOC = true }, false},
		{"Rect com área 0 esconde", func(a *AnnotInfo) { a.Rect = domain.Rect{X0: 0, Y0: 0, X1: 0, Y1: 10} }, false},
		{"Rect invertido com área > 0 visível", func(a *AnnotInfo) { a.Rect = domain.Rect{X0: 10, Y0: 10, X1: 0, Y1: 0} }, true},

		// Emenda 2 (2026-11-30): /AP ausente conta como visível só em Highlight, Underline e Text.
		// Cada linha tem o par negativo logo abaixo, para a exceção não virar regra geral.
		{"Highlight sem /AP visível (Emenda 2)", func(a *AnnotInfo) { a.HasAP = false }, true},
		{"Underline sem /AP visível (Emenda 2)", func(a *AnnotInfo) { a.Subtype = "Underline" }, true},
		{"Text sem /AP visível (Emenda 2)", func(a *AnnotInfo) { a.Subtype = "Text" }, true},
		{"Square sem /AP esconde (par negativo: fora da exceção)", func(a *AnnotInfo) { a.Subtype = "Square" }, false},
		{"Highlight com /AP vazio esconde (hidden-dup-ap.pdf)", func(a *AnnotInfo) { a.HasAP = true; a.APDrawable = false }, false},
		{"Text com /AP vazio esconde (mesma regra de /AP presente)", func(a *AnnotInfo) { a.Subtype = "Text"; a.HasAP = true; a.APDrawable = false }, false},
		{"Square com /AP vazio esconde", func(a *AnnotInfo) { a.Subtype = "Square"; a.HasAP = true; a.APDrawable = false }, false},
		{"Square com /AP desenhável visível", func(a *AnnotInfo) { a.Subtype = "Square"; a.HasAP = true; a.APDrawable = true }, true},
		{"Highlight com /AP desenhável visível", func(a *AnnotInfo) { a.HasAP = true; a.APDrawable = true }, true},
		{"/AP desenhável não salva Hidden", func(a *AnnotInfo) { a.Flags = FlagHidden; a.HasAP = true; a.APDrawable = true }, false},
		{"/AP desenhável não salva /OC", func(a *AnnotInfo) { a.HasOC = true; a.HasAP = true; a.APDrawable = true }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := base
			c.edit(&a)
			if got := a.Visible(); got != c.want {
				t.Fatalf("Visible() = %v, quer %v", got, c.want)
			}
		})
	}
}

// Highlight usa QuadPoints achatados na ordem gravada; é isso que a chave canônica do ADR 0005 pega.
func TestKeyFieldsHighlightAchataQuads(t *testing.T) {
	q1 := domain.Quad{1, 2, 3, 4, 5, 6, 7, 8}
	q2 := domain.Quad{9, 10, 11, 12, 13, 14, 15, 16}
	a := AnnotInfo{Page: 3, Subtype: "Highlight", Quads: []domain.Quad{q1, q2}, Contents: "nota"}
	got := a.KeyFields()
	want := domain.KeyFields{
		Page:    3,
		Subtype: "Highlight",
		Coords:  []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		Text:    "nota",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("KeyFields() = %+v, quer %+v", got, want)
	}
}

// Nota (Text) usa o Rect, não os quads, mesmo que a anotação traga quads por engano.
func TestKeyFieldsTextUsaRect(t *testing.T) {
	a := AnnotInfo{
		Page:     1,
		Subtype:  "Text",
		Rect:     domain.Rect{X0: 1, Y0: 2, X1: 3, Y1: 4},
		Quads:    []domain.Quad{{9, 9, 9, 9, 9, 9, 9, 9}},
		Contents: "x",
	}
	got := a.KeyFields()
	want := []float64{1, 2, 3, 4}
	if !reflect.DeepEqual(got.Coords, want) {
		t.Fatalf("Coords = %v, quer %v", got.Coords, want)
	}
}

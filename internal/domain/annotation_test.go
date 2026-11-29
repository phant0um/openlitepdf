package domain

import (
	"errors"
	"math"
	"strings"
	"testing"
)

// pageBox é o MediaBox de uma página Letter em pontos PDF, usado como caixa padrão
// nos casos. Origem zero e canto superior direito conhecido tornam as bordas óbvias.
var pageBox = Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}

// quadOK é um quad simples dentro de pageBox, válido em todos os casos que não
// estão testando ele mesmo.
var quadOK = []float64{10, 10, 100, 10, 100, 20, 10, 20}

// zeros gera n*8 valores em (0,0): dentro de pageBox porque a borda é inclusiva.
// Serve para medir contagem sem precisar de coordenadas reais.
func zeros(nQuads int) []float64 {
	return make([]float64, nQuads*8)
}

func TestParseQuads(t *testing.T) {
	nan := math.NaN()
	inf := math.Inf(1)
	cases := []struct {
		name    string
		vals    []float64
		media   Rect
		wantErr error
		wantN   int
	}{
		{"quad válido simples", quadOK, pageBox, nil, 1},
		{"vazio", nil, pageBox, ErrQuadEmpty, 0},
		{"7 valores não é múltiplo de 8", []float64{1, 2, 3, 4, 5, 6, 7}, pageBox, ErrQuadCount, 0},
		{"1025 quads passam do teto", zeros(MaxQuads + 1), pageBox, ErrQuadTooMany, 0},
		{"exatamente 1024 quads ok", zeros(MaxQuads), pageBox, nil, MaxQuads},
		{"NaN", []float64{10, 10, nan, 10, 100, 20, 10, 20}, pageBox, ErrQuadNonFinite, 0},
		{"+Inf", []float64{10, 10, 100, 10, inf, 20, 10, 20}, pageBox, ErrQuadNonFinite, 0},
		{"-Inf", []float64{10, 10, 100, 10, 100, math.Inf(-1), 10, 20}, pageBox, ErrQuadNonFinite, 0},
		{"ponto na borda do MediaBox ok", []float64{0, 0, 612, 0, 612, 792, 0, 792}, pageBox, nil, 1},
		{"0,001 fora da borda esquerda", []float64{-0.001, 10, 100, 10, 100, 20, 10, 20}, pageBox, ErrQuadOutOfBounds, 0},
		{"MediaBox invertido aceito", quadOK, Rect{X0: 612, Y0: 792, X1: 0, Y1: 0}, nil, 1},
		{"origem não zero dentro", []float64{150, 250, 200, 300, 200, 350, 150, 350}, Rect{X0: 100, Y0: 200, X1: 300, Y1: 400}, nil, 1},
		{"origem não zero fora", []float64{50, 250, 200, 300, 200, 350, 150, 350}, Rect{X0: 100, Y0: 200, X1: 300, Y1: 400}, ErrQuadOutOfBounds, 0},
		// Ordem de checagem: NaN vence fora-da-caixa, porque finitude vem antes de limites.
		{"NaN antes de fora da caixa", []float64{-5, -5, nan, 0, 100, 20, 10, 20}, pageBox, ErrQuadNonFinite, 0},
		// Contagem vem antes de finitude: 7 valores com NaN ainda é ErrQuadCount.
		{"contagem antes de finitude", []float64{nan, 1, 2, 3, 4, 5, 6}, pageBox, ErrQuadCount, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseQuads(tc.vals, tc.media)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("erro = %v, quer %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && len(got) != tc.wantN {
				t.Fatalf("len = %d, quer %d", len(got), tc.wantN)
			}
		})
	}
}

func TestValidateText(t *testing.T) {
	cases := []struct {
		name    string
		s       string
		wantErr error
	}{
		{"vazio ok", "", nil},
		{"ascii ok", "abc", nil},
		{"4096 bytes ok", strings.Repeat("a", MaxTextBytes), nil},
		{"4097 bytes muito longo", strings.Repeat("a", MaxTextBytes+1), ErrTextTooLong},
		// "é" tem 2 bytes em UTF-8. Contar runes deixaria 2048 "é" passar com 4096
		// bytes e aceitaria até 4096 runes (8192 bytes). O limite é de bytes, porque
		// é o que vai para o PDF; o caso 2049 prova que a contagem é por byte.
		{"2048 runes multibyte = 4096 bytes ok", strings.Repeat("é", 2048), nil},
		{"2049 runes multibyte = 4098 bytes longo", strings.Repeat("é", 2049), ErrTextTooLong},
		{"UTF-8 inválido", "\xff", ErrTextEncoding},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateText(tc.s)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("erro = %v, quer %v", err, tc.wantErr)
			}
		})
	}
}

func TestRectNormalize(t *testing.T) {
	got := Rect{X0: 612, Y0: 792, X1: 0, Y1: 0}.Normalize()
	want := Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}
	if got != want {
		t.Fatalf("Normalize = %+v, quer %+v", got, want)
	}
}

func TestRectContainsInclusive(t *testing.T) {
	r := Rect{X0: 0, Y0: 0, X1: 10, Y1: 10}
	cases := []struct {
		name string
		x, y float64
		want bool
	}{
		{"canto inferior inclusivo", 0, 0, true},
		{"canto superior inclusivo", 10, 10, true},
		{"meio", 5, 5, true},
		{"x além da borda", 10.0001, 5, false},
		{"y abaixo da borda", 5, -0.001, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := r.Contains(tc.x, tc.y); got != tc.want {
				t.Fatalf("Contains(%v,%v) = %v, quer %v", tc.x, tc.y, got, tc.want)
			}
		})
	}
}

func TestParseAnnotType(t *testing.T) {
	cases := []struct {
		in      string
		want    AnnotType
		wantErr error
	}{
		{"highlight", Highlight, nil},
		{"underline", Underline, nil},
		{"note", Note, nil},
		{"desconhecido", 0, ErrAnnotType},
		{"Highlight", 0, ErrAnnotType}, // case-sensitive: maiúscula não é o contrato da CLI
		{"", 0, ErrAnnotType},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := ParseAnnotType(tc.in)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("erro = %v, quer %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && got != tc.want {
				t.Fatalf("tipo = %v, quer %v", got, tc.want)
			}
		})
	}
}

func TestAnnotTypeString(t *testing.T) {
	cases := map[AnnotType]string{Highlight: "highlight", Underline: "underline", Note: "note"}
	for typ, want := range cases {
		if got := typ.String(); got != want {
			t.Fatalf("String() = %q, quer %q", got, want)
		}
	}
}

func TestAnnotationValidate(t *testing.T) {
	nan := math.NaN()
	quad := Quad{10, 10, 100, 10, 100, 20, 10, 20}
	cases := []struct {
		name    string
		a       Annotation
		wantErr error
	}{
		{"highlight válido", Annotation{Page: 1, Type: Highlight, Quads: []Quad{quad}}, nil},
		{"underline válido", Annotation{Page: 1, Type: Underline, Quads: []Quad{quad}}, nil},
		{"note válida", Annotation{Page: 1, Type: Note, Text: "oi"}, nil},
		{"página 0", Annotation{Page: 0, Type: Note, Text: "oi"}, ErrPageRange},
		{"página pageCount+1", Annotation{Page: 4, Type: Note, Text: "oi"}, ErrPageRange},
		{"última página ok", Annotation{Page: 3, Type: Note, Text: "oi"}, nil},
		{"highlight sem quad", Annotation{Page: 1, Type: Highlight}, ErrQuadEmpty},
		{"note sem texto", Annotation{Page: 1, Type: Note, Text: ""}, ErrTextEmpty},
		{"note texto longo", Annotation{Page: 1, Type: Note, Text: strings.Repeat("a", MaxTextBytes+1)}, ErrTextTooLong},
		{"note texto inválido", Annotation{Page: 1, Type: Note, Text: "\xff"}, ErrTextEncoding},
		{"quad fora do MediaBox", Annotation{Page: 1, Type: Highlight, Quads: []Quad{{-1, 10, 100, 10, 100, 20, 10, 20}}}, ErrQuadOutOfBounds},
		{"quad com NaN", Annotation{Page: 1, Type: Highlight, Quads: []Quad{{nan, 10, 100, 10, 100, 20, 10, 20}}}, ErrQuadNonFinite},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.a.Validate(3, pageBox)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("erro = %v, quer %v", err, tc.wantErr)
			}
		})
	}
}

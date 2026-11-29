package domain

import (
	"regexp"
	"testing"
)

// Os casos de Centi usam fronteiras x,xx5 de propósito: é ali que 1.005*100 em float
// erra e o ADR 0005 exige o arredondamento decimal.
func TestCenti(t *testing.T) {
	casos := []struct {
		nome string
		x    float64
		want int64
	}{
		{"fronteira 1.005 sobe", 1.005, 101},
		{"abaixo da fronteira desce", 1.004, 100},
		{"negativo fronteira afasta do zero", -1.005, -101},
		{"0.004 zera", 0.004, 0},
		{"negativo 0.004 zera sem sinal", -0.004, 0},
		{"2.675 é 2.67499 em binário, mas a representação curta é 2.675", 2.675, 268},
		{"inteiro vira centésimos", 100, 10000},
		{"soma com erro de binário", 0.1 + 0.2, 30},
		{"1e-7 zera", 1e-7, 0},
		{"72.125 sobe", 72.125, 7213},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := Centi(c.x); got != c.want {
				t.Fatalf("Centi(%v) = %d, quero %d", c.x, got, c.want)
			}
		})
	}
}

func TestFormatCenti(t *testing.T) {
	casos := []struct {
		c    int64
		want string
	}{
		{0, "0.00"},
		{-1, "-0.01"},
		{101, "1.01"},
		{-101, "-1.01"},
		{10000, "100.00"},
		{-10000, "-100.00"},
	}
	for _, c := range casos {
		if got := FormatCenti(c.c); got != c.want {
			t.Fatalf("FormatCenti(%d) = %q, quero %q", c.c, got, c.want)
		}
	}
}

func TestPDFSubtype(t *testing.T) {
	casos := map[AnnotType]string{Highlight: "Highlight", Underline: "Underline", Note: "Text"}
	for tipo, want := range casos {
		if got := PDFSubtype(tipo); got != want {
			t.Fatalf("PDFSubtype(%v) = %q, quero %q", tipo, got, want)
		}
	}
}

func TestCanonicalHighlightDoisQuads(t *testing.T) {
	f := KeyFields{
		Page:    3,
		Subtype: "Highlight",
		Coords: []float64{
			72, 700, 200, 700, 200, 715, 72, 715,
			72, 680, 150, 680, 150, 695, 72, 695,
		},
		Text: "dois quads",
	}
	want := "3|Highlight|72.00,700.00,200.00,700.00,200.00,715.00,72.00,715.00;72.00,680.00,150.00,680.00,150.00,695.00,72.00,695.00|dois quads"
	if got := Canonical(f); got != want {
		t.Fatalf("Canonical = %q\nquero       %q", got, want)
	}
}

func TestCanonicalNotaRect(t *testing.T) {
	f := KeyFields{Page: 1, Subtype: "Text", Coords: []float64{50, 600, 70, 620}, Text: "nota"}
	want := "1|Text|50.00,600.00,70.00,620.00|nota"
	if got := Canonical(f); got != want {
		t.Fatalf("Canonical = %q, quero %q", got, want)
	}
}

func TestCanonicalMenosZeroNaoSaiNegativo(t *testing.T) {
	f := KeyFields{Page: 1, Subtype: "Text", Coords: []float64{-0.001, 100, 50, 120}, Text: "x"}
	want := "1|Text|0.00,100.00,50.00,120.00|x"
	if got := Canonical(f); got != want {
		t.Fatalf("Canonical = %q, quero %q", got, want)
	}
}

func TestCanonicalTextoNFC(t *testing.T) {
	nfd := KeyFields{Page: 1, Subtype: "Text", Coords: []float64{1, 2, 3, 4}, Text: "e" + string([]rune{0x0301})}
	nfc := KeyFields{Page: 1, Subtype: "Text", Coords: []float64{1, 2, 3, 4}, Text: "é"}
	if Canonical(nfd) != Canonical(nfc) {
		t.Fatalf("NFD e NFC precisam da mesma forma canônica:\n%q\n%q", Canonical(nfd), Canonical(nfc))
	}
}

var hexRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

func TestKeyTem32HexMinusculos(t *testing.T) {
	f := KeyFields{Page: 1, Subtype: "Text", Coords: []float64{1, 2, 3, 4}, Text: "x"}
	if k := DedupKey(f); !hexRe.MatchString(k) {
		t.Fatalf("Key = %q, quero 32 hex minúsculos", k)
	}
}

func TestNMLabelPrefixo(t *testing.T) {
	f := KeyFields{Page: 1, Subtype: "Text", Coords: []float64{1, 2, 3, 4}, Text: "x"}
	if got, want := NMLabel(f), "olp-"+DedupKey(f); got != want {
		t.Fatalf("NMLabel = %q, quero %q", got, want)
	}
}

// base monta uma nota com Rect em [x0,y0,x1,y1] na página 1 com texto dado, para os
// casos de SameFields. Mantém cada teste sobre uma diferença só.
func base(x0 float64, texto string) KeyFields {
	return KeyFields{Page: 1, Subtype: "Text", Coords: []float64{x0, 600, 70, 620}, Text: texto}
}

func TestSameFieldsDiferencaPequenaIgual(t *testing.T) {
	if !SameFields(base(72.000, "x"), base(72.004, "x")) {
		t.Fatal("0,004 pt de diferença deve ser duplicata")
	}
}

func TestSameFieldsDiferencaGrandeDiferente(t *testing.T) {
	if SameFields(base(72.00, "x"), base(72.02, "x")) {
		t.Fatal("0,02 pt de diferença não é duplicata")
	}
}

func TestSameFieldsUmCentesimoIgual(t *testing.T) {
	if !SameFields(base(72.00, "x"), base(72.01, "x")) {
		t.Fatal("diferença exata de 1 centésimo deve ser duplicata")
	}
}

func TestSameFieldsDoisCentesimosDiferente(t *testing.T) {
	if SameFields(base(72.00, "x"), base(72.02, "x")) {
		t.Fatal("diferença de 2 centésimos não é duplicata")
	}
}

func TestSameFieldsOutraPagina(t *testing.T) {
	a := base(72, "x")
	b := base(72, "x")
	b.Page = 2
	if SameFields(a, b) {
		t.Fatal("página diferente não é duplicata")
	}
}

func TestSameFieldsSubtipo(t *testing.T) {
	a := base(72, "x")
	b := base(72, "x")
	b.Subtype = "Square"
	if SameFields(a, b) {
		t.Fatal("subtipo diferente não é duplicata")
	}
}

func TestSameFieldsTextoNFDxNFC(t *testing.T) {
	a := base(72, "e"+string([]rune{0x0301}))
	b := base(72, "é")
	if !SameFields(a, b) {
		t.Fatal("texto NFD e NFC iguais depois de normalizar devem ser duplicata")
	}
}

func TestSameFieldsQuantidadeDeCoords(t *testing.T) {
	a := KeyFields{Page: 1, Subtype: "Text", Coords: []float64{1, 2, 3, 4}, Text: "x"}
	b := KeyFields{Page: 1, Subtype: "Text", Coords: []float64{1, 2, 3, 4, 5, 6, 7, 8}, Text: "x"}
	if SameFields(a, b) {
		t.Fatal("quantidade de coordenadas diferente não é duplicata")
	}
}

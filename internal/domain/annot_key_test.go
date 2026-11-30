package domain

import "testing"

// quadEm monta um quad com a coordenada x0 trocada; o resto é a referência do AC4.1.
func quadEm(x0 float64) Quad {
	return Quad{x0, 700, 200, 700, 72, 688, 200, 688}
}

// TestAnnotKeyFieldsFronteiraCentesimo prova a tolerância do ADR 0005 (|Centi(a)-Centi(b)| <= 1)
// nos pontos de borda. 72.005 vira 7201 (half-away-from-zero), então empata com 72.01. Um
// 72.00 contra 72.02 tem diferença de 2 centésimos e não é duplicata.
func TestAnnotKeyFieldsFronteiraCentesimo(t *testing.T) {
	campos := func(x0 float64) KeyFields {
		return AnnotKeyFields(1, Highlight, []Quad{quadEm(x0)}, "")
	}
	casos := []struct {
		nome string
		a, b float64
		want bool
	}{
		{"72.005 contra 72.01 é duplicata (fronteira x,xx5)", 72.005, 72.01, true},
		{"72.004 contra 72.01 é duplicata (diferença de 1 centésimo após quantizar)", 72.004, 72.01, true},
		{"72.00 contra 72.02 não é duplicata (2 centésimos)", 72.00, 72.02, false},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := SameFields(campos(c.a), campos(c.b)); got != c.want {
				t.Fatalf("SameFields(%v, %v) = %v, quer %v", c.a, c.b, got, c.want)
			}
		})
	}
}

// TestNMIgualAoCodigoAnterior prova que o /NM não mudou com a extração. A referência é montada
// à mão com a forma que o worker usava antes da T037: highlight/underline sem texto, nota com o
// Rect de 20 pt a partir do primeiro quad. Se algum campo mudar, o rótulo gravado muda, e o
// rótulo de uma marca antiga deixa de bater com a chave nova.
func TestNMIgualAoCodigoAnterior(t *testing.T) {
	q := quadEm(72)
	coords := []float64{72, 700, 200, 700, 72, 688, 200, 688}

	for _, tipo := range []struct {
		nome   string
		typ    AnnotType
		antigo KeyFields
	}{
		{"highlight", Highlight, KeyFields{Page: 1, Subtype: "Highlight", Coords: coords}},
		{"underline", Underline, KeyFields{Page: 1, Subtype: "Underline", Coords: coords}},
		{"nota", Note, KeyFields{Page: 1, Subtype: "Text", Coords: []float64{72, 680, 92, 700}, Text: "comentario"}},
	} {
		t.Run(tipo.nome, func(t *testing.T) {
			texto := ""
			if tipo.typ == Note {
				texto = "comentario"
			}
			novo := AnnotKeyFields(1, tipo.typ, []Quad{q}, texto)
			if NMLabel(novo) != NMLabel(tipo.antigo) {
				t.Fatalf("/NM mudou: novo %s, antigo %s", NMLabel(novo), NMLabel(tipo.antigo))
			}
		})
	}
}

// TestTextoEntraNaDecisaoEmHighlight segue o ADR 0005. Linha 17: a forma canônica tem o texto
// para todo subtipo; linha 46: a duplicata compara o texto NFC. Um highlight externo com
// Contents "X" e a mesma geometria NÃO é duplicata de um pedido sem texto. Nenhum campo fica
// de fora da comparação por ser highlight.
func TestTextoEntraNaDecisaoEmHighlight(t *testing.T) {
	pedido := AnnotKeyFields(1, Highlight, []Quad{quadEm(72)}, "")
	externo := KeyFields{Page: 1, Subtype: "Highlight", Coords: pedido.Coords, Text: "X"}
	if SameFields(pedido, externo) {
		t.Fatal("highlight com Contents \"X\" contou como duplicata; o ADR 0005 compara o texto")
	}
}

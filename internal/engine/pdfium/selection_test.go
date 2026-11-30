package pdfium

import (
	"testing"

	"openlitepdf/internal/domain"
)

// Caixa envolvente: a ordem dos quatro pontos não muda o retângulo. Um QuadPoints que
// grava o ponto superior primeiro daria uma caixa invertida se a função pegasse pontos fixos.
func TestQuadBoundsIndependeDaOrdem(t *testing.T) {
	ordenado := domain.Quad{10, 20, 50, 20, 10, 40, 50, 40}
	embaralhado := domain.Quad{50, 40, 10, 20, 50, 20, 10, 40}

	for _, q := range []domain.Quad{ordenado, embaralhado} {
		l, tp, r, b := quadBounds(q)
		if l != 10 || r != 50 || b != 20 || tp != 40 {
			t.Fatalf("quadBounds(%v) = l%v t%v r%v b%v; quer l10 t40 r50 b20", q, l, tp, r, b)
		}
	}
}

// Quad inclinado: a caixa é o retângulo mínimo que contém os quatro pontos, com o menor y
// em b (embaixo) e o maior em t (em cima).
func TestQuadBoundsInclinado(t *testing.T) {
	q := domain.Quad{0, 5, 30, 0, 2, 12, 28, 7}
	l, tp, r, b := quadBounds(q)
	if l != 0 || r != 30 || b != 0 || tp != 12 {
		t.Fatalf("quadBounds inclinado = l%v t%v r%v b%v; quer l0 t12 r30 b0", l, tp, r, b)
	}
}

// joinLines: quebra uma linha por quad, omite linha vazia e sanitiza. Cada caso plantado
// (ESC, bidi, C1) tem um negativo: se o sanitizador sumisse, o teste falharia.
func TestJoinLines(t *testing.T) {
	casos := []struct {
		nome  string
		lines []string
		quer  string
	}{
		{"uma linha", []string{"termo"}, "termo"},
		{"duas linhas", []string{"primeira linha", "segunda linha"}, "primeira linha\nsegunda linha"},
		// Linha vazia no meio não vira quebra inventada.
		{"vazia omitida", []string{"a", "", "b"}, "a\nb"},
		{"tudo vazio", []string{"", ""}, ""},
		{"sem linhas", nil, ""},
		// ESC é controle do terminal; a sequência vira texto comum, sem reinterpretar.
		{"ESC sai", []string{"\x1b[31mtexto"}, "[31mtexto"},
		// U+202E é o controle bidi que inverte a ordem visual (Trojan Source). Escrito como
		// escape para o caractere não sumir na leitura do código.
		{"bidi sai", []string{"abc\u202etxt"}, "abctxt"},
		// U+0085 é C1 (NEL). Escrito como escape Unicode: o byte cru 0x85 não é esse caractere.
		{"C1 sai", []string{"\u0085fim"}, "fim"},
		// Linha que só tinha controle vira vazia e some, sem deixar quebra sobrando.
		{"só controle some", []string{"a", "\u202e", "b"}, "a\nb"},
		// Tab é mantido no modo multilinha; só controle some.
		{"tab fica", []string{"a\tb"}, "a\tb"},
		// Espaço do fim da linha é artefato da caixa do quad e sai; recuo do início fica.
		{"espaço final sai", []string{"termo-conhecido ", "  recuo\t"}, "termo-conhecido\n  recuo"},
		// Linha só de espaço vira vazia e some.
		{"só espaço some", []string{"a", "   ", "b"}, "a\nb"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := joinLines(c.lines); got != c.quer {
				t.Fatalf("joinLines(%q) = %q; quer %q", c.lines, got, c.quer)
			}
		})
	}
}

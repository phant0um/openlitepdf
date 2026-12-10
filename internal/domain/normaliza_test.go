package domain

import (
	"slices"
	"testing"
)

// TestNormalizaRegras cobre cada regra da AC24.2 com o texto e o mapa de índices. O mapa diz, para
// cada rune do resultado, de qual rune da origem ela veio: é ele que leva a ocorrência de volta ao
// PDF. Negativos plantados: tirar o acento sem pular a marca (Mn) deixa "acã" e reprova; um mapa
// que não pula o U+FFFE desloca os índices de "tipo" e reprova.
func TestNormalizaRegras(t *testing.T) {
	casos := []struct {
		nome, s, quer string
		mapa          []int
	}{
		{"acento composto", "Ação", "acao", []int{0, 1, 2, 3}},
		{"acento já decomposto", "a\u0303o", "ao", []int{0, 2}},
		{"aspas curvas", "“Sim”", `"sim"`, []int{0, 1, 2, 3, 4}},
		{"aspas simples", "‘d’", "'d'", []int{0, 1, 2}},
		{"traço tipográfico", "a‐b", "a-b", []int{0, 1, 2}},
		{"hífen de fim de linha", "proto\uFFFEtipo", "prototipo", []int{0, 1, 2, 3, 4, 6, 7, 8, 9}},
		{"espaços e quebras", "a \r\n  b", "a b", []int{0, 1, 6}},
		{"tab e espaço sem quebra", "a\t\u00A0b", "a b", []int{0, 1, 3}},
		{"vazio", "", "", nil},
	}
	for _, c := range casos {
		got, mapa := Normaliza(c.s)
		if got != c.quer || !slices.Equal(mapa, c.mapa) {
			t.Errorf("%s: Normaliza(%q) = %q %v; quer %q %v", c.nome, c.s, got, mapa, c.quer, c.mapa)
		}
	}
}

// TestNormalizaMapaDentroDaOrigem: o texto do PDF é hostil, e um índice fora da origem pediria ao
// motor um caractere que não existe. Todo índice fica em [0, runes da origem) e não decresce.
func TestNormalizaMapaDentroDaOrigem(t *testing.T) {
	for _, s := range []string{"Ação “x” proto\uFFFEtipo  fim", "\uFFFE\uFFFE", "\u0301a", "日本語 ǅ"} {
		got, mapa := Normaliza(s)
		n := len([]rune(s))
		if len(mapa) != len([]rune(got)) {
			t.Fatalf("Normaliza(%q): %d índices para %d runes", s, len(mapa), len([]rune(got)))
		}
		for k, i := range mapa {
			if i < 0 || i >= n || (k > 0 && i < mapa[k-1]) {
				t.Fatalf("Normaliza(%q): índice %d = %d fora de [0, %d) ou decrescente", s, k, i, n)
			}
		}
	}
}

// TestOcorrencias prova a busca no texto normalizado e a volta aos índices da origem (AC24.1,
// AC24.3). Negativo plantado: devolver o índice do texto normalizado em vez do mapa reprova o caso
// do hífen, cujo tamanho na origem inclui o U+FFFE.
func TestOcorrencias(t *testing.T) {
	casos := []struct {
		nome, texto, termo string
		quer               [][2]int
	}{
		{"sem acento acha com acento", "a ação começa", "acao", [][2]int{{2, 4}}},
		{"com acento e caixa", "ação e Ação", "AÇÃO", [][2]int{{0, 4}, {7, 4}}},
		{"palavra partida", "proto\uFFFEtipo de", "prototipo", [][2]int{{0, 10}}},
		{"hífen no termo não acha a partida", "proto\uFFFEtipo", "proto-tipo", nil},
		{"aspas retas acham curvas", "“aspas”", `"aspas"`, [][2]int{{0, 7}}},
		{"atravessa a quebra", "fim\ncomeço", "fim comeco", [][2]int{{0, 10}}},
		{"sem sobreposição", "aaa", "aa", [][2]int{{0, 2}}},
		{"espaço nas pontas do termo", "um dois", " dois ", [][2]int{{3, 4}}},
		{"termo vazio depois de normalizar", "abc", "\u0301", nil},
		{"ausente", "abc", "x", nil},
	}
	for _, c := range casos {
		if got := Ocorrencias(c.texto, c.termo); !slices.Equal(got, c.quer) {
			t.Errorf("%s: Ocorrencias(%q, %q) = %v; quer %v", c.nome, c.texto, c.termo, got, c.quer)
		}
	}
}

package domain

import (
	"cmp"
	"slices"
)

// ExcerptMax é o teto do trecho em runes, reticência incluída. Conta runes e não bytes:
// um byte a mais cortaria um caractere acentuado ao meio e deixaria UTF-8 inválido.
const ExcerptMax = 80

// ExcerptUnavailable é o texto da linha quando não há trecho recuperável (AC9.4). A
// alternativa seria mostrar o comentário; o AC proíbe, porque o comentário é texto
// do autor e o trecho é o que está marcado no PDF. Confundir os dois engana quem lê.
const ExcerptUnavailable = "Trecho indisponível"

// PanelRow é uma linha do painel de anotações. Rect já vem em coordenadas rotacionadas,
// com y crescendo para cima (convenção PDF). Por isso "topo" é max(Y0,Y1), e "de cima
// para baixo" significa topo MAIOR primeiro, o contrário do que a leitura de tela sugere.
// Excerpt e Comment são campos distintos: o trecho vem do texto marcado, o comentário
// vem do autor, e o painel nunca troca um pelo outro.
type PanelRow struct {
	Page        int
	Subtype     string
	Rect        Rect
	Key         string
	AnnotsIndex int
	Excerpt     string
	// Texto é o texto inteiro sob a marcação, já em TextoCopia (teto de limiteTrechoRunas). Vazio
	// para nota ou marca sem texto. WHY campo novo e não Excerpt maior: o painel segue em uma linha
	// (80 runas), e o export precisa do texto todo sem mudar o que o painel mostra.
	Texto   string
	Comment string
}

// SortPanel ordena as linhas por página, depois de cima para baixo, depois de x, depois
// pela chave, e por último pela posição em /Annots. A ordem é a do AC9.4, e cada nível
// só entra quando o anterior empata.
//
// WHY slices.SortStableFunc: a ordem do AC9.4 termina em AnnotsIndex, que é único por
// anotação, então o estável só importa para linhas idênticas em tudo que a comparação
// lê. Estável garante que essas linhas não troquem de lugar entre duas execuções.
func SortPanel(rows []PanelRow) {
	slices.SortStableFunc(rows, comparePanel)
}

// comparePanel é a ordem do AC9.4. Cada cmp.Compare devolve 0 só quando os valores são
// iguais, então o próximo critério roda apenas no empate.
func comparePanel(a, b PanelRow) int {
	if c := cmp.Compare(a.Page, b.Page); c != 0 {
		return c
	}
	// Os argumentos estão trocados de propósito: topo desc. Com y crescendo para cima, o
	// topo maior é a linha mais alta na página, e precisa vir primeiro.
	if c := cmp.Compare(topo(b.Rect), topo(a.Rect)); c != 0 {
		return c
	}
	if c := cmp.Compare(esquerda(a.Rect), esquerda(b.Rect)); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Key, b.Key); c != 0 {
		return c
	}
	return cmp.Compare(a.AnnotsIndex, b.AnnotsIndex)
}

// topo e esquerda normalizam o Rect com max/min. Um Rect pode vir com Y0>Y1 ou X0>X1,
// e sem a normalização a mesma caixa ordenaria diferente conforme a ordem dos pares.
func topo(r Rect) float64     { return max(r.Y0, r.Y1) }
func esquerda(r Rect) float64 { return min(r.X0, r.X1) }

// PanelExcerpt devolve o trecho de uma linha do painel, pronto para mostrar. Só recebe
// o trecho: não há parâmetro para o comentário, e essa é a forma de garantir que o
// comentário nunca entre no lugar do trecho (AC9.4).
//
// Decisão do corte: o total, reticência incluída, fica em ExcerptMax. Por isso cortam-se
// ExcerptMax-1 runes e acrescenta-se "…" (uma rune). Assim o texto nunca passa do teto,
// e a reticência avisa que o trecho continua no PDF.
//
// A sanitização é Sanitize(SingleLine): controle, bidi e quebra viram espaço ou somem.
// Se sobra só espaço, o trecho é vazio e a linha mostra ExcerptUnavailable.
func PanelExcerpt(raw string) string {
	s := Sanitize(raw, SingleLine)
	if s == "" {
		return ExcerptUnavailable
	}
	rs := []rune(s)
	if len(rs) <= ExcerptMax {
		return s
	}
	return string(rs[:ExcerptMax-1]) + "…"
}

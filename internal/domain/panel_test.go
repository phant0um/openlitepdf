package domain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// linha monta uma linha do painel com só os campos da ordenação preenchidos. Os demais
// ficam vazios porque SortPanel não os lê; o teste precisa controlar só o que conta.
func linha(page int, r Rect, key string, idx int) PanelRow {
	return PanelRow{Page: page, Rect: r, Key: key, AnnotsIndex: idx}
}

// ordem devolve as chaves das linhas na ordem atual. Chave curta e única por linha
// deixa cada teste dizer em uma frase qual linha deveria vir antes de qual.
func ordem(rows []PanelRow) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Key)
	}
	return out
}

func igualOrdem(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Página primeiro: a linha da página 1 vem antes de qualquer linha da 2, mesmo que
// esteja mais embaixo na tela.
func TestSortPanelPaginaPrimeiro(t *testing.T) {
	rows := []PanelRow{
		linha(2, Rect{Y0: 500, Y1: 520}, "p2-alto", 0),
		linha(1, Rect{Y0: 10, Y1: 20}, "p1-baixo", 1),
	}
	SortPanel(rows)
	if got := ordem(rows); !igualOrdem(got, []string{"p1-baixo", "p2-alto"}) {
		t.Fatalf("ordem = %v; quer página 1 antes da 2", got)
	}
}

// Topo desc: y cresce para cima no PDF, então o topo maior (max(Y0,Y1)) vem primeiro.
// A linha com Y0>Y1 testa a normalização: o topo dela é Y0, não Y1.
func TestSortPanelTopoDescComInversao(t *testing.T) {
	rows := []PanelRow{
		linha(1, Rect{Y0: 50, Y1: 60}, "meio", 0),
		linha(1, Rect{Y0: 120, Y1: 100}, "topo-invertido", 1), // topo = 120
		linha(1, Rect{Y0: 10, Y1: 20}, "embaixo", 2),
	}
	SortPanel(rows)
	if got := ordem(rows); !igualOrdem(got, []string{"topo-invertido", "meio", "embaixo"}) {
		t.Fatalf("ordem = %v; quer de cima para baixo (topo maior primeiro)", got)
	}
}

// Empate de topo: o x esquerdo (min(X0,X1)) menor vem primeiro.
func TestSortPanelXEsquerdoAsc(t *testing.T) {
	rows := []PanelRow{
		linha(1, Rect{X0: 300, X1: 340, Y0: 100, Y1: 110}, "direita", 0),
		linha(1, Rect{X0: 340, X1: 80, Y0: 100, Y1: 110}, "esquerda-invertida", 1), // left = 80
	}
	SortPanel(rows)
	if got := ordem(rows); !igualOrdem(got, []string{"esquerda-invertida", "direita"}) {
		t.Fatalf("ordem = %v; quer x esquerdo menor primeiro", got)
	}
}

// Empate de página, topo e x: a Key asc decide.
func TestSortPanelKeyAsc(t *testing.T) {
	r := Rect{X0: 10, X1: 20, Y0: 100, Y1: 110}
	rows := []PanelRow{
		linha(1, r, "zeta", 0),
		linha(1, r, "alfa", 1),
	}
	SortPanel(rows)
	if got := ordem(rows); !igualOrdem(got, []string{"alfa", "zeta"}) {
		t.Fatalf("ordem = %v; quer chave asc", got)
	}
}

// Último desempate: o índice em /Annots. Mesma página, mesmo Rect, mesma Key.
func TestSortPanelAnnotsIndexAsc(t *testing.T) {
	r := Rect{X0: 10, X1: 20, Y0: 100, Y1: 110}
	rows := []PanelRow{
		linha(1, r, "mesma", 7),
		linha(1, r, "mesma", 2),
	}
	SortPanel(rows)
	if rows[0].AnnotsIndex != 2 || rows[1].AnnotsIndex != 7 {
		t.Fatalf("AnnotsIndex = %d,%d; quer 2,7", rows[0].AnnotsIndex, rows[1].AnnotsIndex)
	}
}

// Estabilidade: linhas iguais em tudo que a ordenação lê mantêm a ordem de entrada.
// Comment e Excerpt não entram na comparação, então as duas linhas empatam de verdade
// e só a ordem original separa as duas.
func TestSortPanelEstavel(t *testing.T) {
	r := Rect{X0: 10, X1: 20, Y0: 100, Y1: 110}
	rows := []PanelRow{
		{Page: 1, Rect: r, Key: "k", AnnotsIndex: 3, Comment: "primeiro"},
		{Page: 1, Rect: r, Key: "k", AnnotsIndex: 3, Comment: "segundo"},
	}
	SortPanel(rows)
	if rows[0].Comment != "primeiro" || rows[1].Comment != "segundo" {
		t.Fatalf("sort não é estável: %q, %q", rows[0].Comment, rows[1].Comment)
	}
}

// Exatamente 80 runes não corta: o teto é inclusivo.
func TestPanelExcerptExatamente80NaoCorta(t *testing.T) {
	entrada := strings.Repeat("a", ExcerptMax)
	got := PanelExcerpt(entrada)
	if got != entrada {
		t.Fatalf("80 runes foi alterado: %q", got)
	}
}

// Texto acentuado: o corte conta runes, não bytes. Cada "á" tem 2 bytes em UTF-8; cortar
// por byte quebraria um caractere ao meio e produziria UTF-8 inválido.
func TestPanelExcerptCortaEmRunesComAcento(t *testing.T) {
	entrada := strings.Repeat("á", 100)
	got := PanelExcerpt(entrada)
	if n := utf8.RuneCountInString(got); n != ExcerptMax {
		t.Fatalf("runes = %d; quer %d (reticência incluída no total)", n, ExcerptMax)
	}
	if !utf8.ValidString(got) {
		t.Fatalf("corte deixou UTF-8 inválido: %q", got)
	}
	// 79 letras mais a reticência: o total fica em 80, e a reticência marca o corte.
	quer := strings.Repeat("á", ExcerptMax-1) + "…"
	if got != quer {
		t.Fatalf("got %q; quer 79 á + reticência", got)
	}
}

// Um caractere a mais que o teto já corta, e o total continua ≤ 80 com a reticência.
func TestPanelExcerptUmAMaisCorta(t *testing.T) {
	got := PanelExcerpt(strings.Repeat("b", ExcerptMax+1))
	if n := utf8.RuneCountInString(got); n > ExcerptMax {
		t.Fatalf("runes = %d; quer no máximo %d", n, ExcerptMax)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("corte sem reticência: %q", got)
	}
}

// Trecho só com controle vira "Trecho indisponível": depois de sanitizar não sobra nada.
func TestPanelExcerptSoControles(t *testing.T) {
	got := PanelExcerpt("\x00\x01\x02\x7f" + string(rune(0x85)))
	if got != ExcerptUnavailable {
		t.Fatalf("got %q; quer %q", got, ExcerptUnavailable)
	}
}

// Só espaços e quebras também contam como vazio: a sanitização tira o espaço da ponta.
func TestPanelExcerptSoEspacos(t *testing.T) {
	if got := PanelExcerpt("   \n\t "); got != ExcerptUnavailable {
		t.Fatalf("got %q; quer %q", got, ExcerptUnavailable)
	}
}

// Controle bidi (U+202E) é removido pelo Sanitize. Construído com string(rune(...)),
// não com escape \u no parâmetro, porque o escape viraria a rune crua no arquivo.
func TestPanelExcerptRemoveBidi(t *testing.T) {
	entrada := "abc" + string(rune(0x202E)) + "txt"
	if got := PanelExcerpt(entrada); got != "abctxt" {
		t.Fatalf("got %q; quer %q (sem o controle bidi)", got, "abctxt")
	}
}

// Quebra de linha vira espaço no trecho: o painel é uma linha só.
func TestPanelExcerptQuebraViraEspaco(t *testing.T) {
	if got := PanelExcerpt("linha1\nlinha2"); got != "linha1 linha2" {
		t.Fatalf("got %q; quer %q", got, "linha1 linha2")
	}
}

// AC9.4: comentário nunca substitui o trecho. A linha tem Comment e Excerpt vazio, e o
// que a UI mostra vem de PanelExcerpt(row.Excerpt), que não recebe o comentário.
func TestPanelLinhaComComentarioSemTrechoNaoUsaComentario(t *testing.T) {
	row := PanelRow{Page: 1, Subtype: "Highlight", Excerpt: "", Comment: "minha nota pessoal"}
	if got := PanelExcerpt(row.Excerpt); got != ExcerptUnavailable {
		t.Fatalf("got %q; quer %q: o comentário não pode aparecer no lugar do trecho", got, ExcerptUnavailable)
	}
}

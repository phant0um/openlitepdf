package edicao

import (
	"math"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// quadBase é um retângulo de 50 × 10 pt no PDF: x de 50 a 100, y de 200 a 210, numa página 200 × 300.
var quadBase = domain.Quad{50, 200, 100, 200, 50, 210, 100, 210}

// cercaIgual compara caixas com folga de ponto flutuante. WHY folga: a conta passa por multiplicação
// de zoom e subtração de altura, e um == exato reprovaria por 1e-15 sem erro de verdade.
func cercaIgual(a, b Retangulo) bool {
	const e = 1e-9
	return math.Abs(a.X0-b.X0) < e && math.Abs(a.Y0-b.Y0) < e && math.Abs(a.X1-b.X1) < e && math.Abs(a.Y1-b.Y1) < e
}

// TestRetanguloTelaFixoPorAngulo fixa a caixa de quadBase nos quatro ângulos. Sem rotação, o
// retângulo sai em (50, 90)–(100, 100), porque o topo da tela é o y 300 do PDF. Com 90°, o eixo
// que era x vira y, e a caixa muda de lugar: é o caso que um sinal trocado não bateria.
func TestRetanguloTelaFixoPorAngulo(t *testing.T) {
	casos := []struct {
		rot  int
		want Retangulo
	}{
		{0, Retangulo{X0: 50, Y0: 90, X1: 100, Y1: 100}},
		{90, Retangulo{X0: 200, Y0: 50, X1: 210, Y1: 100}},
		{180, Retangulo{X0: 100, Y0: 200, X1: 150, Y1: 210}},
		{270, Retangulo{X0: 90, Y0: 100, X1: 100, Y1: 150}},
	}
	for _, c := range casos {
		got := RetanguloTela(paginaCarta(c.rot), quadBase, 1)
		if !cercaIgual(got, c.want) {
			t.Errorf("rot %d: RetanguloTela = %v, quer %v", c.rot, got, c.want)
		}
	}
}

// TestRetanguloTelaComZoom prova que a caixa escala pelo zoom: a conta de dp é pt × zoom.
func TestRetanguloTelaComZoom(t *testing.T) {
	got := RetanguloTela(paginaCarta(0), quadBase, 2)
	want := Retangulo{X0: 100, Y0: 180, X1: 200, Y1: 200}
	if !cercaIgual(got, want) {
		t.Errorf("zoom 2: RetanguloTela = %v, quer %v", got, want)
	}
}

// TestLinhaBaseFicaNaBorda prova que o sublinhado é uma faixa fina encostada no fundo da caixa.
// Se a linha ficasse no topo, o underline cobriria a letra em vez de ficar embaixo dela.
func TestLinhaBaseFicaNaBorda(t *testing.T) {
	r := Retangulo{X0: 50, Y0: 90, X1: 100, Y1: 100}
	got := LinhaBase(r)
	want := Retangulo{X0: 50, Y0: 98.5, X1: 100, Y1: 100}
	if !cercaIgual(got, want) {
		t.Errorf("LinhaBase = %v, quer %v", got, want)
	}
}

// TestFormasDaPaginaSeparaPaginaEEstilo cobre o que a janela vai desenhar: highlight vira realce,
// underline vira linha na base, nota fica de fora, e nada de outra página aparece.
func TestFormasDaPaginaSeparaPaginaEEstilo(t *testing.T) {
	infos := []engine.PageInfo{paginaCarta(0), paginaCarta(0)}
	pendentes := []domain.Annotation{
		{Page: 1, Type: domain.Highlight, Quads: []domain.Quad{quadBase}},
		{Page: 1, Type: domain.Underline, Quads: []domain.Quad{quadBase}},
		{Page: 1, Type: domain.Note, Quads: []domain.Quad{quadBase}},
		{Page: 2, Type: domain.Highlight, Quads: []domain.Quad{quadBase}},
	}
	formas := FormasDaPagina(infos, 1, pendentes, 0, nil, 1)
	if len(formas) != 2 {
		t.Fatalf("formas %d, quer 2 (realce e sublinhado da página 1)", len(formas))
	}
	if formas[0].Estilo != EstiloRealce || !cercaIgual(formas[0].R, Retangulo{X0: 50, Y0: 90, X1: 100, Y1: 100}) {
		t.Errorf("realce = %+v", formas[0])
	}
	if formas[1].Estilo != EstiloSublinhado || !cercaIgual(formas[1].R, Retangulo{X0: 50, Y0: 98.5, X1: 100, Y1: 100}) {
		t.Errorf("sublinhado = %+v", formas[1])
	}
}

// TestFormasDaPaginaSelecao prova que a seleção só aparece na página onde o arrasto começou.
// Sem essa regra, um quad de outra página desenharia sobre a página errada.
func TestFormasDaPaginaSelecao(t *testing.T) {
	infos := []engine.PageInfo{paginaCarta(0), paginaCarta(0)}
	sel := []domain.Quad{quadBase}
	if n := len(FormasDaPagina(infos, 1, nil, 2, sel, 1)); n != 0 {
		t.Errorf("seleção da página 2 apareceu na página 1: %d formas", n)
	}
	formas := FormasDaPagina(infos, 2, nil, 2, sel, 1)
	if len(formas) != 1 || formas[0].Estilo != EstiloSelecao {
		t.Errorf("seleção na página 2 = %+v, quer uma forma de seleção", formas)
	}
}

// TestFormasDaPaginaForaDaLista prova que uma página que não existe devolve nada e não derruba a
// janela com índice fora do slice.
func TestFormasDaPaginaForaDaLista(t *testing.T) {
	infos := []engine.PageInfo{paginaCarta(0)}
	if f := FormasDaPagina(infos, 5, nil, 0, nil, 1); f != nil {
		t.Errorf("página 5 de 1: %v, quer nil", f)
	}
}

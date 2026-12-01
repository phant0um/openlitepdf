package edicao

import (
	"errors"
	"math"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/ui/viewer"
)

// paginaCarta é uma página de 200 × 300 pt sem rotação. Cada teste de rotação monta a mesma caixa
// com outro /Rotate, para o único fator mudar entre um caso e outro.
func paginaCarta(rot int) engine.PageInfo {
	return engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 200, Y1: 300}, Rotation: rot}
}

// modeloCom monta o modelo com as páginas dadas, com a área de leitura alta o bastante para tudo
// ficar visível. Zoom 1 pt = 1 dp.
func modeloCom(t *testing.T, infos ...engine.PageInfo) *viewer.Modelo {
	t.Helper()
	m := viewer.Novo(infos)
	m.DefineViewport(10000)
	return m
}

// Sem rotação e zoom 1, o clique em (10, 20) dp cai em (10, 280) pt: a origem do PDF é embaixo, e
// o clique é medido de cima. Um erro de sinal no Y mostra um ponto espelhado e este teste reprova.
func TestLocalizaSemRotacao(t *testing.T) {
	infos := []engine.PageInfo{paginaCarta(0)}
	m := modeloCom(t, infos...)
	n, p, ok := Localiza(m, infos, 10, 20, 0)
	if !ok || n != 1 {
		t.Fatalf("Localiza = pág %d, ok %v; quer pág 1, ok true", n, ok)
	}
	if p != (domain.Point{X: 10, Y: 280}) {
		t.Fatalf("ponto = %v; quer (10, 280)", p)
	}
}

// Com zoom 2, o mesmo ponto na tela (20, 40) dp vale (10, 280) pt: dividir pelo zoom é o que
// devolve o clique à escala da página.
func TestLocalizaComZoom(t *testing.T) {
	infos := []engine.PageInfo{paginaCarta(0)}
	m := modeloCom(t, infos...)
	m.DefineZoom(2)
	_, p, ok := Localiza(m, infos, 20, 40, 0)
	if !ok {
		t.Fatal("Localiza em zoom 2: ok = false")
	}
	if p != (domain.Point{X: 10, Y: 280}) {
		t.Fatalf("ponto em zoom 2 = %v; quer (10, 280)", p)
	}
}

// Rotação: para cada /Rotate, a inversa da rotação aplicada à mesma caixa. O clique (10, 20) dp
// na página exibida vale, no PDF: 90 → (20, 10); 180 → (190, 20); 270 → (180, 290). Cada valor
// foi conferido pela rotação direta (ver comentário de paraPt). Um caso fixa um ângulo.
func TestLocalizaRotacao(t *testing.T) {
	casos := []struct {
		rot  int
		want domain.Point
	}{
		{90, domain.Point{X: 20, Y: 10}},
		{180, domain.Point{X: 190, Y: 20}},
		{270, domain.Point{X: 180, Y: 290}},
	}
	for _, c := range casos {
		infos := []engine.PageInfo{paginaCarta(c.rot)}
		m := modeloCom(t, infos...)
		_, p, ok := Localiza(m, infos, 10, 20, 0)
		if !ok {
			t.Fatalf("rot %d: ok = false", c.rot)
		}
		if p != c.want {
			t.Errorf("rot %d: ponto = %v; quer %v", c.rot, p, c.want)
		}
	}
}

// Negativos de área: fora da página à direita, à esquerda da borda (com esquerda > 0) e na
// fresta entre duas páginas devolvem ok = false. Sem isso um clique no vazio viraria ponto de página.
func TestLocalizaForaDaPagina(t *testing.T) {
	infos := []engine.PageInfo{paginaCarta(0), paginaCarta(0)}
	m := modeloCom(t, infos...)
	casos := []struct {
		nome           string
		x, y, esquerda float64
	}{
		{"direita da página", 250, 20, 0},
		{"esquerda da borda", 40, 20, 50},
		{"fresta entre páginas", 10, 310, 0},
	}
	for _, c := range casos {
		if _, _, ok := Localiza(m, infos, c.x, c.y, c.esquerda); ok {
			t.Errorf("%s: ok = true; quer false", c.nome)
		}
	}
}

// Segunda página: a página 2 começa em 316 dp (300 de altura mais o espaço de 16). O clique em
// (10, 320) dp está 4 dp abaixo desse topo, então vale (10, 296) pt. A conta usa o topo da
// página 2; se usasse o da 1, o ponto sairia de outra página.
func TestLocalizaSegundaPagina(t *testing.T) {
	infos := []engine.PageInfo{paginaCarta(0), paginaCarta(0)}
	m := modeloCom(t, infos...)
	n, p, ok := Localiza(m, infos, 10, 320, 0)
	if !ok || n != 2 {
		t.Fatalf("Localiza = pág %d, ok %v; quer pág 2", n, ok)
	}
	if p != (domain.Point{X: 10, Y: 296}) {
		t.Fatalf("ponto na pág 2 = %v; quer (10, 296)", p)
	}
}

// ClampPonto prende o ponto dentro do MediaBox. Negativo: coordenada fora nos dois eixos volta para
// a borda, e o ponto dentro fica como está.
func TestClampPonto(t *testing.T) {
	info := paginaCarta(0)
	if got := ClampPonto(info, domain.Point{X: -5, Y: 400}); got != (domain.Point{X: 0, Y: 300}) {
		t.Errorf("fora nos dois eixos = %v; quer (0, 300)", got)
	}
	if got := ClampPonto(info, domain.Point{X: 50, Y: 60}); got != (domain.Point{X: 50, Y: 60}) {
		t.Errorf("dentro = %v; quer (50, 60)", got)
	}
}

// NovaNota empurra o quadrado para dentro quando o clique cai perto da borda direita e inferior.
// Clique em (195, 5) vira quadrado de 16 pt com x0 = 184 e y0 = 0. Sem o empurrão a validação do
// domínio recusaria o quad fora do MediaBox e a nota sumiria.
func TestNovaNotaDentroDaPagina(t *testing.T) {
	info := paginaCarta(0)
	a := NovaNota(1, info, domain.Point{X: 195, Y: 5}, "t")
	if a.Type != domain.Note || len(a.Quads) != 1 {
		t.Fatalf("nota = %+v", a)
	}
	want := domain.Quad{184, 0, 200, 0, 184, 16, 200, 16}
	if a.Quads[0] != want {
		t.Fatalf("quad = %v; quer %v", a.Quads[0], want)
	}
	if err := a.Validate(1, info.MediaBox); err != nil {
		t.Fatalf("nota recusada pelo domínio: %v", err)
	}
}

// gravaArrasto é o stub de Texto: guarda os pontos que recebeu e devolve um quad fixo.
type gravaArrasto struct {
	de, ate domain.Point
}

func (g *gravaArrasto) TextQuads(page int, de, ate domain.Point) ([]domain.Quad, error) {
	g.de, g.ate = de, ate
	return []domain.Quad{{1, 2, 3, 4, 5, 6, 7, 8}}, nil
}

// ArrastaTexto manda ao motor os pontos presos na página. Arrasto que sai pela esquerda e pela
// direita chega com x em 0 e em 200. Negativo: sem prender, o motor recebe x = -5 e x = 250.
func TestArrastaTextoPrendeNaPagina(t *testing.T) {
	g := &gravaArrasto{}
	_, err := ArrastaTexto(g, paginaCarta(0), 1, domain.Point{X: -5, Y: 100}, domain.Point{X: 250, Y: 100})
	if err != nil {
		t.Fatalf("ArrastaTexto: %v", err)
	}
	if g.de.X != 0 || g.ate.X != 200 {
		t.Fatalf("motor recebeu de=%v ate=%v; quer x 0 e 200", g.de, g.ate)
	}
}

// Erro do motor sobe com a página no contexto.
func TestArrastaTextoPropagaErro(t *testing.T) {
	bad := errTexto{}
	if _, err := ArrastaTexto(bad, paginaCarta(0), 3, domain.Point{}, domain.Point{}); err == nil {
		t.Fatal("erro do motor não subiu")
	}
}

type errTexto struct{}

func (errTexto) TextQuads(int, domain.Point, domain.Point) ([]domain.Quad, error) {
	return nil, errors.New("falha do motor")
}

// TestParaTelaIdaEVolta prova que paraTela é a inversa exata de paraPt para os quatro ângulos e
// dois zooms. WHY: se a ida e a volta não fecham, o desenho da seleção fica deslocado em relação
// ao clique que a criou, e nenhum teste de clique pegaria isso.
func TestParaTelaIdaEVolta(t *testing.T) {
	pontos := []domain.Point{{X: 10, Y: 20}, {X: 150, Y: 40}, {X: 199, Y: 299}, {X: 0, Y: 0}}
	for _, rot := range []int{0, 90, 180, 270} {
		for _, zoom := range []float64{1, 2} {
			info := paginaCarta(rot)
			for _, p := range pontos {
				u, v := paraTela(info, p, zoom)
				got := paraPt(info, u/zoom, v/zoom)
				if math.Abs(got.X-p.X) > 1e-9 || math.Abs(got.Y-p.Y) > 1e-9 {
					t.Errorf("rot %d zoom %v: paraPt(paraTela(%v)) = %v", rot, zoom, p, got)
				}
			}
		}
	}
}

// TestParaTelaCasoFixoPorAngulo fixa um ponto conhecido por ângulo, com zoom 1, numa página de
// 200 × 300. O ponto (50, 100) em pt do PDF cai em (50, 200) de dp no quadro sem rotação; as
// outras três linhas saem da tabela de paraPt, e são o número que um sinal trocado não bateria.
func TestParaTelaCasoFixoPorAngulo(t *testing.T) {
	casos := []struct {
		rot  int
		u, v float64
	}{
		{0, 50, 200},
		{90, 100, 50},
		{180, 150, 100},
		{270, 200, 150},
	}
	for _, c := range casos {
		u, v := paraTela(paginaCarta(c.rot), domain.Point{X: 50, Y: 100}, 1)
		if math.Abs(u-c.u) > 1e-9 || math.Abs(v-c.v) > 1e-9 {
			t.Errorf("rot %d: paraTela = (%v, %v), quer (%v, %v)", c.rot, u, v, c.u, c.v)
		}
	}
}

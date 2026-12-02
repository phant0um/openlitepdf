// Package edicao é a lógica de edição da tela sem Gio: converte clique em ponto de página, guarda
// as anotações pendentes e decide o que o Salvar e o Fechar fazem. Não importa Gio nem Objective-C,
// então roda em teste unitário com fake do motor e do gravador.
//
// WHY separado da janela: a conta de coordenadas com rotação e a regra de duplicata são onde um
// erro some sem ninguém ver. Fora da janela, cada caso vira um teste com número conhecido.
package edicao

import (
	"fmt"
	"math"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/ui/viewer"
)

// notaTamanho é o lado, em pt, do quadrado que a nota ocupa na página. WHY quadrado fixo: a nota
// do domínio usa um Rect derivado do quad (domain.NoteRect), então o tamanho é uma escolha de
// interface, não do PDF. 16 pt cabe num ícone de nota sem cobrir o texto ao lado.
const notaTamanho = 16.0

// Localiza diz em qual página visível está o ponto (x, y) da área de leitura, em dp, e devolve o
// ponto na página em pt, no espaço do PDF (origem embaixo à esquerda, como Rect e Quad).
// esquerda é a borda esquerda da página na área de leitura: a janela centraliza as páginas e o
// modelo não guarda esse deslocamento horizontal, então quem chama o informa.
// Ponto fora de qualquer página visível devolve ok = false.
func Localiza(m *viewer.Modelo, infos []engine.PageInfo, x, y, esquerda float64) (pagina int, p domain.Point, ok bool) {
	// WHY recusar NaN e Inf logo no início: x < esquerda e y > topo+altura são falsos para NaN, então
	// o teste de limites deixaria o clique passar com ok = true e um ponto NaN. Um clique não
	// finito não cai em página nenhuma.
	if !finitos(x, y, esquerda) {
		return 0, domain.Point{}, false
	}
	zoom := m.Zoom()
	for _, n := range m.Visiveis() {
		if n < 1 || n > len(infos) {
			continue
		}
		topo := m.Deslocamento(n)
		largura := m.Largura(n)
		altura := m.Altura(n)
		if x < esquerda || x > esquerda+largura || y < topo || y > topo+altura {
			continue
		}
		// WHY dividir pelo zoom: o modelo mede a página em dp = pt × zoom, então o inverso
		// leva o deslocamento de volta para pontos antes de virar coordenada do PDF.
		u := (x - esquerda) / zoom
		v := (y - topo) / zoom
		return n, paraPt(infos[n-1], u, v), true
	}
	return 0, domain.Point{}, false
}

// paraPt converte um ponto (u, v) do quadro já rotacionado da página, em pt com origem no canto
// superior esquerdo da exibição, para coordenada do PDF (origem embaixo à esquerda).
//
// O PDF gira a página no sentido horário pelo /Rotate. Para cada ângulo, a inversa da rotação
// direta (x, y) → (u, v), com x e y medidos a partir do canto superior esquerdo do MediaBox:
//   - 0:   u = x,      v = y       → x = u,      y = v
//   - 90:  u = h0 - y, v = x       → x = v,      y = h0 - u
//   - 180: u = w0 - x, v = h0 - y  → x = w0 - u, y = h0 - v
//   - 270: u = y,      v = w0 - x  → x = w0 - v, y = u
//
// WHY a tabela escrita: um erro de sinal troca cliques por um ponto espelhado, e o usuário só
// percebe ao anotar o texto errado. Os testes de rotação fixam um caso por ângulo.
func paraPt(info engine.PageInfo, u, v float64) domain.Point {
	box := info.MediaBox.Normalize()
	w0 := box.X1 - box.X0
	h0 := box.Y1 - box.Y0
	var x, y float64
	switch info.Rotation {
	case 90:
		x, y = v, h0-u
	case 180:
		x, y = w0-u, h0-v
	case 270:
		x, y = w0-v, u
	default:
		x, y = u, v
	}
	return domain.Point{X: box.X0 + x, Y: box.Y1 - y}
}

// paraTela é a inversa de paraPt: leva um ponto do PDF (origem embaixo à esquerda) para o quadro
// já rotacionado da exibição, em dp a partir do canto superior esquerdo da página. Quem desenha
// soma o deslocamento da página (esquerda, topo) a esse par.
//
// WHY a tabela de paraPt invertida e não outra conta: o desenho e o clique precisam concordar
// sobre o mesmo ponto. Se o desenho usasse uma fórmula e o clique outra, a seleção apareceria
// deslocada em relação ao que o usuário arrastou. O teste de ida e volta fixa essa concordância.
// WHY multiplicar pelo zoom no fim: Localiza divide por zoom para ir de dp a pt, então esta
// função faz o caminho inverso e devolve dp.
func paraTela(info engine.PageInfo, p domain.Point, zoom float64) (u, v float64) {
	box := info.MediaBox.Normalize()
	w0 := box.X1 - box.X0
	h0 := box.Y1 - box.Y0
	// x e y: o mesmo referencial de paraPt, medido a partir do canto superior esquerdo do MediaBox.
	x := p.X - box.X0
	y := box.Y1 - p.Y
	switch info.Rotation {
	case 90:
		u, v = h0-y, x
	case 180:
		u, v = w0-x, h0-y
	case 270:
		u, v = y, w0-x
	default:
		u, v = x, y
	}
	return u * zoom, v * zoom
}

// ClampPonto prende o ponto dentro do MediaBox. WHY: um arrasto que sai da página ainda gera um
// ponto (com coordenada negativa ou maior que a página). O motor não tem texto fora da página,
// e a anotação validada no domínio recusa quad fora do MediaBox; prender antes evita os dois.
func ClampPonto(info engine.PageInfo, p domain.Point) domain.Point {
	box := info.MediaBox.Normalize()
	return domain.Point{X: clamp(p.X, box.X0, box.X1), Y: clamp(p.Y, box.Y0, box.Y1)}
}

// clamp limita v ao intervalo [lo, hi].
//
// WHY NaN vai para lo: NaN não passa em nenhuma comparação (<, >), então sem este ramo o valor
// saía igual ao da entrada e o ponto ficava não finito. lo é a borda inferior da caixa: dá um
// ponto dentro da página, determinístico e sem depender da ordem das comparações.
func clamp(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// NovaNota monta a nota com um quadrado de notaTamanho pt a partir do ponto clicado. O quadrado é
// empurrado para dentro da página quando o clique cai perto da borda, porque a validação do
// domínio recusa quad fora do MediaBox e a nota não pode sumir por isso.
func NovaNota(page int, info engine.PageInfo, p domain.Point, texto string) domain.Annotation {
	box := info.MediaBox.Normalize()
	x0 := clamp(p.X, box.X0, box.X1-notaTamanho)
	y0 := clamp(p.Y-notaTamanho, box.Y0, box.Y1-notaTamanho)
	q := domain.Quad{x0, y0, x0 + notaTamanho, y0, x0, y0 + notaTamanho, x0 + notaTamanho, y0 + notaTamanho}
	return domain.Annotation{Page: page, Type: domain.Note, Quads: []domain.Quad{q}, Text: texto}
}

// Texto é a porta de geometria de texto. engine.Engine satisfaz; o teste usa um stub que grava
// os argumentos. WHY porta pequena e não o Engine inteiro: a lógica só precisa deste método.
type Texto interface {
	TextQuads(page int, de, ate domain.Point) ([]domain.Quad, error)
}

// ArrastaTexto pede ao motor os quads do arrasto de de até ate, depois de prender os dois pontos
// dentro da página (AC8.3). Um arrasto que sai da página termina na borda, e não erra.
func ArrastaTexto(t Texto, info engine.PageInfo, page int, de, ate domain.Point) ([]domain.Quad, error) {
	quads, err := t.TextQuads(page, ClampPonto(info, de), ClampPonto(info, ate))
	if err != nil {
		return nil, fmt.Errorf("seleção na página %d: %w", page, err)
	}
	return quads, nil
}

// finitos diz se todos os valores são números finitos. WHY um helper: a borda de clique precisa
// da mesma regra em mais de um ponto, e manter uma lista só evita duas definições divergirem.
func finitos(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

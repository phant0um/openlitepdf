// Package viewer é o modelo puro da tela de leitura: zoom, rolagem, páginas visíveis e o
// indicador n / total. Não importa Gio nem o motor de PDF; quem desenha é a janela.
//
// WHY separado da janela: a geometria (quais páginas cabem na tela, quanto se rola) é o
// ponto onde um erro de um pixel vira bug visível. Num modelo puro ela roda em teste
// unitário, sem abrir janela nem PDFium.
package viewer

import (
	"fmt"
	"math"
	"sort"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// Os limites vêm do domínio: a tela e a posição guardada precisam aceitar exatamente o mesmo
// intervalo, senão uma posição salva com um zoom que a tela não alcança volta diferente.
const (
	MinZoom  = domain.MinZoom
	MaxZoom  = domain.MaxZoom
	stepZoom = 1.25 // fator de cada Cmd+= e Cmd+-: passo geométrico, igual nos dois sentidos
)

// Espaçamento e passo de rolagem em dp. WHY dp e não pixel: o Gio converte dp em pixel
// pelo fator da tela, e o modelo tem de funcionar igual num Retina e num monitor comum.
const (
	pageGap    = 16.0 // espaço entre páginas, igual ao spike
	scrollStep = 48.0 // uma tecla de seta rola 48 dp
)

// Modelo guarda o estado da tela. Zero value não tem documento: total é zero e nada é visível.
type Modelo struct {
	paginas   []dimensao // largura e altura já com rotação aplicada, em pontos
	zoom      float64
	rolagem   float64 // deslocamento do topo do documento, em dp
	viewport  float64 // altura da área visível, em dp
	topos     []float64
	documento float64 // altura total do documento em dp, com os espaços entre páginas
}

type dimensao struct{ w, h float64 }

// Novo cria o modelo com o documento já lido. Recebe PageInfo e não o motor: o modelo não
// chama o motor, só recebe as dimensões, o que mantém o pacote sem dependência de render.
func Novo(infos []engine.PageInfo) *Modelo {
	m := &Modelo{zoom: 1.0}
	for _, pi := range infos {
		m.paginas = append(m.paginas, dimensaoRotacionada(pi))
	}
	m.recalcula()
	return m
}

// dimensaoRotacionada troca largura e altura quando a página está deitada (90 ou 270).
// WHY aqui: sem a troca a página apareceria com a proporção errada e o render sairia cortado.
func dimensaoRotacionada(pi engine.PageInfo) dimensao {
	w := pi.MediaBox.Normalize().X1 - pi.MediaBox.Normalize().X0
	h := pi.MediaBox.Normalize().Y1 - pi.MediaBox.Normalize().Y0
	if pi.Rotation == 90 || pi.Rotation == 270 {
		return dimensao{w: h, h: w}
	}
	return dimensao{w: w, h: h}
}

// Total é o número de páginas do documento aberto.
func (m *Modelo) Total() int { return len(m.paginas) }

// Zoom devolve o fator atual, sempre dentro de [MinZoom, MaxZoom].
func (m *Modelo) Zoom() float64 { return m.zoom }

// DefineViewport informa a altura visível em dp e prende a rolagem ao novo limite.
// WHY prender aqui: uma janela menor que antes deixaria a rolagem além do fim do documento.
func (m *Modelo) DefineViewport(altura float64) {
	m.viewport = altura
	m.rolagem = m.limitaRolagem(m.rolagem)
}

// DefineZoom aplica um fator já limitado. Mantém a página atual no topo da tela
// (ver Atual): trocar o zoom não pode jogar a leitura para outra parte do documento.
func (m *Modelo) DefineZoom(z float64) {
	// WHY guardar a página antes: depois de recalcula os topos já estão no zoom novo, então
	// o topo dessa página é lido de novo e a leitura continua na mesma página.
	atual := m.Atual()
	m.zoom = clampZoom(z)
	m.recalcula()
	if atual >= 1 {
		m.rolagem = m.limitaRolagem(m.topos[atual-1])
	}
}

// clampZoom limita o fator aos extremos. NaN cai no mínimo: sem esse caso, uma conta que
// gere NaN passaria por todas as comparações e viraria zoom inválido.
func clampZoom(z float64) float64 {
	if math.IsNaN(z) || z < MinZoom {
		return MinZoom
	}
	if z > MaxZoom {
		return MaxZoom
	}
	return z
}

// ZoomMais aumenta o zoom por um passo geométrico.
func (m *Modelo) ZoomMais() { m.DefineZoom(m.zoom * stepZoom) }

// ZoomMenos diminui o zoom pelo mesmo passo.
func (m *Modelo) ZoomMenos() { m.DefineZoom(m.zoom / stepZoom) }

// ZoomReal volta para 100%, que é 1 pt de página = 1 dp de tela.
func (m *Modelo) ZoomReal() { m.DefineZoom(1.0) }

// recalcula monta os topos de cada página em dp no zoom atual. Guardar os topos evita
// somar a altura de todas as páginas anteriores a cada frame, o que com 300 páginas
// custaria 300 somas por quadro.
func (m *Modelo) recalcula() {
	m.topos = make([]float64, len(m.paginas))
	y := 0.0
	for i, d := range m.paginas {
		m.topos[i] = y
		y += d.h*m.zoom + pageGap
	}
	m.documento = y
	if len(m.paginas) > 0 {
		m.documento -= pageGap // o último espaço não separa página de nada
	}
}

// limitaRolagem prende o deslocamento entre o topo e o fim do documento. Documento menor
// que a janela tem fim igual a zero: não há o que rolar.
func (m *Modelo) limitaRolagem(y float64) float64 {
	maximo := m.documento - m.viewport
	if maximo < 0 {
		maximo = 0
	}
	if y > maximo {
		return maximo
	}
	if y < 0 {
		return 0
	}
	return y
}

// Rola soma dy em dp (positivo desce). O resultado é sempre limitado ao documento.
func (m *Modelo) Rola(dy float64) { m.rolagem = m.limitaRolagem(m.rolagem + dy) }

// Rolagem devolve o deslocamento atual em dp.
func (m *Modelo) Rolagem() float64 { return m.rolagem }

// Atual é a página que ocupa o topo da tela, 1-based. Zero quando não há documento.
// WHY topo e não centro: é o ponto de referência de Página seguinte e do indicador; quem
// rola deve ver o número mudar quando a página nova chega ao topo.
func (m *Modelo) Atual() int {
	if len(m.topos) == 0 {
		return 0
	}
	// Busca binária no vetor de topos: o maior índice com topo <= rolagem.
	i := sort.Search(len(m.topos), func(i int) bool { return m.topos[i] > m.rolagem }) - 1
	if i < 0 {
		i = 0
	}
	return i + 1
}

// Visiveis devolve as páginas (1-based, em ordem) que cruzam a área visível. Usa busca
// binária nos dois extremos: em 300 páginas, varrer tudo a cada frame seria o custo inteiro.
func (m *Modelo) Visiveis() []int {
	if len(m.topos) == 0 || m.viewport <= 0 {
		return nil
	}
	fundo := m.rolagem + m.viewport
	ini := sort.Search(len(m.topos), func(i int) bool {
		return m.topos[i]+m.altura(i) > m.rolagem
	})
	var out []int
	for i := ini; i < len(m.topos) && m.topos[i] < fundo; i++ {
		out = append(out, i+1)
	}
	return out
}

// altura é a altura em dp da página i no zoom atual.
func (m *Modelo) altura(i int) float64 { return m.paginas[i].h * m.zoom }

// Largura devolve a largura da página n em dp no zoom atual. Zero para página fora do intervalo.
func (m *Modelo) Largura(n int) float64 {
	if n < 1 || n > len(m.paginas) {
		return 0
	}
	return m.paginas[n-1].w * m.zoom
}

// Altura devolve a altura da página n em dp no zoom atual. Zero para página fora do intervalo.
func (m *Modelo) Altura(n int) float64 {
	if n < 1 || n > len(m.paginas) {
		return 0
	}
	return m.altura(n - 1)
}

// Topo devolve o y da página n em dp, no sistema do documento (não da tela).
func (m *Modelo) Topo(n int) float64 {
	if n < 1 || n > len(m.topos) {
		return 0
	}
	return m.topos[n-1]
}

// Deslocamento devolve o y da página n dentro da tela, já com a rolagem aplicada. A janela
// usa isso para posicionar cada página.
func (m *Modelo) Deslocamento(n int) float64 { return m.Topo(n) - m.rolagem }

// PaginaSeguinte rola até o topo da próxima página. Na última, não faz nada.
func (m *Modelo) PaginaSeguinte() {
	a := m.Atual()
	if a == 0 || a >= m.Total() {
		return
	}
	m.rolagem = m.limitaRolagem(m.topos[a])
}

// PaginaAnterior rola até o topo da página anterior. Na primeira, não faz nada.
func (m *Modelo) PaginaAnterior() {
	a := m.Atual()
	if a <= 1 {
		return
	}
	m.rolagem = m.limitaRolagem(m.topos[a-2])
}

// Inicio rola para o começo do documento.
func (m *Modelo) Inicio() { m.rolagem = 0 }

// Fim rola para o fim do documento.
func (m *Modelo) Fim() { m.rolagem = m.limitaRolagem(m.documento) }

// Indicador monta o texto "n / total" da barra. Sem documento devolve vazio, para a janela
// não mostrar "0 / 0" numa tela que nem tem página.
func (m *Modelo) Indicador() string {
	if m.Total() == 0 {
		return ""
	}
	return fmt.Sprintf("%d / %d", m.Atual(), m.Total())
}

// Aplica executa uma ação do keymap que a tela trata. Devolve false para ação que não é
// da tela (salvar, buscar, anotar...): quem chama decide o que fazer com ela.
func (m *Modelo) Aplica(a domain.Action) bool {
	switch a {
	case domain.ActZoomIn:
		m.ZoomMais()
	case domain.ActZoomOut:
		m.ZoomMenos()
	case domain.ActZoomActual:
		m.ZoomReal()
	case domain.ActNextPage:
		m.PaginaSeguinte()
	case domain.ActPrevPage:
		m.PaginaAnterior()
	case domain.ActHome:
		m.Inicio()
	case domain.ActEnd:
		m.Fim()
	case domain.ActScrollUp:
		m.Rola(-scrollStep)
	case domain.ActScrollDown:
		m.Rola(scrollStep)
	default:
		return false
	}
	return true
}

// EscalaRender devolve o fator de render para a página atual. ppd é quantos pixels cabem
// num dp (2 em Retina). A conta limita o resultado pelo teto de pixels do domínio, porque
// um MediaBox enorme com zoom alto estouraria 64 MP e o motor recusaria o render.
// WHY reduzir a escala e não pular a página: a página ainda aparece, só com menos resolução.
func (m *Modelo) EscalaRender(n int, ppd float64) float64 {
	s := m.zoom * ppd
	if n < 1 || n > len(m.paginas) {
		return s
	}
	// WHY a conta em pontos: a escala do motor é sobre o MediaBox em pt (1.0 = 72 dpi), então
	// a área em pixels é largura_pt * s vezes altura_pt * s.
	d := m.paginas[n-1]
	area := d.w * d.h * s * s
	if limite := float64(domain.MaxRenderPixels); area > limite {
		s *= math.Sqrt(limite / area)
	}
	return s
}

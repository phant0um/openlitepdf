package ui

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/ui/viewer"
)

// espacoGrupoDp separa dois grupos da barra (AC13.1). WHY recuo no primeiro botão de cada grupo e
// não um espaçador à parte: um espaçador solto no fim da lista ficaria visível sem botão depois dele
// quando a janela estreita e os itens somem do fim.
const espacoGrupoDp = 12

// espacoIndicadorDp é a folga dos indicadores P / N e Z% em relação aos botões vizinhos.
const espacoIndicadorDp = 8

// barraEstado guarda o que a barra precisa entre quadros: um Clickable e uma dica por item, na ordem
// de domain.ToolbarItems. WHY criado uma vez e não a cada quadro: o Clickable guarda o clique até o
// quadro que o lê; recriá-lo no meio perderia clique rápido. Só o laço de quadros toca este estado.
type barraEstado struct {
	itens  []domain.ToolbarItem
	keymap []domain.Binding
	botoes []widget.Clickable
	// tags são as tags de passagem do ponteiro, uma por botão. WHY não o próprio Clickable: o Clickable
	// já usa o endereço dele como tag de clique, e a dica precisa de Enter e Leave sem misturar os eventos.
	tags []int
	// sobre é o índice do botão sob o ponteiro, ou -1. Sob o quadro, só o laço de quadros o toca.
	sobre int
}

// novaBarra monta o estado da barra. WHY o keymap entra aqui: a dica (AC13.4) lê o atalho dele, e
// buscá-lo a cada quadro seria trabalho à toa.
func novaBarra() barraEstado {
	itens := domain.ToolbarItems()
	return barraEstado{
		itens:  itens,
		keymap: domain.DefaultKeymap(),
		botoes: make([]widget.Clickable, len(itens)),
		tags:   make([]int, len(itens)),
		sobre:  -1,
	}
}

// elementoBarra é uma peça da faixa desenhada em ordem. item é o índice do botão em itens, ou -1 para
// um indicador (P / N ou Z%), que não tem Clickable. WHY o índice: o clique precisa saber de qual
// Clickable veio, e o indicador não tem um.
type elementoBarra struct {
	item    int
	desenha layout.Widget
}

// barraLayout desenha a faixa do topo e devolve o tamanho dela. A faixa é gravada numa macro e só
// depois medida, porque o desconto de altura (viewport e ponteiro) sai daqui e precisa existir antes
// de a Página ser desenhada. WHY os elementos também são gravados: o tamanho de cada um decide quantos
// cabem (itensQueCabem), e só então entram no Flex. Elemento que não cabe nem chega ao quadro.
func (e *estado) barraLayout(gtx layout.Context, m *viewer.Modelo) layout.Dimensions {
	// WHY zerar o mínimo: o quadro do Gio chega com Min igual a Max (a janela inteira). Repassado aos
	// botões, o primeiro deles esticava até o tamanho da janela, a faixa ficava com a altura da janela
	// e não sobrava área para a Página (tela escura com "Abrir" no meio). HOW: cada botão mede o
	// próprio tamanho a partir de zero; o Max continua limitando a largura.
	gtx.Constraints.Min = image.Point{}
	// WHY lido uma vez por quadro: a regra de habilitação dos botões e a dos cliques têm de ver o mesmo estado.
	sa := e.estadoAcoesAtomico()
	// WHY o clique é lido ANTES do desenho: no Gio 0.10, Clickable.Layout consome os eventos pendentes
	// e descarta os cliques que ninguém leu. Lido depois, o clique já tinha sumido e o botão parecia
	// morto (bug do teste manual da T203). Fora de e.mu: aplicaAcao pega a trava por conta própria.
	// Se o botão estiver desabilitado, o clique é lido e descartado: quem decide é deveDisparar.
	for i, it := range e.barra.itens {
		clicou := e.barra.botoes[i].Clicked(gtx)
		if deveDisparar(acaoHabilitadaEm(it.Action, sa), clicou) {
			e.dispara(it.Action)
		}
	}
	elems := e.elementosBarra(m, sa)
	chamadas := make([]op.CallOp, len(elems))
	dims := make([]layout.Dimensions, len(elems))
	larguras := make([]int, len(elems))
	for k, el := range elems {
		rec := op.Record(gtx.Ops)
		dims[k] = el.desenha(gtx)
		chamadas[k] = rec.Stop()
		larguras[k] = dims[k].Size.X
	}
	// WHY os eventos de passagem são lidos antes do desenho: o quadro atual já usa o botão sob o
	// ponteiro, e o Enter/Leave deste quadro entra no próximo.
	for i := range e.barra.itens {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &e.barra.tags[i], Kinds: pointer.Enter | pointer.Leave})
			if !ok {
				break
			}
			if pe, ok := ev.(pointer.Event); ok {
				nova := proximoHover(e.barra.sobre, i, pe.Kind)
				if nova != e.barra.sobre {
					e.barra.sobre = nova
					// WHY InvalidateCmd e não e.w.Invalidate: dentro do quadro, o pedido de novo quadro vai pelo
					// próprio contexto, sem tocar a janela.
					gtx.Execute(op.InvalidateCmd{})
				}
			}
		}
	}

	n := itensQueCabem(larguras, gtx.Constraints.Max.X)
	filhos := make([]layout.FlexChild, n)
	for k := range n {
		filhos[k] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			chamadas[k].Add(gtx.Ops)
			return dims[k]
		})
	}
	dimsFaixa := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, filhos...)

	// WHY a dica sai depois da Flex e por Defer: ela cai sob a faixa, por cima da Página. Desenhada
	// no meio do quadro, a Página pintada depois a cobriria. Só o botão que está desenhado ganha dica.
	if k := posicaoDoElemento(elems, e.barra.sobre); k >= 0 && k < n {
		x := 0
		for _, l := range larguras[:k] {
			x += l
		}
		e.desenhaDica(gtx, x, dimsFaixa.Size.Y, e.barra.itens[e.barra.sobre])
	}

	return dimsFaixa
}

// elementosBarra monta a lista da faixa na ordem do AC13.1. Os indicadores entram depois do primeiro
// item de Navegação e de Zoom (ver domain.ToolbarItems). Cada botão desenha o próprio recuo de grupo,
// para que o recuo some junto com o botão quando ele não cabe.
func (e *estado) elementosBarra(m *viewer.Modelo, sa estadoAcoes) []elementoBarra {
	var out []elementoBarra
	for i, it := range e.barra.itens {
		// WHY o indicador vem antes do segundo item do grupo: Navegação e Zoom ficam com o número entre
		// o primeiro botão e o segundo; o domínio documenta essa posição.
		if i > 0 && e.barra.itens[i-1].Group == it.Group && (it.Group == domain.GrupoNavegacao || it.Group == domain.GrupoZoom) {
			out = append(out, elementoBarra{item: -1, desenha: e.indicador(textoIndicador(m, it.Group))})
		}
		recuo := 0
		if i > 0 && e.barra.itens[i-1].Group != it.Group {
			recuo = espacoGrupoDp
		}
		out = append(out, elementoBarra{item: i, desenha: e.botao(i, it, acaoHabilitadaEm(it.Action, sa), recuo)})
	}
	return out
}

// botao desenha um botão com o rótulo do catálogo (AC13.4). Desabilitado, o gtx vira Disabled e o botão
// aparece cinza; o clique é barrado em barraLayout, não aqui. A tag de passagem cobre só a área do
// botão: a dica do botão vizinho não pode aparecer por ele estar encostado.
func (e *estado) botao(i int, it domain.ToolbarItem, habilitado bool, recuoDp int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if !habilitado {
			gtx = gtx.Disabled()
		}
		// WHY +2: com o fundo claro, botões encostados viram uma faixa só; 2 dp separam um do outro.
		return layout.Inset{Left: unit.Dp(recuoDp + 2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			dims := e.estiloBotao(material.Button(e.th, &e.barra.botoes[i], Texto(it.TextID))).Layout(gtx)
			// WHY PassOp: a área da dica fica por cima do botão. Sem PassOp ela tapa a área do Clickable
			// e o Gio entrega o clique só a ela, que só quer Enter e Leave: o botão não recebia clique.
			passa := pointer.PassOp{}.Push(gtx.Ops)
			area := clip.Rect(image.Rect(0, 0, dims.Size.X, dims.Size.Y)).Push(gtx.Ops)
			event.Op(gtx.Ops, &e.barra.tags[i])
			area.Pop()
			passa.Pop()
			return dims
		})
	}
}

// desenhaDica escreve o texto de dica (rótulo mais atalho) logo abaixo da faixa, na posição x do
// botão. WHY op.Defer: a dica tem de ficar por cima da Página, que é desenhada depois da faixa; um
// desenho comum seria pintado antes e sumiria atrás dela.
func (e *estado) desenhaDica(gtx layout.Context, x, y int, it domain.ToolbarItem) {
	rec := op.Record(gtx.Ops)
	off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	layout.UniformInset(unit.Dp(4)).Layout(gtx, material.Label(e.th, unit.Sp(12), domain.DicaToolbar(it, e.barra.keymap)).Layout)
	off.Pop()
	op.Defer(gtx.Ops, rec.Stop())
}

// posicaoDoElemento acha o elemento que desenha o botão de índice item; -1 se não há ou se sobre é -1.
func posicaoDoElemento(elems []elementoBarra, item int) int {
	if item < 0 {
		return -1
	}
	for k, el := range elems {
		if el.item == item {
			return k
		}
	}
	return -1
}

// proximoHover diz qual botão fica sob o ponteiro depois de um evento de passagem. Entrar no botão
// idx o põe em destaque; sair só apaga quando o botão que se sai é o que estava sob o ponteiro. WHY
// pura: a dica depende só desta transição, e o teste a prova sem janela.
func proximoHover(atual, idx int, kind pointer.Kind) int {
	switch kind {
	case pointer.Enter:
		return idx
	case pointer.Leave:
		if atual == idx {
			return -1
		}
	}
	return atual
}

// indicador desenha o rótulo P / N ou Z%. É o único indicador de Página da tela: o canto inferior
// direito foi removido quando a faixa ganhou o P / N (AC13.5). Só lê o modelo; clicar nele não faz nada na v0.3.
func (e *estado) indicador(texto string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(espacoIndicadorDp), Right: unit.Dp(espacoIndicadorDp)}.Layout(gtx,
			material.Label(e.th, unit.Sp(13), texto).Layout)
	}
}

// textoIndicador escolhe o texto do indicador do grupo. Sem Documento o texto é vazio: um "0 / 0"
// na barra sugeriria uma Página que não existe.
func textoIndicador(m *viewer.Modelo, g domain.ToolbarGroup) string {
	if m == nil {
		return ""
	}
	if g == domain.GrupoZoom {
		return domain.FormataZoom(m.Zoom())
	}
	return domain.FormataIndicadorPagina(m.Atual(), m.Total())
}

// itensQueCabem diz quantos elementos da faixa cabem em max, contando da esquerda. WHY prefixo e não
// seleção qualquer: os que não cabem somem do fim (suposição 4 da spec), e um botão do meio sumindo
// deixaria o grupo com um buraco e a ordem do AC13.1 quebrada.
func itensQueCabem(larguras []int, max int) int {
	soma := 0
	for i, l := range larguras {
		soma += l
		if soma > max {
			return i
		}
	}
	return len(larguras)
}

// deveDisparar é a porta do clique (AC13.3 e AC13.8): só dispara se o botão está habilitado e foi
// clicado. WHY uma função: o teste prova a regra sem janela, e o mutante "dispara sempre" reprova.
func deveDisparar(habilitado, clicou bool) bool {
	return habilitado && clicou
}

// pontoNaPagina converte um ponto da janela no ponto da área da Página. A tag dos ponteiros da Página
// é registrada com clip abaixo da faixa, e o Gio entrega a posição na coordenada da janela; por isso
// o desconto da altura da faixa acontece aqui, uma vez. WHY não usar o desconto do Gio: a tag fica na
// raiz (sem transformação), e descontar lá deixaria a conta escondida no desenho, onde o teste não alcança.
func pontoNaPagina(p f32.Point, alturaBarra float32) f32.Point {
	return f32.Pt(p.X, p.Y-alturaBarra)
}

// estiloBotao deixa o botão da barra discreto: fundo quase da cor da janela, texto na cor do tema,
// fonte e recuo menores que o padrão do Material. WHY: o botão padrão é escuro e alto, feito para
// uma ação principal; numa barra com 16 botões ele pesa mais que a Página. HOW o fundo sai da mistura
// do fundo com o texto (8%), então acompanha o modo claro e o escuro sem cor fixa.
func (e *estado) estiloBotao(b material.ButtonStyle) material.ButtonStyle {
	b.Background = misturaCor(e.th.Bg, e.th.Fg, 0.08)
	b.Color = e.th.Fg
	b.TextSize = unit.Sp(13)
	b.CornerRadius = unit.Dp(4)
	b.Inset = layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4), Left: unit.Dp(8), Right: unit.Dp(8)}
	return b
}

// misturaCor devolve a cor entre a e b, com t de 0 (só a) a 1 (só b), canal a canal.
func misturaCor(a, b color.NRGBA, t float32) color.NRGBA {
	m := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return color.NRGBA{R: m(a.R, b.R), G: m(a.G, b.G), B: m(a.B, b.B), A: m(a.A, b.A)}
}

package ui

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/ui/edicao"
	"openlitepdf/internal/ui/viewer"
)

// espacoGrupoDp separa dois grupos da barra (AC13.1). WHY recuo no primeiro botão de cada grupo e
// não um espaçador à parte: um espaçador solto no fim da lista ficaria visível sem botão depois dele
// quando a janela estreita e os itens somem do fim.
const espacoGrupoDp = 12

// espacoIndicadorDp é a folga dos indicadores P / N e Z% em relação aos botões vizinhos.
const espacoIndicadorDp = 8

// tamanhoIconeDp é o lado do ícone dentro do botão (AC16.1). WHY 20 e não 24: o botão só tem ícone,
// então ele precisa caber numa linha de faixa baixa; 20 dp ainda lê bem e deixa mais botões na janela.
const tamanhoIconeDp = 20

// paddingBotaoDp é a folga entre o ícone e a borda do botão. Com 4 dp de cada lado o botão fica
// quadrado (28 dp), e o cálculo de largura da faixa (itensQueCabem) lê esse tamanho medido.
const paddingBotaoDp = 4

// raioBotaoDp são os cantos do botão, como no estilo discreto de estiloBotao. WHY desenho próprio e
// não material.IconButton: o IconButton do Gio arredonda o fundo até virar círculo (raio = metade do
// lado) e não deixa trocar o raio.
const raioBotaoDp = 4

// barraEstado guarda o que a barra precisa entre quadros: um Clickable, uma dica e um ícone por item, na
// ordem de domain.ToolbarItems. WHY criado uma vez e não a cada quadro: o Clickable guarda o clique até o
// quadro que o lê; recriá-lo no meio perderia clique rápido. Só o laço de quadros toca este estado.
type barraEstado struct {
	itens  []domain.ToolbarItem
	keymap []domain.Binding
	botoes []widget.Clickable
	// icones são os ícones já decodificados, um por item. WHY guardados aqui: decodificar IconVG é
	// trabalho a cada chamada; fazê-lo uma vez, na criação, deixa o quadro só desenhar.
	icones []*widget.Icon
	// tags são as tags de passagem do ponteiro, uma por botão. WHY não o próprio Clickable: o Clickable
	// já usa o endereço dele como tag de clique, e a dica precisa de Enter e Leave sem misturar os eventos.
	tags []int
	// sobre é o índice do botão sob o ponteiro, ou -1. Sob o quadro, só o laço de quadros o toca.
	// Os índices de amostra vêm depois dos botões: len(itens) + k (ver barra_amostras.go).
	sobre int
	// amostras são os Clickable das amostras de cor, na ordem de domain.CoresDestaque (AC17.2).
	amostras []widget.Clickable
	// amostraX é a posição x, em px da faixa, onde cada amostra foi desenhada no último quadro. Quem
	// precisa achar a amostra na tela (o teste de clique) lê daqui, em vez de repetir a conta da faixa.
	amostraX []int
}

// novaBarra monta o estado da barra. WHY o keymap entra aqui: a dica (AC13.4) lê o atalho dele, e
// buscá-lo a cada quadro seria trabalho à toa.
//
// WHY pânico se um ícone não decodifica: os bytes são dado constante do binário, então um erro aqui é
// bug de build, e não erro de execução que a pessoa possa corrigir. O teste TestTodoItemDaBarraTemIcone
// pega isso antes de o app ir para a mão de alguém.
func novaBarra() barraEstado {
	itens := domain.ToolbarItems()
	icones := make([]*widget.Icon, len(itens))
	for i, it := range itens {
		ic, err := widget.NewIcon(iconePorAcao[it.Action])
		if err != nil {
			panic(fmt.Sprintf("barra: ícone da ação %d não decodifica: %v", it.Action, err))
		}
		icones[i] = ic
	}
	return barraEstado{
		itens:    itens,
		keymap:   domain.DefaultKeymap(),
		botoes:   make([]widget.Clickable, len(itens)),
		icones:   icones,
		tags:     make([]int, len(itens)+len(domain.CoresDestaque)),
		sobre:    -1,
		amostras: make([]widget.Clickable, len(domain.CoresDestaque)),
		amostraX: make([]int, len(domain.CoresDestaque)),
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
	// WHY as amostras são lidas junto com os botões e antes do desenho, pela mesma razão: o Clickable só
	// entrega o clique a quem o lê antes do Layout. Clique numa amostra escolhe a cor e dispara Destacar.
	for k := range e.barra.amostras {
		if deveDisparar(acaoHabilitadaEm(domain.ActHighlight, sa), e.barra.amostras[k].Clicked(gtx)) {
			e.escolheCor(domain.CoresDestaque[k].Cor)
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
	// WHY todas as tags, botões e amostras: a dica das amostras usa o mesmo sobre dos botões.
	for i := range e.barra.tags {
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
	// WHY a posição sai da mesma soma que o Flex usa: a Flex encaixa os filhos em sequência, sem espaço
	// entre eles, então o x de cada elemento é a soma das larguras antes dele.
	pos := 0
	for k, el := range elems {
		if el.item >= len(e.barra.itens) {
			e.barra.amostraX[el.item-len(e.barra.itens)] = pos
		}
		pos += larguras[k]
	}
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
		e.desenhaDica(gtx, x, dimsFaixa.Size.Y, e.textoDica(e.barra.sobre))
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
		out = append(out, elementoBarra{item: i, desenha: e.botao(i, it, acaoHabilitadaEm(it.Action, sa), botaoAtivo(it.Action, sa.ferramenta), recuo)})
		// WHY as amostras entram logo depois de Destacar: a escolha de cor é do realce, e o olho acha as
		// cores ao lado do botão que as usa (AC17.2). Vêm na faixa, então itensQueCabem conta a largura delas.
		if it.Action == domain.ActHighlight {
			out = append(out, e.amostrasBarra(acaoHabilitadaEm(domain.ActHighlight, sa))...)
		}
	}
	return out
}

// botao desenha um botão com o ícone da ação (AC16.1). Desabilitado, o ícone fica esmaecido; o clique
// é barrado em barraLayout, não aqui. A tag de passagem cobre só a área do botão: a dica do botão
// vizinho não pode aparecer por ele estar encostado. O nome do rótulo do catálogo vira a descrição
// de acessibilidade, porque sem texto visível o leitor de tela não teria o que anunciar.
func (e *estado) botao(i int, it domain.ToolbarItem, habilitado, ativo bool, recuoDp int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		// WHY +2: com o fundo claro, botões encostados viram uma faixa só; 2 dp separam um do outro.
		return layout.Inset{Left: unit.Dp(recuoDp + 2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			dims := e.desenhaBotaoIcone(gtx, i, it, habilitado, ativo)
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

// desenhaBotaoIcone desenha o botão quadrado de um ícone: fundo discreto de cantos 4 dp e o ícone no
// centro. WHY o Clickable envolve o desenho: é ele que registra o clique e a área do botão; o fundo e
// o ícone são só pintura dentro dessa área.
// WHY alfa e não gtx.Disabled: o Disabled do Gio só troca o fundo dos widgets do material; este
// desenho é nosso, então o esmaecido é o alfa do ícone. Desabilitado, o clique continua sendo lido e
// descartado por deveDisparar, então o botão não dispara.
func (e *estado) desenhaBotaoIcone(gtx layout.Context, i int, it domain.ToolbarItem, habilitado, ativo bool) layout.Dimensions {
	lado := gtx.Dp(unit.Dp(tamanhoIconeDp + 2*paddingBotaoDp))
	tamanho := image.Pt(lado, lado)
	cor := e.th.Fg
	if !habilitado {
		cor.A /= 3
	}
	return e.barra.botoes[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		// WHY a descrição vem do catálogo de textos, a mesma fonte da dica: o botão anuncia o que a dica diz.
		semantic.Button.Add(gtx.Ops)
		semantic.DescriptionOp(Texto(it.TextID)).Add(gtx.Ops)
		// Fundo: o clip de cantos arredondados vale só para o preenchimento; depois do Pop o ícone entra
		// sem recorte.
		fundo := clip.UniformRRect(image.Rectangle{Max: tamanho}, gtx.Dp(unit.Dp(raioBotaoDp))).Push(gtx.Ops)
		paint.Fill(gtx.Ops, corFundoBotao(e.th.Bg, e.th.Fg, e.th.ContrastBg, ativo))
		fundo.Pop()
		// WHY o deslocamento de paddingBotaoDp: o ícone desenha no canto de origem; sem o deslocamento ele
		// ficaria colado no canto superior esquerdo, fora do centro do botão.
		pad := gtx.Dp(unit.Dp(paddingBotaoDp))
		off := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
		// WHY Exact: o Icon mede o lado pelo Min.X das restrições; Exact fixa esse lado sem depender do
		// tamanho da janela, que o quadro passa como Max.
		tam := gtx.Dp(unit.Dp(tamanhoIconeDp))
		gtx.Constraints = layout.Exact(image.Pt(tam, tam))
		e.barra.icones[i].Layout(gtx, cor)
		off.Pop()
		return layout.Dimensions{Size: tamanho}
	})
}

// desenhaDica escreve o texto de dica (rótulo mais atalho) logo abaixo da faixa, na posição x do
// botão. WHY op.Defer: a dica tem de ficar por cima da Página, que é desenhada depois da faixa; um
// desenho comum seria pintado antes e sumiria atrás dela.
func (e *estado) desenhaDica(gtx layout.Context, x, y int, texto string) {
	rec := op.Record(gtx.Ops)
	off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	layout.UniformInset(unit.Dp(4)).Layout(gtx, material.Label(e.th, unit.Sp(12), texto).Layout)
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

// estiloBotao deixa um botão de texto discreto: fundo quase da cor da janela, texto na cor do tema,
// fonte e recuo menores que o padrão do Material. WHY: o botão padrão é escuro e alto, feito para
// uma ação principal; o painel de anotações usa este estilo para ficar no mesmo tom da barra. A barra
// deixou de usá-lo ao virar ícones (desenhaBotaoIcone). HOW o fundo sai da mistura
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

// botaoAtivo diz se o botão da ação é o da ferramenta em uso, para a barra destacá-lo. HOW: usa a
// mesma tabela ação→ferramenta de aplicaEdicao (ferramentaDeAcao); assim o destaque nunca discorda
// do que o clique faz. Ação que não escolhe ferramenta (zoom, salvar) nunca fica ativa.
// WHY f != 0: sem documento a ferramenta é zero, e nenhum botão pode parecer escolhido.
func botaoAtivo(a domain.Action, f edicao.Ferramenta) bool {
	alvo, ok := ferramentaDeAcao(a)
	return ok && f != 0 && alvo == f
}

// corFundoBotao escolhe o fundo do botão. Ativo, mistura a cor de destaque do tema com o fundo: o
// botão fica tingido sem perder o contraste do ícone. Inativo, o cinza discreto de antes.
// WHY 0.35 e não a cor cheia: o ícone usa a cor do texto; sobre o destaque puro ele sumiria no
// tema escuro.
func corFundoBotao(bg, fg, destaque color.NRGBA, ativo bool) color.NRGBA {
	if ativo {
		return misturaCor(bg, destaque, 0.35)
	}
	return misturaCor(bg, fg, 0.08)
}

package ui

import (
	"context"
	"errors"
	"log"
	"strings"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/ui/busca"
	"openlitepdf/internal/ui/edicao"
)

// abreBusca mostra o campo e marca que ele deve receber o foco. WHY só marca: o foco do Gio só se
// pede dentro do layout, onde existe a fonte de eventos; fora dele o pedido se perde.
func (e *estado) abreBusca() {
	e.mu.Lock()
	e.buscaAberta = true
	e.pedeFocoBusca = true
	e.mu.Unlock()
	e.w.Invalidate()
}

// fechaBusca esconde o campo e limpa o resultado. O texto do campo fica: quem fecha com Esc e
// reabre com Cmd+F reencontra o termo, como nos leitores de PDF comuns.
func (e *estado) fechaBusca() {
	e.mu.Lock()
	e.buscaAberta = false
	e.busca = busca.Estado{}
	e.mu.Unlock()
	e.w.Invalidate()
}

// fechaBuscaSeAberta é o Esc da tela: só age se a busca está na tela. Devolve true quando fechou,
// para a ação de Esc não cair também na seleção.
func (e *estado) fechaBuscaSeAberta() bool {
	e.mu.Lock()
	aberta := e.buscaAberta
	e.mu.Unlock()
	if aberta {
		e.fechaBusca()
	}
	return aberta
}

// navegaBusca avança ou recua a ocorrência e rola até ela. Sem busca feita, não faz nada.
func (e *estado) navegaBusca(proxima bool) {
	e.mu.Lock()
	if proxima {
		e.busca.Proxima()
	} else {
		e.busca.Anterior()
	}
	e.rolaParaAtualLocked()
	e.mu.Unlock()
	e.w.Invalidate()
}

// rolaParaAtualLocked põe o retângulo da ocorrência atual na vista (AC15.4). Chamada com e.mu travado.
// WHY o retângulo e não o topo da página: com o topo, uma ocorrência no meio de uma página longa
// ficava fora da vista, e Próxima parecia não fazer nada. Sem infos de página (documento ainda
// não carregado) cai no topo da página, o comportamento antigo.
func (e *estado) rolaParaAtualLocked() {
	if e.modelo == nil {
		return
	}
	a, ok := e.busca.Atual()
	if !ok {
		return
	}
	zoom := e.modelo.Zoom()
	y0, y1, ok := e.faixaDaOcorrenciaLocked(a)
	if !ok {
		e.saltaParaLocked(domain.Position{Page: a.Pagina, Zoom: zoom})
		return
	}
	alvo := e.modelo.RolagemParaTrecho(a.Pagina, y0, y1)
	// WHY sair cedo quando não muda: se a ocorrência já está na vista, nada se move e nada entra na
	// pilha do Cmd+[; um salto para o mesmo lugar só pediria o Cmd+[ à toa.
	if alvo == e.modelo.Rolagem() {
		return
	}
	// WHY ScrollY em pt e pelo salto: a Position guarda a distância do topo da página em pt, então a
	// conta converte o alvo em dp de volta. O salto empilha a origem para o Cmd+[ desfazer.
	e.saltaParaLocked(domain.Position{
		Page:    a.Pagina,
		ScrollY: (alvo - e.modelo.Topo(a.Pagina)) / zoom,
		Zoom:    zoom,
	})
}

// faixaDaOcorrenciaLocked devolve a faixa vertical, em dp a partir do topo da página, que a
// ocorrência ocupa. Usa o mesmo cálculo do desenho do realce (RetanguloTela), para a vista centrar
// exatamente o que a pessoa vê pintado. Falso quando não há infos da página ou a ocorrência não tem
// retângulo. Chamada com e.mu travado.
func (e *estado) faixaDaOcorrenciaLocked(a busca.Ocorrencia) (y0, y1 float64, ok bool) {
	if e.anota == nil || a.Pagina < 1 || a.Pagina > len(e.anota.infos) {
		return 0, 0, false
	}
	info := e.anota.infos[a.Pagina-1]
	zoom := e.modelo.Zoom()
	rs := make([]edicao.Retangulo, 0, len(a.Rects))
	for _, r := range a.Rects {
		rs = append(rs, edicao.RetanguloTela(info, edicao.QuadDeRect(r), zoom))
	}
	return faixaVertical(rs)
}

// faixaVertical junta os retângulos de uma ocorrência numa faixa só: do menor topo ao maior fundo.
// Ocorrência que quebra linha tem um retângulo por linha, e centralizar a faixa inteira mantém as
// linhas juntas na vista. Lista vazia não tem faixa, e o chamador cai no topo da página.
func faixaVertical(rs []edicao.Retangulo) (y0, y1 float64, ok bool) {
	if len(rs) == 0 {
		return 0, 0, false
	}
	y0, y1 = rs[0].Y0, rs[0].Y1
	for _, r := range rs[1:] {
		y0 = min(y0, r.Y0)
		y1 = max(y1, r.Y1)
	}
	return y0, y1, true
}

// buscaDoCampo dispara a busca com o texto do campo. Roda no laço de quadros, onde o campo vive;
// o motor responde numa goroutine, nunca aqui, porque Faz espera o render terminar.
func (e *estado) buscaDoCampo() {
	termo := strings.TrimSpace(e.campoBusca.Text())
	if termo == "" {
		return
	}
	e.mu.Lock()
	gen := e.geracao
	aberto := e.modelo != nil
	e.mu.Unlock()
	if !aberto {
		return
	}
	go e.procuraNoMotor(termo, gen)
}

// procuraNoMotor roda a busca no motor do render, sem e.mu, e aplica o resultado só se o documento
// não mudou enquanto ela rodava (deveAplicarBusca). WHY sem trava: Faz espera a goroutine do render,
// e o render pode precisar de e.mu para entregar uma página pronta; segurar a trava aqui travaria a janela.
func (e *estado) procuraNoMotor(termo string, gen uint64) {
	var hits []engine.SearchHit
	err := e.rend.Faz(func(eng engine.Engine) error {
		var err error
		hits, err = eng.Search(context.Background(), termo)
		// Lista cortada no teto ainda serve: a parte achada é navegável; o aviso fica no log.
		if errors.Is(err, engine.ErrSearchTruncated) {
			log.Printf("busca: %v", err)
			err = nil
		}
		return err
	})
	if err != nil {
		log.Printf("busca: %v", err)
		return
	}
	e.mu.Lock()
	if deveAplicarBusca(e.geracao, gen) {
		e.busca.Define(termo, ocorrenciasDe(hits))
		e.rolaParaAtualLocked()
	}
	e.mu.Unlock()
	e.w.Invalidate()
}

// deveAplicarBusca diz se o resultado de uma busca ainda vale: só se a geração não mudou desde que
// a busca começou. Sem isto, a busca de um PDF antigo apareceria sobre um PDF aberto depois dele.
func deveAplicarBusca(geracaoAtual, geracaoDaBusca uint64) bool {
	return geracaoAtual == geracaoDaBusca
}

// ocorrenciasDe converte o resultado do motor no formato do pacote busca. Copia só o necessário,
// para o pacote da busca não depender do tipo do motor.
func ocorrenciasDe(hits []engine.SearchHit) []busca.Ocorrencia {
	out := make([]busca.Ocorrencia, 0, len(hits))
	for _, h := range hits {
		out = append(out, busca.Ocorrencia{Pagina: h.Page, Rects: h.Rects, Antes: h.Antes, Termo: h.Termo, Depois: h.Depois})
	}
	return out
}

// barraBusca desenha o campo no topo e trata Enter e Esc dentro dele. WHY Esc aqui: o campo tem o
// foco, então as teclas da janela não chegam; o filtro pega Esc direto do campo.
func (e *estado) barraBusca(gtx layout.Context, src input.Source) layout.Dimensions {
	for {
		ev, ok := src.Event(key.Filter{Focus: &e.campoBusca, Name: key.NameEscape})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			e.fechaBusca()
			return layout.Dimensions{}
		}
	}
	// Cmd+G e Cmd+Shift+G com o campo focado. WHY um filtro aqui: com foco no campo, o Gio entrega
	// as teclas ao campo e não ao raiz, então os atalhos do keymap não chegariam. Optional Shift
	// deixa o mesmo filtro pegar as duas direções.
	for {
		ev, ok := src.Event(key.Filter{Focus: &e.campoBusca, Name: "G", Required: key.ModShortcut, Optional: key.ModShift})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok {
			if proxima, ok := navegacaoDoCampo(ke); ok {
				e.navegaBusca(proxima)
			}
		}
	}
	// WHY Shift+Enter por filtro: o Editor só gera SubmitEvent sem Shift (widget/editor.go), então o
	// Shift+Enter nunca chegaria como SubmitEvent. Pega-se a tecla aqui, antes do Update, e o Enter
	// puro segue para o Editor. Os dois nomes (Return e Enter do teclado numérico) valem igual.
	for _, nome := range []key.Name{key.NameReturn, key.NameEnter} {
		for {
			ev, ok := src.Event(key.Filter{Focus: &e.campoBusca, Name: nome, Required: key.ModShift})
			if !ok {
				break
			}
			if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
				e.enterNoCampo(true)
			}
		}
	}
	// WHY Update e não Layout: o Editor entrega o Enter como SubmitEvent só ao ser consumido aqui.
	for {
		ev, ok := e.campoBusca.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			e.enterNoCampo(false)
		}
	}
	// WHY o clique lido ANTES do layout dos botões: no Gio 0.10 o Clicked que ninguém lê se perde
	// quando o botão desenha (mesmo motivo da barra, T203). E WHY com o termo do campo habilitando:
	// sem resultado os botões ficam cinza e o clique é descartado por deveDisparar.
	e.mu.Lock()
	snap := e.busca
	e.mu.Unlock()
	temResultado := snap.Total() > 0
	if deveDisparar(temResultado, e.botoesBusca.anterior.Clicked(gtx)) {
		e.dispara(domain.ActPrevMatch)
	}
	if deveDisparar(temResultado, e.botoesBusca.proxima.Clicked(gtx)) {
		e.dispara(domain.ActNextMatch)
	}
	// WHY 0 / 0 sem resultado (AC15.1): o contador fica sempre na tela enquanto a busca está aberta,
	// para a pessoa ver que a busca rodou mesmo sem achar nada.
	contagem := domain.FormataIndicadorPagina(snap.Posicao(), snap.Total())
	return layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		// WHY fundo opaco: a faixa fica empilhada sobre a Página (Stacked). Sem fundo, o texto do campo
		// e o contador caíam em cima do branco do PDF e sumiam. HOW: Background mede a faixa primeiro
		// e pinta um retângulo da cor do tema com o mesmo tamanho, por baixo.
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			defer clip.Rect{Max: gtx.Constraints.Min}.Push(gtx.Ops).Pop()
			paint.ColorOp{Color: e.th.Bg}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, func(gtx layout.Context) layout.Dimensions {
			return e.faixaBusca(gtx, contagem, temResultado)
		})
	})
}

// faixaBusca desenha o campo, o contador e os dois botões numa linha.
func (e *estado) faixaBusca(gtx layout.Context, contagem string, temResultado bool) layout.Dimensions {
	return layout.UniformInset(unit.Dp(8)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, material.Editor(e.th, &e.campoBusca, "Buscar").Layout),
			layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
			layout.Rigid(material.Label(e.th, unit.Sp(13), contagem).Layout),
			layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
			layout.Rigid(e.botaoBusca(&e.botoesBusca.anterior, "busca_anterior", temResultado)),
			layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
			layout.Rigid(e.botaoBusca(&e.botoesBusca.proxima, "busca_proxima", temResultado)),
		)
	})
}

// botoesBusca são os dois botões ao lado do campo. Ficam no estado da janela, e não criados a cada
// quadro, porque o Clickable guarda o clique até o quadro que o lê (mesmo motivo da barra).
type botoesBusca struct {
	anterior widget.Clickable
	proxima  widget.Clickable
}

// botaoBusca desenha um botão da busca com o estilo da barra. Desabilitado, o gtx vira Disabled e o
// botão fica cinza; o clique já foi lido antes e descartado por deveDisparar.
func (e *estado) botaoBusca(b *widget.Clickable, textoID string, habilitado bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if !habilitado {
			gtx = gtx.Disabled()
		}
		return e.estiloBotao(material.Button(e.th, b, Texto(textoID))).Layout(gtx)
	}
}

// enterNoCampo aplica o Enter (ou Shift+Enter) do campo: a regra pura DecideEnter escolhe entre
// refazer a busca e navegar. WHY a trava só para ler o termo: navegaBusca e buscaDoCampo pegam e.mu
// por conta própria, e pegar aqui de novo travaria a janela.
func (e *estado) enterNoCampo(shift bool) {
	e.mu.Lock()
	atual := e.busca.Termo()
	e.mu.Unlock()
	switch busca.DecideEnter(atual, e.campoBusca.Text(), shift) {
	case busca.Proxima:
		e.navegaBusca(true)
	case busca.Anterior:
		e.navegaBusca(false)
	default:
		e.buscaDoCampo()
	}
}

// aplicaFocoJanela decide quem recebe o teclado neste quadro. Com o campo aberto, o foco vai ao
// campo só quando foi pedido; caso contrário a janela recupera o foco a cada quadro, como antes.
func (e *estado) aplicaFocoJanela(src input.Source, campoAberto, pedeFoco bool) {
	if !campoAberto {
		src.Execute(key.FocusCmd{Tag: &e.raiz})
		return
	}
	if pedeFoco {
		src.Execute(key.FocusCmd{Tag: &e.campoBusca})
	}
}

// formasBuscaDaPagina junta o realce de cada ocorrência da página n. A atual recebe o estilo próprio
// para o usuário ver qual o Próxima/Anterior escolheu.
func formasBuscaDaPagina(marcas marcasTela, n int, zoom float64) []edicao.Forma {
	if n < 1 || n > len(marcas.infos) {
		return nil
	}
	var out []edicao.Forma
	for i, o := range marcas.ocorrencias {
		if o.Pagina != n {
			continue
		}
		out = append(out, edicao.FormasDaBusca(marcas.infos[n-1], o.Rects, i == marcas.atual, zoom)...)
	}
	return out
}

// navegacaoDoCampo traduz a tecla pega no campo de busca: Cmd+G é próxima, Cmd+Shift+G é anterior.
// Soltar a tecla ou outra combinação não navega. Função pura para o teste não precisar de janela.
func navegacaoDoCampo(ke key.Event) (proxima, ok bool) {
	if ke.State != key.Press || ke.Name != "G" || !ke.Modifiers.Contain(key.ModShortcut) {
		return false, false
	}
	return !ke.Modifiers.Contain(key.ModShift), true
}

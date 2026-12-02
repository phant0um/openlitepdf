package ui

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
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

// rolaParaAtualLocked põe o topo da página da ocorrência atual na vista. Chamada com e.mu travado.
// WHY Topo e não a posição exata do retângulo: a página inteira fica visível e a ocorrência cai
// dentro dela; Rola já limita nas bordas do documento.
func (e *estado) rolaParaAtualLocked() {
	if e.modelo == nil {
		return
	}
	a, ok := e.busca.Atual()
	if !ok {
		return
	}
	// WHY pelo salto e não pela rolagem direta: a busca também empilha a posição de origem, para o
	// Cmd+[ desfazer o salto para a ocorrência.
	e.saltaParaLocked(domain.Position{Page: a.Pagina, Zoom: e.modelo.Zoom()})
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
		out = append(out, busca.Ocorrencia{Pagina: h.Page, Rects: h.Rects})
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
	// WHY Update e não Layout: o Editor entrega o Enter como SubmitEvent só ao ser consumido aqui.
	for {
		ev, ok := e.campoBusca.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			e.buscaDoCampo()
		}
	}
	e.mu.Lock()
	snap := e.busca
	e.mu.Unlock()
	rotulo := ""
	switch {
	case snap.Total() > 0:
		rotulo = fmt.Sprintf(Texto("busca_contagem"), snap.Posicao(), snap.Total())
	case snap.Termo() != "":
		rotulo = Texto("busca_nenhuma")
	}
	return layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(8)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, material.Editor(e.th, &e.campoBusca, "Buscar").Layout),
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Rigid(material.Label(e.th, unit.Sp(13), rotulo).Layout),
			)
		})
	})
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

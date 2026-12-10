package ui

import (
	"fmt"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"openlitepdf/internal/domain"
)

// desenhaPainel desenha a coluna de anotações: uma lista rolável em que cada linha é clicável. O
// clique leva à página da linha (vaiParaPagina). O clique chega no quadro seguinte ao desenho da
// área, e é lido antes do Layout do mesmo quadro (ver o WHY abaixo).
func (e *estado) desenhaPainel(gtx layout.Context, linhas []domain.PanelRow) layout.Dimensions {
	w := min(gtx.Dp(unit.Dp(painelLarguraDp)), gtx.Constraints.Max.X)
	gtx.Constraints.Min.X = w
	gtx.Constraints.Max.X = w
	for len(e.painelBotoes) < len(linhas) {
		e.painelBotoes = append(e.painelBotoes, widget.Clickable{})
	}
	for len(e.painelCitacoes) < len(linhas) {
		e.painelCitacoes = append(e.painelCitacoes, widget.Clickable{})
	}
	if len(linhas) == 0 {
		return layout.UniformInset(unit.Dp(8)).Layout(gtx, material.Body2(e.th, Texto("painel_vazio")).Layout)
	}
	// WHY os cliques são lidos ANTES do desenho: no Gio 0.10, Clickable.Layout consome os eventos
	// pendentes e descarta os cliques não lidos; lidos depois da lista, eles já tinham sumido.
	for i := range linhas {
		if e.painelBotoes[i].Clicked(gtx) {
			if p, ok := paginaDaLinha(linhas, i); ok {
				e.vaiParaPagina(p)
			}
		}
		if e.painelCitacoes[i].Clicked(gtx) {
			// WHY go: o stat do vault e a checagem de Anotação não cabem no quadro do Gio; a
			// linha é copiada por valor, então a goroutine não depende do slice do painel.
			go e.copiaCitacaoLinha(linhas[i])
		}
	}
	// WHY o eixo é posto aqui: o valor zero de widget.List é horizontal (layout.Horizontal = 0), e a
	// coluna saía com as Anotações lado a lado, cortadas na borda da janela.
	e.painelLista.Axis = layout.Vertical
	dims := material.List(e.th, &e.painelLista).Layout(gtx, len(linhas), func(gtx layout.Context, i int) layout.Dimensions {
		// WHY o botão fica embaixo da linha e fora do Clickable dela: clicar em Copiar como citação não
		// pode também levar a leitura à página.
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return e.linhaDoPainel(gtx, linhas[i], &e.painelBotoes[i])
			}),
			// WHY estiloBotao: o mesmo botão discreto da barra; o padrão escuro do Material repetido em
			// cada linha pesava mais que o trecho da Anotação.
			layout.Rigid(e.estiloBotao(material.Button(e.th, &e.painelCitacoes[i], Texto("painel_copiar_citacao"))).Layout),
		)
	})
	return dims
}

// linhaDoPainel desenha uma linha: página e tipo em cima, trecho no meio, comentário embaixo em campo
// próprio. WHY campos separados: o trecho é o texto marcado e o comentário é do autor; a tela não
// pode juntar os dois numa frase que pareça um só texto.
func (e *estado) linhaDoPainel(gtx layout.Context, r domain.PanelRow, b *widget.Clickable) layout.Dimensions {
	cabeca := fmt.Sprintf("%s %d · %s", Texto("painel_pagina"), r.Page, domain.NomeSubtipo(r.Subtype))
	// WHY gravar e depois pintar: o fundo tem de ficar ATRÁS do texto, mas só se conhece o tamanho da
	// linha depois do layout. Grava-se o conteúdo, mede-se, pinta-se o fundo e só então se encaixa o
	// conteúdo gravado. A linha marcada leva o fundo da seleção de Anotação (AC19.2); lido sem e.mu.
	rec := op.Record(gtx.Ops)
	dims := b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(6)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(material.Label(e.th, unit.Sp(13), cabeca).Layout),
				layout.Rigid(material.Body2(e.th, r.Excerpt).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if r.Comment == "" {
						return layout.Dimensions{}
					}
					return material.Caption(e.th, domain.Sanitize(r.Comment, domain.SingleLine)).Layout(gtx)
				}),
			)
		})
	})
	conteudo := rec.Stop()
	if sel := e.selVista.Load(); sel != nil && sel.chave == r.Key {
		paint.FillShape(gtx.Ops, misturaCor(e.th.Bg, e.th.Fg, 0.15), clip.Rect{Max: dims.Size}.Op())
	}
	conteudo.Add(gtx.Ops)
	return dims
}

// vaiParaPagina rola a leitura até o topo da página. Usa o Modelo (Topo e Rola), como as teclas de
// página seguinte; a rolagem é limitada pelo próprio Modelo, então página fora do intervalo não quebra.
func (e *estado) vaiParaPagina(pagina int) {
	e.mu.Lock()
	if m := e.modelo; m != nil && pagina >= 1 && pagina <= m.Total() {
		e.saltaParaLocked(domain.Position{Page: pagina, Zoom: m.Zoom()})
	}
	e.mu.Unlock()
	e.w.Invalidate()
}

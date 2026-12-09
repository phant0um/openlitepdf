package ui

import (
	"fmt"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"openlitepdf/internal/domain"
)

// desenhaPainel desenha a coluna de anotações: uma lista rolável em que cada linha é clicável. O
// clique leva à página da linha (vaiParaPagina). WHY a checagem de Clicked fica depois do desenho:
// o Clickable só registra o clique depois que o quadro desenhou a área dele.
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
	dims := material.List(e.th, &e.painelLista).Layout(gtx, len(linhas), func(gtx layout.Context, i int) layout.Dimensions {
		// WHY o botão fica embaixo da linha e fora do Clickable dela: clicar em Copiar como citação não
		// pode também levar a leitura à página.
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return e.linhaDoPainel(gtx, linhas[i], &e.painelBotoes[i])
			}),
			layout.Rigid(material.Button(e.th, &e.painelCitacoes[i], Texto("painel_copiar_citacao")).Layout),
		)
	})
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
	return dims
}

// linhaDoPainel desenha uma linha: página e tipo em cima, trecho no meio, comentário embaixo em campo
// próprio. WHY campos separados: o trecho é o texto marcado e o comentário é do autor; a tela não
// pode juntar os dois numa frase que pareça um só texto.
func (e *estado) linhaDoPainel(gtx layout.Context, r domain.PanelRow, b *widget.Clickable) layout.Dimensions {
	cabeca := fmt.Sprintf("%s %d · %s", Texto("painel_pagina"), r.Page, domain.Sanitize(r.Subtype, domain.SingleLine))
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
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

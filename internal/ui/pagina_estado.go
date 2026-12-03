package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/widget/material"
)

// estadoDaPagina diz o que a página mostra no quadro. A decisão é pura para o teste não precisar de
// janela; desenhaPaginas só executa o ramo escolhido.
type estadoDaPagina int

const (
	// estadoVazio é página pendente ainda dentro do limiar: só o fundo, sem indicador.
	estadoVazio estadoDaPagina = iota
	// estadoImagem é página com render pronto.
	estadoImagem
	// estadoCarregando é render pendente que já passou do limiar: fundo mais indicador.
	estadoCarregando
	// estadoFalhou é render que falhou: fundo mais aviso de texto, sem indicador.
	estadoFalhou
)

// estadoPagina escolhe o estado a partir de três fatos. WHY falha antes de carregando: uma página
// falha não volta a chegar, e tratá-la como carregando deixaria um indicador que mente para sempre.
func estadoPagina(pronta, falhou, mostrarCarregando bool) estadoDaPagina {
	switch {
	case pronta:
		return estadoImagem
	case falhou:
		return estadoFalhou
	case mostrarCarregando:
		return estadoCarregando
	}
	return estadoVazio
}

// desenhaAvisoFalha escreve o texto de falha centralizado na página, na cor de texto do tema.
// WHY Constraints Exact no tamanho da página: o rótulo quebra linha dentro da página e o Center
// o põe no meio, sem depender do tamanho da janela.
func (e *estado) desenhaAvisoFalha(gtx layout.Context, wPx, hPx int, pal paleta) {
	g := gtx
	g.Constraints = layout.Exact(image.Pt(wPx, hPx))
	rotulo := material.Body2(e.th, Texto("pagina_falhou"))
	rotulo.Color = pal.Texto
	layout.Center.Layout(g, rotulo.Layout)
}

package ui

import (
	"image"
	"image/color"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"openlitepdf/internal/domain"
)

// tamanhoAmostraDp é o lado da amostra de cor (AC17.2). WHY 16: cabe na faixa de 28 dp dos botões sem
// dominar, e é grande o bastante para o olho ler a cor sem ampliar.
const tamanhoAmostraDp = 16

// raioAmostraDp são os cantos da amostra. WHY 3 e não o raio dos botões: a amostra é menor, e um raio
// de 4 dp comeria a área da cor.
const raioAmostraDp = 3

// espessuraContornoDp é a faixa da cor da amostra escolhida que sobra como contorno. WHY 2: um anel de
// 1 dp some no tema escuro; 2 dp aparece nos dois temas sem mudar o tamanho da amostra.
const espessuraContornoDp = 2

// corEscolhida devolve a cor do realce escolhida na sessão (AC17.3). Zero é o estado inicial de quem
// nunca escolheu; vale o padrão, amarelo. WHY atômico: o clique escreve na faixa (laço de quadros) e a
// criação da pendente lê numa goroutine, então a trava de e.mu não entra aqui.
func (e *estado) corEscolhida() domain.CorDestaque {
	c := domain.CorDestaque(e.corRealce.Load())
	if c == 0 {
		return domain.CorDestaquePadrao
	}
	return c
}

// escolheCor grava a cor e troca a ferramenta para Destacar (AC17.2). WHY a cor antes do dispara: a
// ferramenta vira Destacar e a próxima marcação já sai com a cor nova.
func (e *estado) escolheCor(c domain.CorDestaque) {
	e.corRealce.Store(int32(c))
	e.dispara(domain.ActHighlight)
}

// amostrasBarra monta as quatro amostras, na ordem de domain.CoresDestaque. Os índices são os da faixa
// (depois dos botões), para a dica e o clique acharem a amostra certa.
func (e *estado) amostrasBarra(habilitado bool) []elementoBarra {
	out := make([]elementoBarra, len(domain.CoresDestaque))
	for k := range domain.CoresDestaque {
		out[k] = elementoBarra{item: len(e.barra.itens) + k, desenha: e.amostra(k, habilitado)}
	}
	return out
}

// amostra desenha uma cor do realce. A escolhida ganha contorno: uma faixa da cor do texto por trás e a
// cor por cima, menor. WHY o contorno com a cor do texto: o tema escuro e o claro mudam a cor do texto,
// então o contorno acompanha o tema sem cor fixa.
// WHY a tag e o PassOp como nos botões: a dica da amostra precisa de Enter e Leave sem tapar o clique.
func (e *estado) amostra(k int, habilitado bool) layout.Widget {
	d := domain.CoresDestaque[k]
	return func(gtx layout.Context) layout.Dimensions {
		lado := gtx.Dp(unit.Dp(tamanhoAmostraDp))
		tam := image.Pt(lado, lado)
		raio := gtx.Dp(unit.Dp(raioAmostraDp))
		cor := corDoRGB(d.RGB, 0xff)
		if !habilitado {
			cor.A /= 3
		}
		escolhida := e.corEscolhida() == d.Cor
		dims := e.barra.amostras[k].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			// WHY a descrição é o nome da cor: sem texto visível, o leitor de tela precisa do nome, como os botões.
			semantic.Button.Add(gtx.Ops)
			semantic.DescriptionOp(Texto(d.TextID)).Add(gtx.Ops)
			if escolhida {
				borda := clip.UniformRRect(image.Rectangle{Max: tam}, raio).Push(gtx.Ops)
				paint.Fill(gtx.Ops, e.th.Fg)
				borda.Pop()
				folga := gtx.Dp(unit.Dp(espessuraContornoDp))
				interna := image.Rectangle{Min: image.Pt(folga, folga), Max: image.Pt(lado-folga, lado-folga)}
				miolo := clip.UniformRRect(interna, max(raio-folga, 0)).Push(gtx.Ops)
				paint.Fill(gtx.Ops, cor)
				miolo.Pop()
			} else {
				pintura := clip.UniformRRect(image.Rectangle{Max: tam}, raio).Push(gtx.Ops)
				paint.Fill(gtx.Ops, cor)
				pintura.Pop()
			}
			return layout.Dimensions{Size: tam}
		})
		// WHY PassOp e área própria: mesma razão de botao, a dica da amostra não pode tapar o clique.
		passa := pointer.PassOp{}.Push(gtx.Ops)
		area := clip.Rect(image.Rect(0, 0, dims.Size.X, dims.Size.Y)).Push(gtx.Ops)
		event.Op(gtx.Ops, &e.barra.tags[len(e.barra.itens)+k])
		area.Pop()
		passa.Pop()
		return dims
	}
}

// corDoRGB converte a cor do domínio (0 a 1) em NRGBA com o alfa dado. WHY arredondar e não truncar:
// 0.55 vezes 255 é 140,25; truncar daria o mesmo tom, mas 0.9 vezes 255 é 229,5, e o arredondamento
// garante que a amostra e o realce na página saiam com o mesmo byte.
func corDoRGB(c domain.RGB, alfa uint8) color.NRGBA {
	return color.NRGBA{R: uint8(c.R*255 + 0.5), G: uint8(c.G*255 + 0.5), B: uint8(c.B*255 + 0.5), A: alfa}
}

// textoDica diz o texto da dica para o índice sob o ponteiro: a dica do botão, ou o nome da cor para
// uma amostra (AC17.2). Índice inválido devolve vazio, e a barra não desenha dica.
func (e *estado) textoDica(i int) string {
	n := len(e.barra.itens)
	switch {
	case i >= 0 && i < n:
		return domain.DicaToolbar(e.barra.itens[i], e.barra.keymap)
	case i >= n && i < n+len(domain.CoresDestaque):
		return Texto(domain.CoresDestaque[i-n].TextID)
	}
	return ""
}

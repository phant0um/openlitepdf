package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// TestRecortaAreaCortaOQuePassaDaBorda prova que recortaArea corta o que o conteúdo desenha fora da
// área. WHY: a Página rolada tem y negativo e era pintada sobre a barra (achado no teste da T404).
// HOW: o Gio aplica o mesmo recorte à pintura e às áreas de clique, então dá para testar sem GPU: o
// conteúdo registra uma área de clique que começa 100 px acima da área; um clique nesse trecho de cima
// não pode chegar, e um clique dentro da área chega. A área fica deslocada 50 px para baixo, como a
// Página fica abaixo da barra. Negativo plantado: recortaArea sem o clip reprova.
func TestRecortaAreaCortaOQuePassaDaBorda(t *testing.T) {
	var tag int
	r := new(input.Router)
	quadro := func() {
		ops := new(op.Ops)
		gtx := layout.Context{Ops: ops, Constraints: layout.Exact(image.Pt(400, 300)), Source: r.Source()}
		for {
			if _, ok := gtx.Event(pointer.Filter{Target: &tag, Kinds: pointer.Press}); !ok {
				break
			}
		}
		desloca := op.Offset(image.Pt(0, 50)).Push(ops)
		recortaArea(gtx, func(gtx layout.Context) layout.Dimensions {
			area := clip.Rect(image.Rect(0, -100, 400, 300)).Push(gtx.Ops)
			event.Op(gtx.Ops, &tag)
			area.Pop()
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		desloca.Pop()
		r.Frame(ops)
	}
	clica := func(y float32) bool {
		quadro()
		p := f32.Pt(200, y)
		r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		_, ok := r.Event(pointer.Filter{Target: &tag, Kinds: pointer.Press})
		return ok
	}
	if clica(20) {
		t.Fatal("clique acima da área (onde fica a barra) chegou ao conteúdo; o recorte não cortou")
	}
	if !clica(120) {
		t.Fatal("clique dentro da área não chegou ao conteúdo")
	}
}

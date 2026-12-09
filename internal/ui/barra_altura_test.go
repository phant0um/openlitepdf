package ui

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
)

// TestBarraNaoOcupaAJanela reproduz o quadro real: o Gio entrega Min igual a Max (a janela toda).
// WHY: com esse mínimo repassado aos botões, a faixa ficou com a altura da janela e a Página sumiu
// (bug visto por Michel no teste manual da T203). A faixa tem de ser uma linha de botões: aqui, no
// máximo um quarto da altura da janela. Negativo plantado: tirar o zero do Min em barraLayout reprova.
func TestBarraNaoOcupaAJanela(t *testing.T) {
	janela := image.Pt(1200, 800)
	gtx := layout.Context{Ops: new(op.Ops), Constraints: layout.Exact(janela)}
	e := &estado{th: material.NewTheme(), barra: novaBarra()}
	d := e.barraLayout(gtx, nil)
	if d.Size.Y <= 0 || d.Size.Y > janela.Y/4 {
		t.Fatalf("altura da faixa = %d px numa janela de %d px; esperado entre 1 e %d", d.Size.Y, janela.Y, janela.Y/4)
	}
	if d.Size.X > janela.X {
		t.Fatalf("largura da faixa = %d px, maior que a janela (%d px)", d.Size.X, janela.X)
	}
}

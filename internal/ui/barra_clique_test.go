package ui

import (
	"image"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"

	"openlitepdf/internal/domain"
)

// quadroBarra desenha a barra uma vez com o roteador de eventos do Gio, como a janela faz.
func quadroBarra(e *estado, r *input.Router, janela image.Point) layout.Dimensions {
	ops := new(op.Ops)
	gtx := layout.Context{Ops: ops, Constraints: layout.Exact(janela), Source: r.Source()}
	d := e.barraLayout(gtx, nil)
	r.Frame(ops)
	return d
}

// TestCliqueNoBotaoDaBarraDispara clica no meio do primeiro botão (Abrir, sempre ativo) pelo roteador
// do Gio e espera ActOpen. WHY: o botão não respondia ao clique (teste manual da T203) por dois
// defeitos: a barra lia Clicked depois do Layout, que já tinha descartado o clique, e a área da dica
// tapava o botão. Negativos plantados: um Layout do botão antes da leitura do clique reprova; tirar o
// PassOp da área da dica também reprova.
func TestCliqueNoBotaoDaBarraDispara(t *testing.T) {
	var got []domain.Action
	e := &estado{th: material.NewTheme(), barra: novaBarra()}
	e.disparaTeste = func(a domain.Action) { got = append(got, a) }
	r := new(input.Router)
	janela := image.Pt(1600, 800)
	d := quadroBarra(e, r, janela)
	// O primeiro botão começa no recuo de 2 dp; um ponto a 20 px da borda e no meio da altura cai nele.
	p := f32.Pt(20, float32(d.Size.Y)/2)
	r.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p},
	)
	quadroBarra(e, r, janela)
	if len(got) != 1 || got[0] != domain.ActOpen {
		t.Fatalf("clique no primeiro botão disparou %v; esperado [ActOpen]", got)
	}
}

// TestAcaoDoMenuNaoRodaNaChamada prova que o item de menu não executa a ação dentro da chamada do
// AppKit. WHY: na main thread, o Invalidate do fim de aplicaAcao esperava o mutex da janela do Gio e
// o app travava (Cmd+- no teste manual da T203). HOW: o teste segura um mutex que o disparo precisa;
// se OnAction rodasse a ação na própria chamada, ela não voltaria. Negativo plantado: OnAction direto
// em e.dispara reprova por tempo.
func TestAcaoDoMenuNaoRodaNaChamada(t *testing.T) {
	var trava sync.Mutex
	feito := make(chan domain.Action, 1)
	e := &estado{}
	e.disparaTeste = func(a domain.Action) {
		trava.Lock()
		defer trava.Unlock()
		feito <- a
	}
	trava.Lock()
	voltou := make(chan struct{})
	go func() {
		e.callbacksMac().OnAction(domain.ActZoomOut)
		close(voltou)
	}()
	select {
	case <-voltou:
	case <-time.After(2 * time.Second):
		trava.Unlock()
		t.Fatal("OnAction rodou a ação dentro da chamada do menu; na main thread isso trava a janela")
	}
	trava.Unlock()
	select {
	case a := <-feito:
		if a != domain.ActZoomOut {
			t.Fatalf("ação disparada = %v; esperado ActZoomOut", a)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a ação do menu nunca chegou ao disparo")
	}
}

// TestPainelListaVertical desenha o painel com duas linhas e confere o eixo da lista. WHY: o valor zero
// de widget.List é horizontal e as Anotações saíam lado a lado. Negativo plantado: sem a linha que põe
// o eixo, o teste reprova.
func TestPainelListaVertical(t *testing.T) {
	e := &estado{th: material.NewTheme()}
	gtx := layout.Context{Ops: new(op.Ops), Constraints: layout.Exact(image.Pt(280, 600))}
	linhas := []domain.PanelRow{{Page: 0}, {Page: 1}}
	e.desenhaPainel(gtx, linhas)
	if e.painelLista.Axis != layout.Vertical {
		t.Fatalf("eixo da lista do painel = %v; esperado vertical", e.painelLista.Axis)
	}
}

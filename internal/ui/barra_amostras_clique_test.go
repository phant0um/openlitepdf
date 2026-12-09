package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/widget/material"

	"openlitepdf/internal/domain"
)

// TestCliqueNaAmostraEscolheCorEDestaca clica na amostra verde pelo roteador do Gio e espera a cor
// verde escolhida e ActHighlight disparado (AC17.2). WHY o documento aberto: Destacar só habilita com
// documento, e a amostra segue a mesma regra do botão. Negativo plantado: escolheCor sem o dispara
// reprova (a lista de disparos fica vazia).
func TestCliqueNaAmostraEscolheCorEDestaca(t *testing.T) {
	var got []domain.Action
	e := &estado{th: material.NewTheme(), barra: novaBarra()}
	e.temDocumento.Store(true)
	e.disparaTeste = func(a domain.Action) { got = append(got, a) }
	r := new(input.Router)
	janela := image.Pt(1600, 800)
	d := quadroBarra(e, r, janela)
	// A amostra verde é a segunda (índice 1). O quadro anterior já gravou a posição dela na faixa.
	x := float32(e.barra.amostraX[1]) + 8
	p := f32.Pt(x, float32(d.Size.Y)/2)
	r.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p},
	)
	quadroBarra(e, r, janela)
	if len(got) != 1 || got[0] != domain.ActHighlight {
		t.Fatalf("clique na amostra verde disparou %v; esperado [ActHighlight]", got)
	}
	if c := e.corEscolhida(); c != domain.CorVerde {
		t.Fatalf("cor escolhida = %d; esperado verde (%d)", c, domain.CorVerde)
	}
}

// TestCorPadraoEAmarelaAntesDeEscolher prova AC17.3: sem escolha, a cor é o amarelo padrão.
func TestCorPadraoEAmarelaAntesDeEscolher(t *testing.T) {
	e := &estado{}
	if c := e.corEscolhida(); c != domain.CorDestaquePadrao {
		t.Fatalf("cor sem escolha = %d; esperado padrão %d", c, domain.CorDestaquePadrao)
	}
}

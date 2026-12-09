package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"sync"
	"sync/atomic"
	"testing"

	"openlitepdf/internal/domain"
)

// TestColunaPainelEscondidoNaoOcupaLargura cobre AC18.4 pela função que o layout usa: com o painel
// escondido a coluna mede zero, então o Flexed da Página fica com a janela inteira. Com o painel
// visível a coluna mede a largura do painel; sem esse contraponto, uma coluna que sempre medisse zero
// passaria. Negativo plantado: desenhar o painel mesmo escondido reprova.
func TestColunaPainelEscondidoNaoOcupaLargura(t *testing.T) {
	e := &estado{th: material.NewTheme()}
	gtx := layout.Context{Ops: new(op.Ops), Constraints: layout.Constraints{Max: image.Pt(1000, 600)}}
	if d := e.colunaPainel(gtx, false, nil); d.Size.X != 0 {
		t.Fatalf("coluna do painel escondido mede %d px; quer 0", d.Size.X)
	}
	gtx = layout.Context{Ops: new(op.Ops), Constraints: layout.Constraints{Max: image.Pt(1000, 600)}}
	want := gtx.Dp(unit.Dp(painelLarguraDp))
	if d := e.colunaPainel(gtx, true, nil); d.Size.X != want {
		t.Fatalf("coluna do painel visível mede %d px; quer %d", d.Size.X, want)
	}
}

// TestAlternaPainelInverte: cada chamada inverte o valor. Parte de true, que é o estado ao abrir
// (AC18.3), e volta a true depois de duas chamadas.
func TestAlternaPainelInverte(t *testing.T) {
	var b atomic.Bool
	b.Store(true)
	alternaPainel(&b)
	if b.Load() {
		t.Fatal("depois de uma alternância o painel continua visível; quer escondido")
	}
	alternaPainel(&b)
	if !b.Load() {
		t.Fatal("depois de duas alternâncias o painel não voltou a visível")
	}
}

// TestAlternaPainelConcorrenteNaoPerdeClique: o atalho e o menu podem alternar ao mesmo tempo. Um
// número par de alternâncias concorrentes tem de devolver o valor original. Com Load e Store em vez do
// CAS, duas leituras iguais fariam um clique se perder e o valor final sairia errado. Roda com -race.
func TestAlternaPainelConcorrenteNaoPerdeClique(t *testing.T) {
	var b atomic.Bool
	b.Store(true)
	const n = 200
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			alternaPainel(&b)
		}()
	}
	wg.Wait()
	if !b.Load() {
		t.Fatalf("depois de %d alternâncias concorrentes o painel ficou escondido; quer visível (par)", n)
	}
}

// TestAcaoTogglePanelSempreHabilitada: o painel não depende de documento nem de Seleção, então o botão e
// o item de menu ficam ativos em qualquer estado. Um estado vazio é o caso mais restrito.
func TestAcaoTogglePanelSempreHabilitada(t *testing.T) {
	if !acaoHabilitadaEm(domain.ActTogglePanel, estadoAcoes{}) {
		t.Fatal("ActTogglePanel desabilitada sem documento; quer habilitada")
	}
}

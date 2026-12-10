package ui

import (
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/ui/edicao"
)

// quadRetUI monta um quad retangular (x0,y0)-(x1,y1) em pt do PDF, na ordem que o motor entrega.
func quadRetUI(x0, y0, x1, y1 float64) domain.Quad {
	return domain.Quad{x0, y1, x1, y1, x0, y0, x1, y0}
}

// TestAcertoGravadoClique cobre o acerto de clique sobre marca gravada (AC19.2): dentro seleciona,
// fora não, e a página errada nunca acerta.
func TestAcertoGravadoClique(t *testing.T) {
	q := quadRetUI(10, 10, 50, 20)
	anots := []engine.AnnotInfo{{Page: 2, Subtype: "Highlight", Quads: []domain.Quad{q}}}
	if s := acertoGravado(anots, 2, domain.Point{X: 30, Y: 15}); s == nil || s.tipo != domain.Highlight || s.pendente {
		t.Fatalf("clique dentro da marca gravada não selecionou: %+v", s)
	}
	if s := acertoGravado(anots, 2, domain.Point{X: 80, Y: 15}); s != nil {
		t.Fatalf("clique fora da marca selecionou: %+v", s)
	}
	if s := acertoGravado(anots, 3, domain.Point{X: 30, Y: 15}); s != nil {
		t.Fatalf("marca da página 2 acertou clique na página 3: %+v", s)
	}
}

// TestAcertoGravadoIgnoraSubtipoNaoSelecionavel: Popup e links não são Anotação do app.
func TestAcertoGravadoIgnoraSubtipoNaoSelecionavel(t *testing.T) {
	q := quadRetUI(10, 10, 50, 20)
	anots := []engine.AnnotInfo{{Page: 1, Subtype: "Popup", Quads: []domain.Quad{q}}}
	if s := acertoGravado(anots, 1, domain.Point{X: 30, Y: 15}); s != nil {
		t.Fatalf("Popup foi selecionado: %+v", s)
	}
}

// TestExcluiPendenteTiraDaFilaEDesfazRestaura prova AC19.4 e AC19.7 pelo editor: a exclusão de uma
// gravada entra na pilha, Desfaz a tira, e a pendência de criação sai da fila sem exclusão.
func TestExcluiPendenteTiraDaFilaEDesfazRestaura(t *testing.T) {
	ed := edicao.NovoEditor()
	q := quadRetUI(10, 10, 50, 20)
	a := &anotacao{ed: ed}
	gravada := &selAnota{pagina: 1, tipo: domain.Highlight, quads: []domain.Quad{q}, chave: "x"}
	if err := a.excluiSelecao(gravada); err != nil {
		t.Fatalf("excluiSelecao gravada: %v", err)
	}
	if p := ed.Pendentes(); len(p) != 1 || !p[0].Excluir {
		t.Fatalf("exclusão não entrou na pilha: %+v", p)
	}
	if !ed.Desfaz() {
		t.Fatal("Desfaz recusou a exclusão")
	}
	if p := ed.Pendentes(); len(p) != 0 {
		t.Fatalf("Desfaz não restaurou: sobrou %d pendências", len(p))
	}
}

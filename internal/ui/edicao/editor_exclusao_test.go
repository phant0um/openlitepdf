package edicao

import (
	"context"
	"errors"
	"testing"

	"openlitepdf/internal/domain"
)

// mídia e quad de referência: a anotação de teste cabe na página, então a validação de criação passa.
var (
	midiaExclusao = domain.Rect{X0: 0, Y0: 0, X1: 595, Y1: 842}
	quadExclusao  = domain.Quad{72, 700, 200, 700, 72, 688, 200, 688}
)

// anotacaoDoArquivo é a marca que já está no PDF, a que a exclusão aponta.
func anotacaoDoArquivo() domain.Annotation {
	return domain.Annotation{Page: 1, Type: domain.Highlight, Quads: []domain.Quad{quadExclusao}}
}

// gravadorGravacoes guarda cada pedido que o Salvar mandou, para o teste conferir o que saiu.
type gravadorGravacoes struct {
	pedidos []Pedido
}

func (g *gravadorGravacoes) Grava(_ context.Context, p Pedido) (Resposta, error) {
	g.pedidos = append(g.pedidos, p)
	return Resposta{}, nil
}

// TestEditorExclui_DesfazRefaz cobre AC19.4: a exclusão é pendente, entra na pilha de desfazer, e
// Cmd+Z a desfaz; refazer a põe de volta.
func TestEditorExclui_DesfazRefaz(t *testing.T) {
	e := NovoEditor()
	if err := e.Exclui(anotacaoDoArquivo()); err != nil {
		t.Fatalf("Exclui: %v", err)
	}
	if !e.Editado() {
		t.Fatal("exclusão pendente deveria marcar o documento como editado")
	}
	itens := e.Pendentes()
	if len(itens) != 1 || !itens[0].Excluir {
		t.Fatalf("pendentes = %+v, quer uma exclusão", itens)
	}

	if !e.Desfaz() {
		t.Fatal("Desfaz recusou a exclusão pendente")
	}
	if e.Editado() || len(e.Pendentes()) != 0 {
		t.Fatalf("depois de desfazer, sobrou pendência: %+v", e.Pendentes())
	}

	if !e.Refaz() {
		t.Fatal("Refaz recusou a exclusão desfeita")
	}
	itens = e.Pendentes()
	if len(itens) != 1 || !itens[0].Excluir {
		t.Fatalf("depois de refazer, pendentes = %+v, quer a exclusão de volta", itens)
	}
}

// TestEditorSalvar_MandaPedidoDeExclusao cobre a ponta do save: a exclusão chega ao Gravador com o
// flag e a chave da anotação, e some da pendência quando gravada.
func TestEditorSalvar_MandaPedidoDeExclusao(t *testing.T) {
	e := NovoEditor()
	a := anotacaoDoArquivo()
	if err := e.Exclui(a); err != nil {
		t.Fatal(err)
	}
	g := &gravadorGravacoes{}
	res, err := e.Salvar(context.Background(), g)
	if err != nil {
		t.Fatalf("Salvar: %v", err)
	}
	if res.Gravadas != 1 || len(g.pedidos) != 1 {
		t.Fatalf("gravadas=%d pedidos=%d, quer 1 e 1", res.Gravadas, len(g.pedidos))
	}
	pedido := g.pedidos[0].Anotacao
	if !pedido.Excluir {
		t.Fatalf("pedido sem Excluir: %+v", pedido)
	}
	if pedido.Page != a.Page || pedido.Type != a.Type || len(pedido.Quads) != 1 || pedido.Quads[0] != a.Quads[0] {
		t.Fatalf("pedido com chave errada: %+v, quer a de %+v", pedido, a)
	}
	if e.Editado() {
		t.Fatal("depois de gravar a exclusão, a pendência deveria estar vazia")
	}
}

// TestEditorRemovePendente_CriacaoSaiDaLista cobre AC19.7: excluir a anotação que ainda não foi
// salva tira ela da lista de pendentes, e a exclusão de arquivo não passa por esse caminho.
func TestEditorRemovePendente_CriacaoSaiDaLista(t *testing.T) {
	e := NovoEditor()
	criada := domain.Annotation{Page: 1, Type: domain.Highlight, Quads: []domain.Quad{quadExclusao}}
	if err := e.Adiciona(criada, 1, midiaExclusao); err != nil {
		t.Fatalf("Adiciona: %v", err)
	}
	if err := e.Exclui(anotacaoDoArquivo()); err != nil {
		t.Fatal(err)
	}

	// Índice 1 é a exclusão: RemovePendente recusa, porque ela se desfaz com Desfaz.
	if err := e.RemovePendente(1); !errors.Is(err, ErrIndicePendencia) {
		t.Fatalf("RemovePendente(exclusão) = %v, quer ErrIndicePendencia", err)
	}

	if err := e.RemovePendente(0); err != nil {
		t.Fatalf("RemovePendente(criação): %v", err)
	}
	itens := e.Pendentes()
	if len(itens) != 1 || !itens[0].Excluir {
		t.Fatalf("depois de tirar a criação, pendentes = %+v, quer só a exclusão", itens)
	}
}

// TestEditorRemovePendente_IndiceForaRecusa: índice fora da lista não muda nada.
func TestEditorRemovePendente_IndiceForaRecusa(t *testing.T) {
	e := NovoEditor()
	if err := e.Exclui(anotacaoDoArquivo()); err != nil {
		t.Fatal(err)
	}
	if err := e.RemovePendente(5); !errors.Is(err, ErrIndicePendencia) {
		t.Fatalf("RemovePendente(5) = %v, quer ErrIndicePendencia", err)
	}
	if len(e.Pendentes()) != 1 {
		t.Fatal("índice inválido mexeu na pendência")
	}
}

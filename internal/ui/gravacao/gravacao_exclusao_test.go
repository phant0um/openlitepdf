package gravacao

import (
	"testing"
	"time"

	"openlitepdf/internal/domain"
)

// TestPedidoDe_ExclusaoLevaFlag: a exclusão vira o pedido do worker com Excluir marcado e a mesma chave
// (página, tipo, quads, texto) da criação. Sem o flag, o worker gravaria uma anotação nova.
func TestPedidoDe_ExclusaoLevaFlag(t *testing.T) {
	quad := domain.Quad{72, 700, 200, 700, 72, 688, 200, 688}
	a := domain.Annotation{Page: 2, Type: domain.Highlight, Quads: []domain.Quad{quad}, Excluir: true}
	req, err := pedidoDe(a, time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("pedidoDe: %v", err)
	}
	if !req.Excluir {
		t.Fatal("pedido de exclusão saiu sem Excluir")
	}
	if req.Page != 2 || req.Type != "highlight" || len(req.Quads) != 8 {
		t.Fatalf("chave errada no pedido: %+v", req)
	}
	if req.Date == "" {
		t.Fatal("pedido sem data; o normalize do worker a exige")
	}
}

// TestPedidoDe_CriacaoSemFlag: a criação continua sem Excluir, então nada muda no caminho de gravar.
func TestPedidoDe_CriacaoSemFlag(t *testing.T) {
	a := domain.Annotation{Page: 1, Type: domain.Highlight, Quads: []domain.Quad{{72, 700, 200, 700, 72, 688, 200, 688}}}
	req, err := pedidoDe(a, time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if req.Excluir {
		t.Fatal("criação saiu com Excluir marcado")
	}
}

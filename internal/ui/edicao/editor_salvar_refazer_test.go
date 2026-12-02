package edicao

import (
	"context"
	"testing"
)

// Salvar tudo zera o ramo de refazer também (AC9.1: "salvar zera a pilha"). HOW: duas anotações,
// desfaz a última (ela vai para o refazer), salva. WHY o teste exige que Refaz devolva false: o
// save gravou a anotação que sobrou, e a desfeita não pode voltar pendente para ser gravada de novo.
func TestSalvarTudoZeraRefazer(t *testing.T) {
	e := novoComDuas(t)
	if !e.Desfaz() {
		t.Fatal("Desfaz com duas pendências deveria devolver true")
	}
	g := &gravadorStub{}
	if _, err := e.Salvar(context.Background(), g); err != nil {
		t.Fatalf("Salvar: %v", err)
	}
	if len(g.pedidos) != 1 || g.pedidos[0].Anotacao.Text != "a" {
		t.Fatalf("pedidos = %+v; quer só a anotação 'a'", g.pedidos)
	}
	if e.Refaz() {
		t.Fatal("Refaz depois de salvar tudo trouxe de volta a anotação desfeita: o ramo de refazer sobreviveu ao save")
	}
	if e.Editado() {
		t.Fatal("Editado = true depois de salvar tudo e tentar refazer")
	}
}

// O contrário: save que para no meio (duplicata) deixa anotação pendente, e então o ramo de refazer
// continua valendo. WHY este teste existe junto do anterior: sem ele, zerar o refazer em todo Salvar
// passaria no teste de cima e quebraria a regra de que o refazer só morre quando nada mais é pendente.
func TestSalvarParcialMantemRefazer(t *testing.T) {
	e := novoComDuas(t)
	if !e.Desfaz() {
		t.Fatal("Desfaz com duas pendências deveria devolver true")
	}
	g := &gravadorStub{fila: []Resposta{dup}}
	if _, err := e.Salvar(context.Background(), g); err != nil {
		t.Fatalf("Salvar: %v", err)
	}
	if !e.Editado() {
		t.Fatal("a anotação parada na duplicata deveria seguir pendente")
	}
	if !e.Refaz() {
		t.Fatal("Refaz com a pendência ainda aberta deveria devolver true: o save parou no meio")
	}
	if len(e.Pendentes()) != 2 {
		t.Fatalf("pendentes = %d depois de refazer; quer 2", len(e.Pendentes()))
	}
}

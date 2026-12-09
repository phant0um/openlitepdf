package ui

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

// AC suposição 4: os botões que não cabem somem do fim, e a conta é de prefixo. WHY prefixo nos
// casos: um item que cabe sozinho depois de um que não cabe continua fora, senão a ordem do AC13.1
// quebraria com um buraco no meio.
func TestItensQueCabemSomemDoFim(t *testing.T) {
	casos := []struct {
		nome     string
		larguras []int
		max      int
		quer     int
	}{
		{"todos cabem", []int{10, 10, 10}, 30, 3},
		{"o último some quando falta espaço", []int{10, 10, 10}, 25, 2},
		{"nenhum cabe", []int{10, 10, 10}, 5, 0},
		{"sem itens", nil, 100, 0},
		{"a fronteira exata ainda cabe", []int{10, 10}, 20, 2},
		{"não pula o que não cabe para pegar um menor depois", []int{10, 50, 10}, 30, 1},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := itensQueCabem(c.larguras, c.max); got != c.quer {
				t.Fatalf("itensQueCabem(%v, %d) = %d; quer %d", c.larguras, c.max, got, c.quer)
			}
		})
	}
}

// Negativo plantado (AC suposição 4): um itensQueCabem que devolvesse sempre len(larguras) falha no
// caso "o último some", porque 30 > 25 e o terceiro botão não pode aparecer. Mutante reprovado.

// AC13.6: o clique em (x, y) da janela vira (x, y - alturaBarra) na Página. WHY testar com valores
// com fração: o desconto é só de y; um desconto que mexesse em x também apareceria aqui.
func TestPontoNaPaginaDescontaAlturaDaBarra(t *testing.T) {
	p := f32.Pt(120.5, 250)
	got := pontoNaPagina(p, 40)
	if got != f32.Pt(120.5, 210) {
		t.Fatalf("pontoNaPagina(%v, 40) = %v; quer (120.5, 210)", p, got)
	}
}

// Negativo plantado (AC13.6): sem o desconto, pontoNaPagina devolve (120.5, 250) e este teste
// reprova. É o caso que o risco do plan descreve: o clique na Página sem o desconto cai 40px abaixo.
func TestPontoNaPaginaSemBarraNaoMexe(t *testing.T) {
	p := f32.Pt(7, 9)
	if got := pontoNaPagina(p, 0); got != p {
		t.Fatalf("pontoNaPagina com altura 0 = %v; quer %v", got, p)
	}
}

// AC13.3 e AC13.8: o clique só dispara se o botão está habilitado e foi clicado. Os quatro casos
// cobrem a tabela inteira; o mutante "dispara sempre" falha em (false, true).
func TestDeveDispararSoHabilitadoEClicado(t *testing.T) {
	casos := []struct {
		habilitado, clicou, quer bool
	}{
		{true, true, true},
		{false, true, false},
		{true, false, false},
		{false, false, false},
	}
	for _, c := range casos {
		if got := deveDisparar(c.habilitado, c.clicou); got != c.quer {
			t.Fatalf("deveDisparar(%v, %v) = %v; quer %v", c.habilitado, c.clicou, got, c.quer)
		}
	}
}

// Dica da faixa (AC13.4 e AC13.7): entrar no botão põe a dica; sair do mesmo botão a apaga; sair de
// outro botão não mexe; entrar em outro troca. Negativo plantado: um proximoHover que nunca apaga
// (Leave devolve atual) reprova o caso de sair do botão.
func TestProximoHover(t *testing.T) {
	casos := []struct {
		nome  string
		atual int
		idx   int
		kind  pointer.Kind
		quer  int
	}{
		{"entrar põe o botão", -1, 2, pointer.Enter, 2},
		{"sair do mesmo botão apaga", 2, 2, pointer.Leave, -1},
		{"sair de outro botão não apaga", 2, 5, pointer.Leave, 2},
		{"entrar em outro troca o destaque", 2, 5, pointer.Enter, 5},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := proximoHover(c.atual, c.idx, c.kind); got != c.quer {
				t.Fatalf("proximoHover(%d, %d, %v) = %d; quer %d", c.atual, c.idx, c.kind, got, c.quer)
			}
		})
	}
}

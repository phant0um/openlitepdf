package domain

import (
	"math"
	"testing"
)

// pos monta uma posição válida de teste. Página e rolagem mudam por chamada para que
// dois saltos nunca comparem iguais por acidente.
func pos(page int) Position {
	return Position{Page: page, ScrollY: float64(page) * 10, Zoom: 1.0}
}

// Cenário do AC9.7(b): saltar por sumário, busca ou link empilha a posição anterior;
// voltar restaura a posição exata; avançar refaz; salto novo depois de voltar apaga o ramo.
func TestNavStackVoltaEAvancaNaOrdem(t *testing.T) {
	var ns NavStack
	p1, p2, p3 := pos(1), pos(2), pos(3)

	ns.Jump(p1) // sai da P1 para ir à P2
	ns.Jump(p2) // sai da P2 para ir à P3

	got, ok := ns.Back(p3)
	if !ok || got != p2 {
		t.Fatalf("Back(P3) = %v, %v; quer P2, true", got, ok)
	}
	got, ok = ns.Back(p2)
	if !ok || got != p1 {
		t.Fatalf("Back(P2) = %v, %v; quer P1, true", got, ok)
	}
	got, ok = ns.Forward(p1)
	if !ok || got != p2 {
		t.Fatalf("Forward(P1) = %v, %v; quer P2, true", got, ok)
	}
}

// Um salto novo depois de voltar apaga o ramo de avançar: a história alternativa
// não pode sobreviver a uma navegação diferente.
func TestNavStackJumpLimpaAvancar(t *testing.T) {
	var ns NavStack
	p1, p2, p9 := pos(1), pos(2), pos(9)

	ns.Jump(p1) // saiu da P1 para a P2
	if _, ok := ns.Back(p2); !ok {
		t.Fatal("Back deveria voltar para P1")
	}
	if !ns.CanForward() {
		t.Fatal("depois de Back, CanForward deveria ser true")
	}

	// Agora estamos na P1 e saltamos para a P9: o avançar que apontava para a P2 morre.
	ns.Jump(p1)
	if ns.CanForward() {
		t.Fatal("Jump novo deveria limpar o ramo de avançar")
	}
	if _, ok := ns.Forward(p9); ok {
		t.Fatal("Forward depois de Jump novo não pode devolver posição")
	}
}

func TestNavStackBackVaziaDevolveFalso(t *testing.T) {
	var ns NavStack
	if ns.CanBack() {
		t.Fatal("pilha nova não pode voltar")
	}
	if _, ok := ns.Back(pos(4)); ok {
		t.Fatal("Back em pilha vazia deveria devolver false")
	}
	if _, ok := ns.Forward(pos(4)); ok {
		t.Fatal("Forward em pilha vazia deveria devolver false")
	}
}

// Profundidade limitada (MaxNavDepth): sessão longa não pode crescer sem limite.
// Cento e cinquenta saltos deixam só cem voltas, e a primeira é a mais recente.
func TestNavStackLimiteDeProfundidade(t *testing.T) {
	var ns NavStack
	for i := 1; i <= 150; i++ {
		ns.Jump(pos(i))
	}

	voltas := 0
	var primeira Position
	cur := pos(999)
	for {
		p, ok := ns.Back(cur)
		if !ok {
			break
		}
		if voltas == 0 {
			primeira = p
		}
		cur = p
		voltas++
	}
	if voltas != MaxNavDepth {
		t.Fatalf("voltas = %d; quer %d", voltas, MaxNavDepth)
	}
	if primeira != pos(150) {
		t.Fatalf("primeira volta = %v; quer a mais recente, P150", primeira)
	}
}

// Posição inválida não entra na pilha: senão um Back devolveria uma posição que a
// UI não sabe restaurar.
func TestNavStackIgnoraPosicaoInvalida(t *testing.T) {
	invalidas := []Position{
		{Page: 0, ScrollY: 0, Zoom: 1},
		{Page: 1, ScrollY: 0, Zoom: math.NaN()},
		{Page: 1, ScrollY: 0, Zoom: 9},
		{Page: 1, ScrollY: -1, Zoom: 1},
	}
	for _, bad := range invalidas {
		var ns NavStack
		ns.Jump(bad)
		if ns.CanBack() {
			t.Fatalf("Jump(%v) empilhou posição inválida", bad)
		}
	}
}

func TestPositionValid(t *testing.T) {
	casos := []struct {
		nome string
		p    Position
		want bool
	}{
		{"página 1 zoom 1", Position{Page: 1, ScrollY: 0, Zoom: 1}, true},
		{"zoom na borda mínima", Position{Page: 1, ScrollY: 0, Zoom: MinZoom}, true},
		{"zoom na borda máxima", Position{Page: 1, ScrollY: 0, Zoom: MaxZoom}, true},
		{"zoom zero", Position{Page: 1, ScrollY: 0, Zoom: 0}, false},
		{"zoom abaixo do mínimo", Position{Page: 1, ScrollY: 0, Zoom: 0.05}, false},
		{"zoom acima do máximo", Position{Page: 1, ScrollY: 0, Zoom: 8.01}, false},
		{"zoom infinito", Position{Page: 1, ScrollY: 0, Zoom: math.Inf(1)}, false},
		{"página zero", Position{Page: 0, ScrollY: 0, Zoom: 1}, false},
		{"rolagem negativa", Position{Page: 1, ScrollY: -0.5, Zoom: 1}, false},
		{"rolagem NaN", Position{Page: 1, ScrollY: math.NaN(), Zoom: 1}, false},
	}
	for _, c := range casos {
		if got := c.p.Valid(); got != c.want {
			t.Errorf("%s: Valid() = %v; quer %v", c.nome, got, c.want)
		}
	}
}

package domain

import (
	"errors"
	"testing"
)

// nota monta uma anotação de teste identificada pelo texto. Texto único por anotação
// deixa o teste comparar a ordem da pilha sem depender de índice.
func nota(texto string) Annotation {
	return Annotation{Page: 1, Type: Note, Text: texto}
}

// textos extrai o texto de cada item, na ordem da pilha. Comparar uma lista de strings
// mostra a ordem de forma legível quando o teste falha.
func textos(items []Annotation) []string {
	out := make([]string, 0, len(items))
	for _, a := range items {
		out = append(out, a.Text)
	}
	return out
}

func igual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Cenário literal do AC9.1: três anotações, desfazer duas, refazer uma. Sobram duas,
// na ordem em que foram criadas.
func TestEditStackCenarioAC91(t *testing.T) {
	var s EditStack
	for _, txt := range []string{"a", "b", "c"} {
		if err := s.Push(nota(txt)); err != nil {
			t.Fatalf("Push(%q): %v", txt, err)
		}
	}
	// Duas chamadas separadas: um `||` com a mesma chamada dos dois lados é o que o
	// staticcheck (SA4000) acusa, e além disso a falha ficaria sem dizer qual Undo falhou.
	if !s.Undo() {
		t.Fatal("primeiro Undo com três itens deveria devolver true")
	}
	if !s.Undo() {
		t.Fatal("segundo Undo com dois itens deveria devolver true")
	}
	if !s.Redo() {
		t.Fatal("Redo com itens desfeitos deveria devolver true")
	}
	got := textos(s.Items())
	if !igual(got, []string{"a", "b"}) {
		t.Fatalf("Items() = %v; quer [a b] na ordem de criação", got)
	}
}

// Edição nova depois de desfazer apaga o ramo de refazer: a história desfeita deixa
// de existir a partir do momento em que a pessoa escreve algo diferente.
func TestEditStackPushApagaRamoDeRefazer(t *testing.T) {
	var s EditStack
	_ = s.Push(nota("a"))
	_ = s.Push(nota("b"))
	if !s.Undo() {
		t.Fatal("Undo deveria desfazer b")
	}
	if err := s.Push(nota("c")); err != nil {
		t.Fatalf("Push(c): %v", err)
	}
	if s.Redo() {
		t.Fatal("Redo depois de Push novo deveria devolver false: o ramo de refazer morre")
	}
	got := textos(s.Items())
	if !igual(got, []string{"a", "c"}) {
		t.Fatalf("Items() = %v; quer [a c]", got)
	}
}

// Salvar zera a pilha. O WHY fica no código de Saved; aqui o teste só exige o efeito:
// nada pendente, nada para desfazer, nada para refazer.
func TestEditStackSavedZera(t *testing.T) {
	var s EditStack
	_ = s.Push(nota("a"))
	_ = s.Push(nota("b"))
	s.Saved()
	if got := s.Items(); len(got) != 0 {
		t.Fatalf("Items() depois de Saved = %v; quer vazio", textos(got))
	}
	if s.Dirty() {
		t.Fatal("Dirty() depois de Saved deveria ser false")
	}
	if s.Undo() {
		t.Fatal("Undo depois de Saved deveria devolver false: o save não é desfeito")
	}
	if s.Redo() {
		t.Fatal("Redo depois de Saved deveria devolver false")
	}
}

func TestEditStackVaziaDevolveFalso(t *testing.T) {
	var s EditStack
	if s.Undo() {
		t.Fatal("Undo em pilha vazia deveria devolver false")
	}
	if s.Redo() {
		t.Fatal("Redo em pilha vazia deveria devolver false")
	}
	if s.Dirty() {
		t.Fatal("pilha vazia não pode estar suja")
	}
}

// Dirty segue o que há para gravar: depois de Push é true, e desfazer tudo volta a false,
// porque não sobra nada pendente para salvar.
func TestEditStackDirtyAcompanhaPendentes(t *testing.T) {
	var s EditStack
	_ = s.Push(nota("a"))
	if !s.Dirty() {
		t.Fatal("Dirty() depois de Push deveria ser true")
	}
	s.Undo()
	if s.Dirty() {
		t.Fatal("Dirty() depois de desfazer o único item deveria ser false")
	}
}

// Teto: o item MaxEditDepth+1 é recusado com o erro sentinela, e a pilha não muda.
func TestEditStackTeto(t *testing.T) {
	if MaxEditDepth != 1000 {
		t.Fatalf("MaxEditDepth = %d; quer 1000 (decisão do T014)", MaxEditDepth)
	}
	var s EditStack
	for i := 0; i < MaxEditDepth; i++ {
		if err := s.Push(nota("x")); err != nil {
			t.Fatalf("Push %d dentro do teto falhou: %v", i, err)
		}
	}
	err := s.Push(nota("estouro"))
	if !errors.Is(err, ErrEditStackFull) {
		t.Fatalf("Push além do teto = %v; quer ErrEditStackFull", err)
	}
	if n := len(s.Items()); n != MaxEditDepth {
		t.Fatalf("len(Items()) = %d depois do estouro; quer %d (a pilha não muda)", n, MaxEditDepth)
	}
}

// Items devolve cópia: mutar o slice devolvido, e também os quads, não altera a pilha.
// Os quads precisam de cópia própria porque o slice compartilharia o array de números.
func TestEditStackItemsEhCopia(t *testing.T) {
	var s EditStack
	a := Annotation{Page: 1, Type: Highlight, Quads: []Quad{{1, 2, 3, 4, 5, 6, 7, 8}}}
	_ = s.Push(a)

	// A guarda de tamanho vem antes de indexar: sem ela, uma pilha que perdeu o item daria
	// pânico em vez de falha de asserção, e o diagnóstico ficaria pior.
	got := s.Items()
	if len(got) != 1 {
		t.Fatalf("Items() = %d itens; quer 1", len(got))
	}
	got[0].Text = "mutado"
	got[0].Quads[0][0] = 999

	again := s.Items()
	if len(again) != 1 {
		t.Fatalf("Items() depois de mutar = %d itens; quer 1", len(again))
	}
	if again[0].Text == "mutado" {
		t.Fatal("mutar o slice devolvido alterou a pilha (Text)")
	}
	if again[0].Quads[0][0] == 999 {
		t.Fatal("mutar os quads devolvidos alterou a pilha: Items não copiou os quads")
	}
}

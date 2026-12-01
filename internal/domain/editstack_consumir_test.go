package domain

import "testing"

// Consumir devolve a mais antiga e a tira da pendência, mantendo a ordem das outras.
func TestConsumirDevolveMaisAntiga(t *testing.T) {
	var s EditStack
	for _, txt := range []string{"a", "b", "c"} {
		if err := s.Push(Annotation{Page: 1, Type: Note, Text: txt}); err != nil {
			t.Fatalf("Push: %v", err)
		}
	}
	got, ok := s.Consumir()
	if !ok || got.Text != "a" {
		t.Fatalf("Consumir = %q, %v; quer \"a\", true", got.Text, ok)
	}
	items := s.Items()
	if len(items) != 2 || items[0].Text != "b" || items[1].Text != "c" {
		t.Fatalf("pendentes depois de Consumir = %v; quer [b c]", items)
	}
}

// Negativo: consumir pilha vazia devolve false e não mexe em nada.
func TestConsumirVaziaNaoMexe(t *testing.T) {
	var s EditStack
	if _, ok := s.Consumir(); ok {
		t.Fatal("Consumir em pilha vazia devolveu ok = true")
	}
	if s.Dirty() {
		t.Fatal("pilha ficou suja depois de Consumir vazio")
	}
}

// Consumir não toca o ramo de refazer: gravar não é desfazer. Um Redo depois de Consumir
// ainda refaz a anotação desfeita antes, como antes do save.
func TestConsumirPreservaRefazer(t *testing.T) {
	var s EditStack
	_ = s.Push(Annotation{Page: 1, Type: Note, Text: "a"})
	_ = s.Push(Annotation{Page: 1, Type: Note, Text: "b"})
	s.Undo() // "b" vai para o refazer
	s.Consumir()
	if !s.Redo() {
		t.Fatal("Redo recusado depois de Consumir: Consumir apagou o ramo de refazer")
	}
	items := s.Items()
	if len(items) != 1 || items[0].Text != "b" {
		t.Fatalf("depois de Redo = %v; quer [b]", items)
	}
}

// Descarta zera pendência e refazer, e Dirty volta a falso.
func TestDescartaZeraTudo(t *testing.T) {
	var s EditStack
	_ = s.Push(Annotation{Page: 1, Type: Note, Text: "a"})
	_ = s.Push(Annotation{Page: 1, Type: Note, Text: "b"})
	s.Undo()
	s.Descarta()
	if s.Dirty() {
		t.Fatal("Dirty = true depois de Descarta")
	}
	if s.Redo() {
		t.Fatal("Redo devolveu true depois de Descarta: o ramo de refazer sobreviveu")
	}
}

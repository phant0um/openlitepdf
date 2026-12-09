package domain

import "testing"

// AC10.6: Cmd+Shift+C é a citação e Cmd+C continua sendo a cópia da Seleção. O par existe
// porque as duas teclas diferem só pelo Shift; o teste prova que a diferença chega ao keymap.

// TestCmdShiftCDisparaCitacao: a tecla com Shift resolve para ActCopyCitation no documento.
func TestCmdShiftCDisparaCitacao(t *testing.T) {
	m := mustKeymap(t)
	got, ok := m.Resolve(Key{Mods: ModCmd | ModShift, Name: "C"}, FocusDocument)
	if !ok || got != ActCopyCitation {
		t.Fatalf("Cmd+Shift+C = (%v, %v); quer (ActCopyCitation, true)", got, ok)
	}
}

// TestCmdCContinuaCopia: sem Shift, a tecla segue sendo ActCopy (AC9.8).
func TestCmdCContinuaCopia(t *testing.T) {
	m := mustKeymap(t)
	got, ok := m.Resolve(Key{Mods: ModCmd, Name: "C"}, FocusDocument)
	if !ok || got != ActCopy {
		t.Fatalf("Cmd+C = (%v, %v); quer (ActCopy, true)", got, ok)
	}
}

// TestCmdShiftCNoCampoNaoChegaAoApp: com o campo de busca focado, Cmd+Shift+C é do campo; a marca
// DocumentOnly garante isso.
func TestCmdShiftCNoCampoNaoChegaAoApp(t *testing.T) {
	m := mustKeymap(t)
	if act, ok := m.Resolve(Key{Mods: ModCmd | ModShift, Name: "C"}, FocusTextField); ok {
		t.Fatalf("Cmd+Shift+C com campo focado foi para o app como %v; quer false", act)
	}
}

// TestCitacaoSemShiftColideComCopiar é o negativo plantado do mutante "atalho sem Shift colide com
// Cmd+C": a ação com Cmd+C puro tem de ser reprovada pelo validador como tecla duplicada (ErrKeymap).
func TestCitacaoSemShiftColideComCopiar(t *testing.T) {
	bs := DefaultKeymap()
	i := indiceDe(bs, ActCopyCitation)
	if i < 0 {
		t.Fatal("ActCopyCitation sem binding no default")
	}
	bs[i].Primary = Key{Mods: ModCmd, Name: "C"}
	if err := ValidateKeymap(bs); err == nil {
		t.Fatal("ValidateKeymap aceitou Cmd+C duplicado; o gate não reprovou a colisão")
	}
}

package ui

import (
	"testing"

	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/op"

	"openlitepdf/internal/domain"
)

// Setas, Home, End, PageUp, PageDown e Escape chegam do Gio com nomes-símbolo ("→", "⇟", "⎋"), mas o
// keymap do domínio usa nomes de palavra ("Right", "PageDown", "Escape"). WHY pelo roteador real: o
// defeito ficava entre o Gio e o keymap, e só a tecla passando pelo input.Router mostra a tradução.
func TestTeclaEspecialDoGioChegaAoKeymap(t *testing.T) {
	km, err := domain.NewKeymap(domain.DefaultKeymap())
	if err != nil {
		t.Fatal(err)
	}
	e := &estado{km: km}
	var got []domain.Action
	e.disparaTeste = func(a domain.Action) { got = append(got, a) }

	var r input.Router
	quadro := func() {
		var ops op.Ops
		event.Op(&ops, &e.raiz)
		src := r.Source()
		e.aplicaFocoJanela(src, false, false)
		e.tratarTeclas(src, domain.FocusDocument)
		r.Frame(&ops)
	}
	quadro()
	quadro()

	casos := []struct {
		nome key.Name
		mods key.Modifiers
		quer domain.Action
	}{
		{key.NameRightArrow, 0, domain.ActNextPage},
		{key.NameLeftArrow, 0, domain.ActPrevPage},
		{key.NamePageDown, 0, domain.ActNextPage},
		{key.NamePageUp, 0, domain.ActPrevPage},
		{key.NameUpArrow, 0, domain.ActScrollUp},
		{key.NameDownArrow, 0, domain.ActScrollDown},
		{key.NameHome, 0, domain.ActHome},
		{key.NameEnd, 0, domain.ActEnd},
		{key.NameUpArrow, key.ModShortcut, domain.ActHome},
		{key.NameDownArrow, key.ModShortcut, domain.ActEnd},
		{key.NameEscape, 0, domain.ActCancelSelection},
	}
	for _, c := range casos {
		got = nil
		r.Queue(key.Event{Name: c.nome, Modifiers: c.mods, State: key.Press})
		quadro()
		if len(got) != 1 || got[0] != c.quer {
			t.Errorf("tecla %q mods %v: ações %v, quer [%v]", c.nome, c.mods, got, c.quer)
		}
	}
}

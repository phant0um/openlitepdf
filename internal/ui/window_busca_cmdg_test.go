package ui

import (
	"testing"

	"gioui.org/io/key"
)

// Com o campo de busca focado, Cmd+G avança e Cmd+Shift+G volta; G sem Cmd e o soltar da tecla
// não navegam (senão digitar "g" no campo pularia de ocorrência).
func TestNavegacaoDoCampo(t *testing.T) {
	casos := []struct {
		ev          key.Event
		proxima, ok bool
	}{
		{key.Event{Name: "G", Modifiers: key.ModShortcut, State: key.Press}, true, true},
		{key.Event{Name: "G", Modifiers: key.ModShortcut | key.ModShift, State: key.Press}, false, true},
		{key.Event{Name: "G", State: key.Press}, false, false},
		{key.Event{Name: "G", Modifiers: key.ModShortcut, State: key.Release}, false, false},
		{key.Event{Name: "F", Modifiers: key.ModShortcut, State: key.Press}, false, false},
	}
	for _, c := range casos {
		p, ok := navegacaoDoCampo(c.ev)
		if p != c.proxima || ok != c.ok {
			t.Errorf("%v: (%v, %v), quer (%v, %v)", c.ev, p, ok, c.proxima, c.ok)
		}
	}
}

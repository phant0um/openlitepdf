package ui

import (
	"testing"

	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/op"

	"openlitepdf/internal/domain"
)

// Tecla sem Cmd (Backspace, Delete, H) precisa chegar ao keymap pelo roteador real do Gio.
// WHY o roteador real e não uma chamada direta ao Resolve: o defeito estava no roteador. O Gio tira
// o foco, a cada quadro, de quem não registra key.FocusFilter; sem foco, o filtro da janela não casa
// e a tecla some. Atalho com Cmd não pegava o defeito porque vai pelo menu nativo, fora do Gio.
func TestTeclaSemCmdChegaAoKeymap(t *testing.T) {
	km, err := domain.NewKeymap(domain.DefaultKeymap())
	if err != nil {
		t.Fatal(err)
	}
	e := &estado{km: km}
	var got []domain.Action
	e.disparaTeste = func(a domain.Action) { got = append(got, a) }

	var r input.Router
	// quadro repete a ordem do layout: tag da janela, pedido de foco, depois a leitura das teclas.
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
		quer domain.Action
	}{
		{key.NameDeleteBackward, domain.ActDeleteAnnot},
		{key.NameDeleteForward, domain.ActDeleteAnnot},
		{"H", domain.ActHighlight},
	}
	for _, c := range casos {
		got = nil
		r.Queue(key.Event{Name: c.nome, State: key.Press})
		quadro()
		if len(got) != 1 || got[0] != c.quer {
			t.Errorf("tecla %q: ações %v, quer [%v]", c.nome, got, c.quer)
		}
	}
}

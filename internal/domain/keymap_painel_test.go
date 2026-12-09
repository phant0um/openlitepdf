package domain

import "testing"

// TestTogglePanelResolveCmdOptionA (AC18.1): Cmd+Option+A dispara o painel com foco no documento e com
// foco no campo de busca. Sem DocumentOnly a tecla vale nos dois, porque o painel não é edição de texto.
func TestTogglePanelResolveCmdOptionA(t *testing.T) {
	m := mustKeymap(t)
	k := Key{Mods: ModCmd | ModAlt, Name: "A"}
	for _, f := range []Focus{FocusDocument, FocusTextField} {
		got, ok := m.Resolve(k, f)
		if !ok || got != ActTogglePanel {
			t.Fatalf("Resolve(Cmd+Alt+A, foco %v) = (%v, %v); quer (ActTogglePanel, true)", f, got, ok)
		}
	}
}

// TestTogglePanelNomeEAtalhoDeMenu: o nome estável e a string do atalho são contrato. A string sai
// "Cmd+Alt+A", porque o ModAlt é o Option do macOS e String() o chama de Alt.
func TestTogglePanelNomeEAtalhoDeMenu(t *testing.T) {
	if got := ActTogglePanel.String(); got != "toggle_panel" {
		t.Fatalf("ActTogglePanel.String() = %q; quer %q", got, "toggle_panel")
	}
	if got := (Key{Mods: ModCmd | ModAlt, Name: "A"}).String(); got != "Cmd+Alt+A" {
		t.Fatalf("atalho do painel = %q; quer %q", got, "Cmd+Alt+A")
	}
}

// TestTogglePanelNaoColideComOutraTecla: a combinação aparece uma vez no default, contando primária e
// alias. WHY contar à mão e não confiar só no ValidateKeymap: é a verificação independente do
// TestNenhumaTeclaDuplicadaNoDefault, só que para esta tecla.
func TestTogglePanelNaoColideComOutraTecla(t *testing.T) {
	bs := DefaultKeymap()
	n := 0
	for _, b := range bs {
		if b.Primary == (Key{Mods: ModCmd | ModAlt, Name: "A"}) {
			n++
		}
		for _, a := range b.Aliases {
			if a == (Key{Mods: ModCmd | ModAlt, Name: "A"}) {
				n++
			}
		}
	}
	if n != 1 {
		t.Fatalf("Cmd+Alt+A aparece %d vezes no keymap; quer 1", n)
	}
}

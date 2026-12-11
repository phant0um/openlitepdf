package domain

import "testing"

// TestToggleSearchPanelResolveCmdShiftF (AC23.1): Cmd+Shift+F alterna o painel de busca com foco no
// documento e com foco no campo. WHY nos dois focos: quem está digitando no campo precisa fechar o
// painel pelo mesmo atalho que abriu; com DocumentOnly a tecla iria para o campo e nada aconteceria.
func TestToggleSearchPanelResolveCmdShiftF(t *testing.T) {
	m := mustKeymap(t)
	k := Key{Mods: ModCmd | ModShift, Name: "F"}
	for _, f := range []Focus{FocusDocument, FocusTextField} {
		got, ok := m.Resolve(k, f)
		if !ok || got != ActToggleSearchPanel {
			t.Fatalf("Resolve(Cmd+Shift+F, foco %v) = (%v, %v); quer (ActToggleSearchPanel, true)", f, got, ok)
		}
	}
}

// TestToggleSearchPanelNome: o nome estável é contrato (aparece em log e em erro de keymap).
func TestToggleSearchPanelNome(t *testing.T) {
	if got := ActToggleSearchPanel.String(); got != "toggle_search_panel" {
		t.Fatalf("ActToggleSearchPanel.String() = %q; quer %q", got, "toggle_search_panel")
	}
}

// TestToggleSearchPanelNaoColide: Cmd+Shift+F aparece uma vez no default, contando primária e alias.
// Negativo plantado: repetir a tecla em outro binding reprova aqui e no ValidateKeymap.
func TestToggleSearchPanelNaoColide(t *testing.T) {
	k := Key{Mods: ModCmd | ModShift, Name: "F"}
	n := 0
	for _, b := range DefaultKeymap() {
		if b.Primary == k {
			n++
		}
		for _, a := range b.Aliases {
			if a == k {
				n++
			}
		}
	}
	if n != 1 {
		t.Fatalf("Cmd+Shift+F aparece %d vezes no keymap; quer 1", n)
	}
}

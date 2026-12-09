package domain

import "testing"

// TestNomeSubtipoPainelSemEscapeMarkdown: o painel mostra o nome em português dos tipos conhecidos e o
// subtipo cru, sem barra de escape do Markdown, para os outros. Negativo plantado: NomeSubtipo igual a
// tipoExport reprova no caso com sublinhado.
func TestNomeSubtipoPainelSemEscapeMarkdown(t *testing.T) {
	casos := map[string]string{"Highlight": "Realce", "Underline": "Sublinhado", "Text": "Nota", "Ink_Mark": "Ink_Mark"}
	for in, want := range casos {
		if got := NomeSubtipo(in); got != want {
			t.Errorf("NomeSubtipo(%q) = %q; quer %q", in, got, want)
		}
	}
}

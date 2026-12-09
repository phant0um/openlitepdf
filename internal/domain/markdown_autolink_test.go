package domain

import (
	"strings"
	"testing"
)

// TestEscapaMarkdownQuebraAutolink confere que URL e campo Dataview saem sem o gatilho cru.
// WHY: o GFM e o Obsidian transformam "https://..." e "www.x.y" em link clicável, e "a:: b" vira
// campo inline. A barra antes do ":" ou do "." é escape válido do CommonMark: o texto lido é o
// mesmo, mas o parser deixa de reconhecer o gatilho.
func TestEscapaMarkdownQuebraAutolink(t *testing.T) {
	casos := []struct{ nome, entrada string }{
		{"https", "https://x.y"},
		{"http no meio", "veja http://x.y/caminho"},
		{"www", "www.x.y"},
		{"campo dataview", "a:: b"},
		{"dois pontos seguidos", "a::: b"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got := EscapaMarkdown(c.entrada)
			// "\://" é o escape; um "://" que sobra fora dele é o gatilho cru.
			if semEscape := strings.ReplaceAll(got, `\://`, ""); strings.Contains(semEscape, "://") {
				t.Errorf("EscapaMarkdown(%q) = %q: '://' cru", c.entrada, got)
			}
			if strings.Contains(got, "www.") {
				t.Errorf("EscapaMarkdown(%q) = %q: 'www.' cru", c.entrada, got)
			}
			if strings.Contains(got, "::") {
				t.Errorf("EscapaMarkdown(%q) = %q: '::' cru", c.entrada, got)
			}
		})
	}
}

// TestEscapaMarkdownAutolinkExato fixa a forma do escape. WHY exato: a regra quebra o gatilho do
// mesmo jeito se a barra estiver em outro lugar, mas só esta forma é a que o Obsidian lê sem
// ruído na tela.
func TestEscapaMarkdownAutolinkExato(t *testing.T) {
	casos := []struct{ entrada, saida string }{
		{"https://x.y", `https\://x.y`},
		{"www.x.y", `www\.x.y`},
		{"a:: b", `a:\: b`},
	}
	for _, c := range casos {
		if got := EscapaMarkdown(c.entrada); got != c.saida {
			t.Errorf("EscapaMarkdown(%q) = %q; quer %q", c.entrada, got, c.saida)
		}
	}
}

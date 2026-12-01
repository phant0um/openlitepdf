package edicao

import (
	"testing"

	"openlitepdf/internal/domain"
)

// TestGestoDe fixa o gesto de cada ferramenta. Um mapa trocado (Highlight virar Nota, por exemplo)
// passa a falhar aqui antes de chegar ao usuário.
func TestGestoDe(t *testing.T) {
	casos := []struct {
		f    Ferramenta
		want Gesto
	}{
		{FerramentaSelecao, GestoSelecao},
		{FerramentaHighlight, GestoMarca},
		{FerramentaUnderline, GestoMarca},
		{FerramentaNota, GestoNota},
		{Ferramenta(0), GestoNenhum},
		{Ferramenta(99), GestoNenhum},
	}
	for _, c := range casos {
		if got := GestoDe(c.f); got != c.want {
			t.Errorf("GestoDe(%d) = %d, quer %d", c.f, got, c.want)
		}
	}
}

// TestTipoMarca prova que Highlight e Underline viram o próprio tipo, e que as outras ferramentas
// não marcam nada.
func TestTipoMarca(t *testing.T) {
	if tipo, ok := TipoMarca(FerramentaHighlight); !ok || tipo != domain.Highlight {
		t.Errorf("Highlight: tipo %v ok %v", tipo, ok)
	}
	if tipo, ok := TipoMarca(FerramentaUnderline); !ok || tipo != domain.Underline {
		t.Errorf("Underline: tipo %v ok %v", tipo, ok)
	}
	for _, f := range []Ferramenta{FerramentaSelecao, FerramentaNota, Ferramenta(0)} {
		if _, ok := TipoMarca(f); ok {
			t.Errorf("ferramenta %d não deveria marcar", f)
		}
	}
}

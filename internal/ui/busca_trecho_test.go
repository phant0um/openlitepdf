package ui

import (
	"testing"

	"openlitepdf/internal/engine"
)

// TestOcorrenciasDeCopiaTrecho prova que o trecho do motor chega à busca da tela (AC20.1). Negativo
// plantado: copiar só Page e Rects deixa o Termo vazio e reprova.
func TestOcorrenciasDeCopiaTrecho(t *testing.T) {
	got := ocorrenciasDe([]engine.SearchHit{{Page: 3, Antes: "a ", Termo: "Alvo", Depois: " d"}})
	if len(got) != 1 || got[0].Pagina != 3 || got[0].Antes != "a " || got[0].Termo != "Alvo" || got[0].Depois != " d" {
		t.Fatalf("ocorrências = %+v", got)
	}
}

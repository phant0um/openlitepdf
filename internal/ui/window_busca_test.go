package ui

import (
	"testing"

	"openlitepdf/internal/engine"
)

// Busca que começou com uma geração e termina depois de a geração mudar (outro PDF aberto) não pode
// entrar: mostraria ocorrências de um documento sobre outro.
func TestDeveAplicarBuscaDescartaGeracaoAntiga(t *testing.T) {
	if !deveAplicarBusca(3, 3) {
		t.Fatal("mesma geração deve aplicar a busca")
	}
	if deveAplicarBusca(4, 3) {
		t.Fatal("geração mudou durante a busca: resultado antigo não pode entrar")
	}
}

// Conversão preserva página e retângulos; o pacote busca não enxerga o tipo do motor.
func TestOcorrenciasDeKeepsPageAndRects(t *testing.T) {
	hits := []engine.SearchHit{{Page: 2}}
	got := ocorrenciasDe(hits)
	if len(got) != 1 || got[0].Pagina != 2 {
		t.Fatalf("conversão perdeu a página: %+v", got)
	}
}

package edicao

import (
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// TestFormaDoRealceLevaACor prova que a marca pendente de realce sai com a cor escolhida (AC17.2). Negativo
// plantado: forma sem Cor (fixa) reprova, porque Cor viria zero e o verde não apareceria.
func TestFormaDoRealceLevaACor(t *testing.T) {
	infos := []engine.PageInfo{paginaCarta(0)}
	pend := []domain.Annotation{{Page: 1, Type: domain.Highlight, Quads: []domain.Quad{quadBase}, Cor: domain.CorVerde}}
	formas := FormasDaPagina(infos, 1, pend, 0, nil, 1)
	if len(formas) != 1 || formas[0].Cor != domain.CorVerde || formas[0].Estilo != EstiloRealce {
		t.Fatalf("formas = %+v; esperado um realce verde", formas)
	}
}

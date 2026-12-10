package anotacoes

import (
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// semLeitura é a leitura de texto que devolve vazio: o teste do painel não precisa de texto sob a marca.
func semLeitura(int, []domain.Quad) (string, error) { return "", nil }

// TestMontaEscondeExclusaoPendente: a gravada com exclusão na fila some do painel (AC19.3), e a própria
// pendência de exclusão não vira linha nova. Sem a exclusão na fila a linha continua (AC19.4).
func TestMontaEscondeExclusaoPendente(t *testing.T) {
	q := domain.Quad{10, 20, 50, 20, 10, 10, 50, 10}
	doc := []engine.AnnotInfo{
		{Page: 1, AnnotsIndex: 0, Subtype: "Highlight", Quads: []domain.Quad{q}},
		{Page: 1, AnnotsIndex: 1, Subtype: "Text", Rect: domain.Rect{X0: 100, Y0: 100, X1: 110, Y1: 110}},
	}
	excl := []domain.Annotation{{Page: 1, Type: domain.Highlight, Quads: []domain.Quad{q}, Excluir: true}}
	rows, _ := Monta(doc, excl, nil, semLeitura)
	if len(rows) != 1 || rows[0].Subtype != "Text" {
		t.Fatalf("com exclusão na fila: quer só a nota, veio %d linhas: %+v", len(rows), rows)
	}
	rows, _ = Monta(doc, nil, nil, semLeitura)
	if len(rows) != 2 {
		t.Fatalf("sem exclusão: quer 2 linhas, veio %d", len(rows))
	}
}

package ui

import (
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// Marca de outro app que o worker não conseguiria excluir não pode ser selecionável: o save falharia.
func TestAcertoGravadoSoSelecionaExcluivel(t *testing.T) {
	q := domain.Quad{10, 20, 50, 20, 10, 10, 50, 10}
	realce := engine.AnnotInfo{Page: 1, Subtype: "Highlight", Quads: []domain.Quad{q}, Rect: domain.Rect{X0: 10, Y0: 10, X1: 50, Y1: 20}}
	if acertoGravado([]engine.AnnotInfo{realce}, 1, domain.Point{X: 30, Y: 15}) == nil {
		t.Fatal("realce sem texto deveria ser selecionável")
	}
	comTexto := realce
	comTexto.Contents = "comentário de outro app"
	if acertoGravado([]engine.AnnotInfo{comTexto}, 1, domain.Point{X: 30, Y: 15}) != nil {
		t.Error("realce com /Contents não é excluível pelo worker e não deveria ser selecionável")
	}

	padrao := domain.Rect{X0: 100, Y0: 200 - domain.NoteSize, X1: 100 + domain.NoteSize, Y1: 200}
	nota := engine.AnnotInfo{Page: 1, Subtype: "Text", Rect: padrao, Contents: "nota"}
	dentro := domain.Point{X: 100 + domain.NoteSize/2, Y: 200 - domain.NoteSize/2}
	if acertoGravado([]engine.AnnotInfo{nota}, 1, dentro) == nil {
		t.Fatal("nota de tamanho padrão deveria ser selecionável")
	}
	grande := nota
	grande.Rect.X1 = 100 + 3*domain.NoteSize
	if acertoGravado([]engine.AnnotInfo{grande}, 1, dentro) != nil {
		t.Error("nota de tamanho fora do padrão não casa a chave no worker e não deveria ser selecionável")
	}
	vazia := nota
	vazia.Contents = ""
	if acertoGravado([]engine.AnnotInfo{vazia}, 1, dentro) != nil {
		t.Error("nota sem texto é recusada pelo worker e não deveria ser selecionável")
	}
}

func TestExclusaoPendente(t *testing.T) {
	q := []domain.Quad{{10, 20, 50, 20, 10, 10, 50, 10}}
	a := domain.Annotation{Page: 1, Type: domain.Highlight, Quads: q}
	chave := domain.Canonical(domain.AnnotKeyFields(1, domain.Highlight, q, ""))
	if exclusaoPendente([]domain.Annotation{a}, chave) {
		t.Error("criação pendente não é exclusão")
	}
	a.Excluir = true
	if !exclusaoPendente([]domain.Annotation{a}, chave) {
		t.Error("exclusão pendente não reconhecida")
	}
}

package engine

import (
	"testing"

	"openlitepdf/internal/domain"
)

// quadRef é o realce de referência (mesma região dos testes de integração do adapter).
var quadRef = domain.Quad{72, 700, 200, 700, 72, 688, 200, 688}

// TestCasaChaveRealce prova que a chave montada pelo pedido de exclusão casa com a anotação lida
// do arquivo, e que página, subtipo e geometria diferentes não casam. WHY negativos junto: um
// CasaChave que casasse tudo esconderia marcas que o usuário não pediu para esconder.
func TestCasaChaveRealce(t *testing.T) {
	lida := AnnotInfo{Page: 1, Subtype: "Highlight", Quads: []domain.Quad{quadRef}}
	chave := domain.AnnotKeyFields(1, domain.Highlight, []domain.Quad{quadRef}, "")

	if !CasaChave(lida, []domain.KeyFields{chave}) {
		t.Fatal("realce gravado não casou com a própria chave")
	}
	outraPagina := domain.AnnotKeyFields(2, domain.Highlight, []domain.Quad{quadRef}, "")
	if CasaChave(lida, []domain.KeyFields{outraPagina}) {
		t.Fatal("casou com chave de outra página")
	}
	outraGeom := domain.Quad{72, 700, 201, 700, 72, 688, 200, 688}
	if CasaChave(lida, []domain.KeyFields{domain.AnnotKeyFields(1, domain.Highlight, []domain.Quad{outraGeom}, "")}) {
		t.Fatal("casou com geometria fora da tolerância de 0,01 pt")
	}
	if CasaChave(lida, nil) {
		t.Fatal("lista vazia de chaves casou alguma coisa")
	}
}

// TestCasaChaveNota cobre a nota: o pedido monta o Rect com NoteRect do primeiro quad, e o arquivo
// guarda esse mesmo retângulo. A chave tem de casar com ele.
func TestCasaChaveNota(t *testing.T) {
	r := domain.NoteRect(quadRef)
	lida := AnnotInfo{Page: 1, Subtype: "Text", Contents: "oi", Rect: domain.Rect{X0: r[0], Y0: r[1], X1: r[2], Y1: r[3]}}
	chave := domain.AnnotKeyFields(1, domain.Note, []domain.Quad{quadRef}, "oi")
	if !CasaChave(lida, []domain.KeyFields{chave}) {
		t.Fatal("nota gravada não casou com a própria chave")
	}
	if CasaChave(lida, []domain.KeyFields{domain.AnnotKeyFields(1, domain.Note, []domain.Quad{quadRef}, "outro")}) {
		t.Fatal("casou com nota de texto diferente")
	}
}

// TestCasaChaveSubtipoEstranho confirma que anotação que não é do app (ex.: Square) nunca casa,
// mesmo com a mesma página. WHY: a exclusão do worker também pula esses subtipos.
func TestCasaChaveSubtipoEstranho(t *testing.T) {
	lida := AnnotInfo{Page: 1, Subtype: "Square", Quads: []domain.Quad{quadRef}}
	chave := domain.AnnotKeyFields(1, domain.Highlight, []domain.Quad{quadRef}, "")
	if CasaChave(lida, []domain.KeyFields{chave}) {
		t.Fatal("Square casou com chave de realce")
	}
}

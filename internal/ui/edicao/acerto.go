package edicao

import "openlitepdf/internal/domain"

// CaixaDoQuad devolve a caixa alinhada aos eixos que cobre o quad, em pt do PDF. WHY caixa e não o
// polígono exato: o quad de uma marcação é um retângulo (ou quase), e o clique precisa só dizer
// "caiu na marca"; a folga de uma caixa é invisível para quem clica.
func CaixaDoQuad(q domain.Quad) domain.Rect {
	r := domain.Rect{X0: q[0], Y0: q[1], X1: q[0], Y1: q[1]}
	for i := 2; i < 8; i += 2 {
		r.X0 = min(r.X0, q[i])
		r.X1 = max(r.X1, q[i])
		r.Y0 = min(r.Y0, q[i+1])
		r.Y1 = max(r.Y1, q[i+1])
	}
	return r
}

// DentroDeQuads diz se o ponto p (em pt do PDF) cai numa das caixas dos quads. WHY uma função pura:
// a regra "clique sobre a marca" (AC19.2) é decidida aqui e testada sem Gio nem motor. Quads vazios
// nunca acertam, então uma anotação sem geometria não fica selecionável por engano.
func DentroDeQuads(qs []domain.Quad, p domain.Point) bool {
	for _, q := range qs {
		r := CaixaDoQuad(q)
		if p.X >= r.X0 && p.X <= r.X1 && p.Y >= r.Y0 && p.Y <= r.Y1 {
			return true
		}
	}
	return false
}

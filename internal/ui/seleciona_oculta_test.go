package ui

import (
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// Achado T407-4: acertoGravado escolhia a última marca que casa com o clique, sem olhar se ela é
// visível. Uma marca oculta (Hidden) por cima de uma visível ganhava a seleção, e a pessoa selecionava
// algo que não aparece na tela. O fix pula anotação não visível antes de testar o ponto.

// TestAcertoGravadoIgnoraOcultaSobreposta: a visível vem primeiro e a oculta por último, sobre o mesmo
// lugar. Sem o fix a oculta (a última) vence e o teste falha; com o fix a visível é a selecionada.
func TestAcertoGravadoIgnoraOcultaSobreposta(t *testing.T) {
	// WHY geometrias diferentes com sobreposição em x 20..50: a chave (Canonical) tem de diferir, senão
	// o teste compara a mesma marca e não distingue qual foi selecionada.
	// WHY CA 1 e Rect com área: Visible() exige opacidade e área, senão a visível também seria invisível
	// e o teste passaria sem provar nada.
	visivel := engine.AnnotInfo{Page: 1, Subtype: "Highlight", CA: 1, Rect: domain.Rect{X0: 20, Y0: 10, X1: 60, Y1: 20}, Quads: []domain.Quad{quadRetUI(20, 10, 60, 20)}}
	oculta := engine.AnnotInfo{Page: 1, Subtype: "Highlight", CA: 1, Rect: domain.Rect{X0: 10, Y0: 10, X1: 50, Y1: 20}, Quads: []domain.Quad{quadRetUI(10, 10, 50, 20)}, Flags: engine.FlagHidden}
	anots := []engine.AnnotInfo{visivel, oculta}

	s := acertoGravado(anots, 1, domain.Point{X: 30, Y: 15})
	if s == nil {
		t.Fatal("clique sobre a marca visível não selecionou nada")
	}
	if s.chave != domain.Canonical(visivel.KeyFields()) {
		t.Fatalf("selecionou a marca oculta (chave %q), quer a visível", s.chave)
	}
}

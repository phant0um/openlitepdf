package ui

import (
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// toleranciaCliquePt é quanto o ponteiro pode andar, em pt, entre pressionar e soltar sem virar
// arrasto. WHY 2 pt: um clique real treme alguns pixels; sem folga, um clique no link viraria
// seleção de texto por causa de um tremor de mão.
const toleranciaCliquePt = 2.0

// acaoLink diz o que um clique num link faz. Só linkConfirma abre algo, e só depois de a pessoa
// confirmar; linkRecusa avisa e não abre nada.
type acaoLink int

const (
	linkNada acaoLink = iota
	linkIrPagina
	linkRecusa
	linkConfirma
)

// decisaoLink é o resultado de decideClique. pagina vale só para linkIrPagina. uri é a URI ORIGINAL
// validada pela allowlist: é ela que vai para o sistema. exibido é a mesma URL passada por
// domain.DisplayURL: é ela que a pessoa lê antes de confirmar. Nunca se abre o exibido.
type decisaoLink struct {
	acao    acaoLink
	pagina  int
	uri     string
	exibido string
}

// ehClique diz se o gesto foi um toque e não um arrasto. A distância usa o ponto de pressionar e o
// último ponto válido do gesto (arrasto.de e arrasto.ate), ambos em pt do PDF.
func ehClique(de, ate domain.Point) bool {
	dx := ate.X - de.X
	dy := ate.Y - de.Y
	return dx*dx+dy*dy <= toleranciaCliquePt*toleranciaCliquePt
}

// achaLink devolve o primeiro link cujo retângulo contém o ponto. Os dois estão no mesmo espaço do
// PDF: o Rect do PDFium é sem rotação e o paraPt devolve o ponto no MediaBox sem rotação, então a
// comparação direta vale para as quatro rotações.
// WHY Normalize: o retângulo pode vir com Y0 > Y1 (ou X0 > X1), e um teste de faixa sem normalizar
// deixaria o link invisível para o clique.
func achaLink(links []engine.Link, p domain.Point) (engine.Link, bool) {
	for _, l := range links {
		r := l.Rect.Normalize()
		if p.X >= r.X0 && p.X <= r.X1 && p.Y >= r.Y0 && p.Y <= r.Y1 {
			return l, true
		}
	}
	return engine.Link{}, false
}

// decideClique aplica a regra do clique. Usa domain.DecideAction (a regra do AC6.6) e domain.URIAllowed
// via ela; não reescreve a política. totalPaginas serve para recusar destino fora do documento: um
// GoTo para a página 0 ou 999 não rola para lugar nenhum e vira nada.
func decideClique(links []engine.Link, p domain.Point, totalPaginas int) decisaoLink {
	l, ok := achaLink(links, p)
	if !ok {
		return decisaoLink{}
	}
	d := domain.DecideAction(l.Kind, domain.TriggerLinkClick, l.URI)
	switch {
	case l.Kind == domain.ActionGoTo && d.Actionable:
		if l.DestPage < 1 || l.DestPage > totalPaginas {
			return decisaoLink{}
		}
		return decisaoLink{acao: linkIrPagina, pagina: l.DestPage}
	case l.Kind == domain.ActionURI && d.Allowed:
		return decisaoLink{acao: linkConfirma, uri: l.URI, exibido: domain.DisplayURL(l.URI)}
	case l.Kind == domain.ActionURI:
		// WHY recusa explícita e não silêncio: a pessoa clicou num link e viu o cursor mudar; sem aviso
		// ela não saberia por que nada aconteceu.
		return decisaoLink{acao: linkRecusa}
	}
	return decisaoLink{}
}

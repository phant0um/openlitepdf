package edicao

import "openlitepdf/internal/domain"

// Gesto diz o que um arrasto ou clique faz na tela, decidido só pela ferramenta. A janela traduz
// o evento do Gio para um Gesto e chama a regra daqui, então a escolha fica testável sem Gio.
type Gesto int

const (
	GestoNenhum Gesto = iota
	GestoSelecao
	GestoMarca
	GestoNota
)

// GestoDe mapeia a ferramenta ao gesto. Ferramenta desconhecida vira GestoNenhum: o gesto é ignorado
// em vez de criar anotação por engano.
// WHY uma função e não um switch na janela: o mapeamento é a regra que um erro troca sem aviso
// (Highlight e Underline criariam o tipo errado), e aqui cada caso tem um teste com número fixo.
func GestoDe(f Ferramenta) Gesto {
	switch f {
	case FerramentaSelecao:
		return GestoSelecao
	case FerramentaHighlight, FerramentaUnderline:
		return GestoMarca
	case FerramentaNota:
		return GestoNota
	}
	return GestoNenhum
}

// TipoMarca devolve o tipo de anotação de marcação da ferramenta. Ok é falso para ferramenta que
// não marca texto: a janela só monta anotação quando recebe ok.
// WHY separado de GestoDe: o gesto diz "marcar", o tipo diz qual marcação; juntos num só valor
// obrigariam o Gesto a carregar um dado que só uma ferramenta usa.
func TipoMarca(f Ferramenta) (domain.AnnotType, bool) {
	switch f {
	case FerramentaHighlight:
		return domain.Highlight, true
	case FerramentaUnderline:
		return domain.Underline, true
	}
	return 0, false
}

// ArrastoMinimoPt é a distância, em pontos de PDF, abaixo da qual o gesto conta como clique e não
// como arrasto. WHY: o motor devolve o quad do caractere sob o cursor mesmo com início igual ao
// fim, então um clique simples com Destacar ou Sublinhar marcava a letra clicada. 3 pt é cerca de
// meia letra em corpo 10: menor que qualquer arrasto intencional, maior que o tremor de um clique.
const ArrastoMinimoPt = 3.0

// ArrastoCurto diz se o gesto de de até ate é um clique (não deve criar marca).
func ArrastoCurto(de, ate domain.Point) bool {
	dx, dy := ate.X-de.X, ate.Y-de.Y
	return dx*dx+dy*dy < ArrastoMinimoPt*ArrastoMinimoPt
}

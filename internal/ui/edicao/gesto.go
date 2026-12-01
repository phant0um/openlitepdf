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

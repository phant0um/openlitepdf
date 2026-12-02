package edicao

import (
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// EstiloBusca é o realce de cada ocorrência do termo. Fica separado da seleção e do highlight
// pendente porque o AC pede que a busca se distinga das duas coisas na mesma página.
const EstiloBusca Estilo = 100

// EstiloBuscaAtual é o realce da ocorrência em foco. WHY um estilo próprio: o usuário precisa ver
// qual das ocorrências o Próxima/Anterior escolheu, sem perder a lista inteira de vista.
const EstiloBuscaAtual Estilo = 101

// QuadDeRect converte o retângulo que o motor devolve numa busca no quad de quatro cantos que
// RetanguloTela espera. WHY os quatro cantos: a rotação de página troca qual canto fica no
// mínimo de cada eixo, então a caixa só sai certa se os quatro forem considerados.
func QuadDeRect(r domain.Rect) domain.Quad {
	return domain.Quad{r.X0, r.Y0, r.X1, r.Y0, r.X0, r.Y1, r.X1, r.Y1}
}

// FormasDaBusca devolve as caixas de uma página para as ocorrências dela. Rects vêm em espaço da
// página sem /Rotate, como os quads; RetanguloTela aplica a rotação e o zoom. WHY info da página e
// não da lista: a rotação é de cada página, então a mesma busca sai em lugares diferentes em
// páginas giradas.
func FormasDaBusca(info engine.PageInfo, rects []domain.Rect, atual bool, zoom float64) []Forma {
	estilo := EstiloBusca
	if atual {
		estilo = EstiloBuscaAtual
	}
	out := make([]Forma, 0, len(rects))
	for _, r := range rects {
		out = append(out, Forma{R: RetanguloTela(info, QuadDeRect(r), zoom), Estilo: estilo})
	}
	return out
}

package edicao

import (
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// espessuraSublinhado é a espessura, em dp, da linha que o sublinhado põe na base do texto. WHY 1.5:
// fina o bastante para não cobrir a letra, grossa o bastante para o olho achar a marca.
const espessuraSublinhado = 1.5

// Retangulo é uma caixa em dp, medida a partir do canto superior esquerdo da página na exibição.
// Y cresce para baixo, como na tela do Gio.
type Retangulo struct {
	X0, Y0, X1, Y1 float64
}

// Estilo diz como a tela pinta uma forma. A forma só guarda a geometria; a cor fica na janela.
type Estilo int

const (
	// EstiloSelecao é o texto que o arrasto da seleção pegou, antes de virar anotação.
	EstiloSelecao Estilo = iota + 1
	// EstiloRealce é o retângulo translúcido de um highlight pendente.
	EstiloRealce
	// EstiloSublinhado é a linha fina na base de um underline pendente.
	EstiloSublinhado
)

// Forma é um retângulo a desenhar sobre uma página, já em dp na exibição. Cor só importa para realce:
// é a cor que a pessoa escolheu, e o zero value cai no padrão.
type Forma struct {
	R      Retangulo
	Estilo Estilo
	Cor    domain.CorDestaque
}

// RetanguloTela devolve a caixa mínima, em dp, que cobre o quad na exibição. O quad é um retângulo
// em pt do PDF; depois da rotação de página continua retângulo alinhado aos eixos da tela, então o
// menor e o maior u/v dos quatro cantos dão a caixa exata. WHY os quatro cantos e não só dois: o
// quad não tem ordem garantida entre os cantos, e a rotação troca quem é mínimo em cada eixo.
func RetanguloTela(info engine.PageInfo, q domain.Quad, zoom float64) Retangulo {
	r := Retangulo{X0: 1e18, Y0: 1e18, X1: -1e18, Y1: -1e18}
	for i := 0; i < 8; i += 2 {
		u, v := paraTela(info, domain.Point{X: q[i], Y: q[i+1]}, zoom)
		r.X0 = min(r.X0, u)
		r.Y0 = min(r.Y0, v)
		r.X1 = max(r.X1, u)
		r.Y1 = max(r.Y1, v)
	}
	return r
}

// LinhaBase devolve a faixa fina encostada na borda de baixo da caixa, que é a base do texto na
// tela. WHY borda de baixo em dp (Y1) e não no PDF: a base do texto fica embaixo na tela
// independente da rotação, e a rotação já foi aplicada pela RetanguloTela.
func LinhaBase(r Retangulo) Retangulo {
	return Retangulo{X0: r.X0, Y0: r.Y1 - espessuraSublinhado, X1: r.X1, Y1: r.Y1}
}

// FormasDaPagina junta, para a página pagina, a seleção que está na tela e as pendências de
// highlight e underline. Nota fica de fora: o ícone dela ainda não tem desenho. Página sem
// fora da lista devolve nada, em vez de desenhar sobre uma página que não existe.
// WHY a seleção pede selPagina: o arrasto guarda a página onde começou, e um quad de outra página
// não pode aparecer sobre esta.
func FormasDaPagina(infos []engine.PageInfo, pagina int, pendentes []domain.Annotation, selPagina int, selecao []domain.Quad, zoom float64) []Forma {
	if pagina < 1 || pagina > len(infos) {
		return nil
	}
	info := infos[pagina-1]
	var out []Forma
	if selPagina == pagina {
		for _, q := range selecao {
			out = append(out, Forma{R: RetanguloTela(info, q, zoom), Estilo: EstiloSelecao})
		}
	}
	for _, a := range pendentes {
		if a.Page != pagina {
			continue
		}
		for _, q := range a.Quads {
			r := RetanguloTela(info, q, zoom)
			switch a.Type {
			case domain.Highlight:
				// WHY a cor da anotação e não fixa: a marca pendente tem de aparecer na cor que a pessoa
				// escolheu, a mesma que o worker vai gravar em /C.
				out = append(out, Forma{R: r, Estilo: EstiloRealce, Cor: a.Cor})
			case domain.Underline:
				out = append(out, Forma{R: LinhaBase(r), Estilo: EstiloSublinhado})
			}
		}
	}
	return out
}

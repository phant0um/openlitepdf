package macbridge

import (
	"errors"
	"math"

	"openlitepdf/internal/domain"
)

// Impressão por raster (ADR 0008). Este arquivo é Go puro: as regras que protegem a ponte (intervalo
// de página, tamanho do raster, tamanho da página) ficam aqui para o teste rodar em qualquer sistema,
// sem AppKit. Quem fala com C é imprime_darwin.go.

// maxPaginaPt é o maior lado de página que o PDF admite (14400 unidades, ISO 32000). Tamanho acima
// disso não é página real: é MediaBox hostil, e o NSPrintOperation não deve receber.
const maxPaginaPt = 14400

// ErrSemImpressao é devolvido fora do macOS: não há NSPrintOperation para usar.
var ErrSemImpressao = errors.New("macbridge: impressão só existe no macOS")

// ErrImprimindo recusa uma segunda impressão enquanto a primeira ainda tem o painel aberto.
var ErrImprimindo = errors.New("macbridge: já há uma impressão em curso")

// ErrPaginaInvalida recusa tamanho de página que não é um PDF real (ver tamanhoValido).
var ErrPaginaInvalida = errors.New("macbridge: tamanho de página fora do que o PDF admite")

// ErrSemMemoria avisa que a ponte não conseguiu o buffer de tamanhos em memória C.
var ErrSemMemoria = errors.New("macbridge: sem memória para preparar a impressão")

// ErrSemPagina recusa impressão de documento sem página: o painel não teria o que mostrar.
var ErrSemPagina = errors.New("macbridge: documento sem página para imprimir")

// ErrPaginaFalhou avisa que pelo menos uma página não virou raster. O job termina, mas com página
// em branco; quem chama mostra o aviso para a pessoa não entregar um papel incompleto sem saber.
var ErrPaginaFalhou = errors.New("macbridge: uma página não pôde ser preparada para impressão")

// Tamanho é a página em pontos (1/72 pol), já com a rotação aplicada. A ponte usa o valor para o
// retângulo da página no NSPrintOperation.
type Tamanho struct {
	W, H float64
}

// Raster é uma página já desenhada pelo motor: RGBA, linha após linha, sem padding. A ponte copia
// os bytes para memória C antes de devolver, então quem fornece pode reaproveitar o slice.
type Raster struct {
	W, H int
	RGBA []byte
}

// Desenho devolve o raster da página (1-based). ok falso significa página sem imagem; a ponte a
// desenha em branco e registra a falha.
type Desenho func(pagina int) (Raster, bool)

// paginaValida diz se a página pedida pelo lado C existe no documento. WHY: o índice vem do
// NSPrintOperation, mas o Go não confia nele: fora do intervalo a resposta é vazia, sem chamar o motor.
func paginaValida(total, pagina int) bool {
	return pagina >= 1 && pagina <= total
}

// tamanhoValido recusa página com lado zero, negativo, NaN, infinito ou acima do teto do PDF. WHY
// antes do painel: um tamanho ruim viraria retângulo degenerado e a impressão sairia vazia sem aviso.
func tamanhoValido(t Tamanho) bool {
	ok := func(v float64) bool {
		return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0 && v <= maxPaginaPt
	}
	return ok(t.W) && ok(t.H)
}

// Retangulo é o lugar de uma página dentro da folha da view de impressão, em pt. WHY um tipo com
// origem e não só o Tamanho: a ponte precisa saber onde cada página fica, não só o seu lado.
type Retangulo struct {
	X, Y, W, H float64
}

// apilhaPaginas põe as páginas uma sobre a outra, na ordem, e devolve o retângulo de cada uma e o
// tamanho da folha que as contém. WHY empilhar: o NSPrintOperation só pagina dentro do frame da view.
// Com o frame zerado e todas as páginas no mesmo (0,0), o AppKit pode recortar o desenho e imprimir
// em branco. Com a pilha, o frame cobre todas as páginas e cada uma tem o seu retângulo próprio.
// WHY a origem em Y e não em X: a ponte usa coordenadas não invertidas (origem embaixo), então a
// página 1 fica na base e as demais sobem; o índice do NSPrintOperation já diz qual pintar.
func apilhaPaginas(paginas []Tamanho) ([]Retangulo, Tamanho) {
	rets := make([]Retangulo, len(paginas))
	var folha Tamanho
	y := 0.0
	for i, p := range paginas {
		rets[i] = Retangulo{X: 0, Y: y, W: p.W, H: p.H}
		y += p.H
		// WHY o maior W: a folha tem que caber a página mais larga; as menores ficam encostadas à
		// esquerda e não são esticadas.
		if p.W > folha.W {
			folha.W = p.W
		}
	}
	folha.H = y
	return rets, folha
}

// rasterValido confere o tamanho antes de copiar para C. WHY a divisão em vez de w*h: w e h vêm do
// motor, mas um produto de inteiros grandes poderia dar a volta e parecer pequeno; dividir antes
// compara sem estourar, como CheckRenderSize faz.
func rasterValido(r Raster) bool {
	if r.W <= 0 || r.H <= 0 {
		return false
	}
	if int64(r.W) > domain.MaxRenderPixels/int64(r.H) {
		return false
	}
	return len(r.RGBA) == r.W*r.H*4
}

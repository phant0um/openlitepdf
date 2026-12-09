package domain

import (
	"errors"
	"fmt"
)

// ErrCorDestaque é a cor que não está na lista de CoresDestaque. Sentinela para o mapeamento de
// erro no worker e na CLI, igual aos outros erros deste pacote.
var ErrCorDestaque = errors.New("cor de destaque desconhecida")

// ErrCorTipo recusa cor em tipo que não é realce. Sublinhado e nota mantêm a cor fixa (AC17.5),
// então uma cor pedida para eles seria descartada em silêncio se o domínio não a recusasse.
var ErrCorTipo = errors.New("cor só vale para realce")

// RGB é uma cor com componentes de 0 a 1, o formato que o PDF usa em /C. Fica como número de
// ponto flutuante e não como color.NRGBA porque o domínio não conhece o Gio nem o pdfcpu.
type RGB struct{ R, G, B float64 }

// CorDestaque é a cor escolhida para um realce. Começa em 1 pelo mesmo motivo de AnnotType: o zero
// value significa "sem cor", que é o caso de uma Anotação pendente criada antes de haver cores.
type CorDestaque int

const (
	CorAmarelo CorDestaque = iota + 1
	CorVerde
	CorLaranja
	CorRosa
)

// CorDestaquePadrao é a cor que vale quando a pessoa não escolheu nenhuma, inclusive para o zero value.
// Amarelo é o realce clássico de marca-texto e o que o app já gravava antes desta lista existir.
const CorDestaquePadrao = CorAmarelo

// CorDestacada liga a cor escolhida à sua cor RGB e à chave de texto da dica. Fica como slice e não
// como mapa porque a barra desenha as amostras na ordem da lista, e mapa não tem ordem garantida.
type CorDestacada struct {
	Cor    CorDestaque
	RGB    RGB
	TextID string
}

// CoresDestaque é a lista de cores do realce, na ordem em que a barra as mostra. Os valores são
// pensados para o texto preto continuar legível por baixo: amarelo é o marca-texto puro; verde, laranja
// e rosa são mais claros do que o tom cheio, porque o realce multiplica a cor sobre a página e um tom
// escuro escureceria a letra. Os quatro se distinguem entre si para o olho não confundir duas cores.
var CoresDestaque = []CorDestacada{
	{Cor: CorAmarelo, RGB: RGB{R: 1.0, G: 1.0, B: 0.0}, TextID: "cor_amarelo"},
	// Verde-limão claro: separa do amarelo sem ficar tão escuro quanto um verde de bandeira.
	{Cor: CorVerde, RGB: RGB{R: 0.55, G: 0.90, B: 0.35}, TextID: "cor_verde"},
	// Laranja pastel: o componente vermelho fica no máximo para o tom não virar marrom sobre o papel.
	{Cor: CorLaranja, RGB: RGB{R: 1.0, G: 0.60, B: 0.20}, TextID: "cor_laranja"},
	// Rosa claro: o azul alto dá o tom de rosa e não de vermelho, para não brigar com o laranja.
	{Cor: CorRosa, RGB: RGB{R: 1.0, G: 0.65, B: 0.80}, TextID: "cor_rosa"},
}

// RGB devolve a cor RGB do destaque. O zero value vira o padrão, porque uma Anotação pendente antiga
// não tem cor e precisa continuar amarela. Ok é falso para valor que não está na lista.
// WHY o zero vira padrão e não erro: um PDF gravado antes da escolha de cor tem de sair igual ao que
// era; recusar o zero quebraria o pedido de toda pendência antiga.
func (c CorDestaque) RGB() (RGB, bool) {
	if c == 0 {
		c = CorDestaquePadrao
	}
	for _, d := range CoresDestaque {
		if d.Cor == c {
			return d.RGB, true
		}
	}
	return RGB{}, false
}

// ValidaCorDestaque confere a cor de uma anotação do tipo typ. Zero é "sem cor" e vale para qualquer
// tipo. Cor diferente de zero só vale para realce, e precisa estar na lista. Fica no domínio para o
// worker e a Anotação aplicarem a mesma regra, em vez de cada um a sua.
func ValidaCorDestaque(typ AnnotType, cor CorDestaque) error {
	if cor == 0 {
		return nil
	}
	if typ != Highlight {
		return fmt.Errorf("%w: tipo %v", ErrCorTipo, typ)
	}
	if _, ok := cor.RGB(); !ok {
		return fmt.Errorf("%w: %d", ErrCorDestaque, int(cor))
	}
	return nil
}

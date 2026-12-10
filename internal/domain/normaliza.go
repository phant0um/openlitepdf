package domain

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Normalização da busca (spec 006, US24). As regras seguem as da busca do pdf.js
// (web/pdf_find_controller.js, Apache 2.0), reescritas aqui em Go: nenhum código do pdf.js foi
// copiado. WHY normalizar os dois lados: o PDF guarda "ação", a pessoa digita "acao"; aspas e
// traços tipográficos não existem no teclado; e o hífen de fim de linha parte a palavra em duas.

// hifenFimDeLinha é como o PDFium entrega o hífen que quebra uma palavra no fim da linha: um
// U+FFFE no lugar do "-" e da quebra. A sonda da spec 006 leu "proto" + U+FFFE + "tipo".
const hifenFimDeLinha = '\uFFFE'

// trocaTipografica leva aspas e traços tipográficos ao caractere que o teclado digita.
var trocaTipografica = map[rune]rune{
	'‘': '\'', '’': '\'', '‚': '\'', '‛': '\'',
	'“': '"', '”': '"', '„': '"', '‟': '"',
	'\u2010': '-', '\u2011': '-',
}

// Normaliza devolve o texto normalizado e, para cada rune dele, o índice da rune de origem.
// Regras (AC24.2): tira acento (NFD sem as marcas Mn), passa para minúscula, troca aspas e traços
// tipográficos, junta a palavra partida por U+FFFE e reduz qualquer sequência de espaço a um.
// HOW rune a rune: cada rune da origem gera zero ou mais runes no resultado, e cada uma anota o
// índice da origem. Assim uma ocorrência achada no texto normalizado volta à posição do PDF, que o
// motor usa para os retângulos e o trecho. WHY ToLower rune a rune e não strings.ToLower no fim: o
// mapa precisa de uma rune de saída por anotação, e ToLower de rune nunca muda a contagem.
func Normaliza(s string) (string, []int) {
	var out []rune
	var mapa []int
	emite := func(r rune, i int) {
		out = append(out, r)
		mapa = append(mapa, i)
	}
	for i, r := range []rune(s) {
		switch {
		case r == hifenFimDeLinha:
			// Some: "proto" e "tipo" se juntam em "prototipo".
		case unicode.IsSpace(r):
			// WHY só o primeiro espaço: "a \r\n b" e "a b" têm que casar com o mesmo termo.
			if len(out) == 0 || out[len(out)-1] != ' ' {
				emite(' ', i)
			}
		default:
			if t, ok := trocaTipografica[r]; ok {
				emite(t, i)
				continue
			}
			// NFD separa "ã" em "a" + til combinante; o til (Mn) é descartado.
			for _, d := range norm.NFD.String(string(r)) {
				if unicode.Is(unicode.Mn, d) {
					continue
				}
				emite(unicode.ToLower(d), i)
			}
		}
	}
	return string(out), mapa
}

// Ocorrencias acha o termo no texto, os dois normalizados, e devolve cada ocorrência como
// (início, tamanho) em runes da origem, sem sobreposição e em ordem. O termo perde os espaços das
// pontas. Termo que fica vazio dá nil (AC24.3).
// HOW o tamanho vai do índice de origem da primeira rune ao da última, inclusive. Por isso a
// palavra partida "proto" + U+FFFE + "tipo" tem tamanho 10: o U+FFFE do meio entra, e os
// retângulos do motor cobrem as duas linhas.
// WHY busca rune a rune e não strings.Index: o mapa é por rune, e o índice em bytes de
// strings.Index precisaria de conversão a cada ocorrência.
func Ocorrencias(texto, termo string) [][2]int {
	q, _ := Normaliza(termo)
	qr := []rune(strings.Trim(q, " "))
	if len(qr) == 0 {
		return nil
	}
	n, mapa := Normaliza(texto)
	tr := []rune(n)
	var achadas [][2]int
	for k := 0; k+len(qr) <= len(tr); {
		if !iguais(tr[k:k+len(qr)], qr) {
			k++
			continue
		}
		ini, fim := mapa[k], mapa[k+len(qr)-1]
		achadas = append(achadas, [2]int{ini, fim - ini + 1})
		// Pula a ocorrência inteira: "aa" em "aaa" conta uma vez, como no PDFium.
		k += len(qr)
	}
	return achadas
}

func iguais(a, b []rune) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

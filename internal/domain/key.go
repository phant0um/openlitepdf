package domain

// Chave de idempotência do ADR 0005. A decisão de duplicata é campo a campo
// (SameFields); o hash (DedupKey) só serve de rótulo /NM, ordenação e vetores golden.

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Centi converte um valor em pontos para centésimos inteiros, arredondando half-away-from-zero.
//
// HOW: pega a menor representação decimal que reproduz o float (FormatFloat com -1) e
// arredonda essa string nas duas casas. O 3º dígito decimal decide: >= 5 sobe a magnitude.
// Os dígitos seguintes não importam, porque a string já é a mais curta.
//
// WHY: math.Round(1.005*100) dá 100, porque 1.005 em binário é 1.00499999... e a
// multiplicação herda esse erro. O usuário digita 1.005 e espera 1.01; o ADR fixa a
// fronteira x,xx5 nos vetores golden. Arredondar o texto decimal, e não o binário,
// dá o resultado que o humano espera.
//
// Pré-condição: x é finito (ParseQuads e Annotation.Validate já barram NaN e Inf) e
// |x| cabe em int64 depois de multiplicar por 100 (qualquer coordenada de MediaBox cabe).
func Centi(x float64) int64 {
	s := strconv.FormatFloat(x, 'f', -1, 64)
	// O sinal sai antes: arredondar a magnitude faz -1.005 virar -101 (longe de zero),
	// sem cuidar de sinal dentro da aritmética.
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")

	inteiro, frac, _ := strings.Cut(s, ".")
	// Completa com zeros à direita: "1" vira "1.00" para ler sempre os dígitos d1, d2, d3.
	for len(frac) < 3 {
		frac += "0"
	}
	mag := parseDigits(inteiro)*100 + int64(frac[0]-'0')*10 + int64(frac[1]-'0')
	if frac[2] >= '5' {
		mag++
	}
	if neg {
		return -mag
	}
	return mag
}

// parseDigits converte a parte inteira (só dígitos, sem sinal) para int64.
// Sem strconv.ParseInt porque a string já veio de FormatFloat e é só dígitos.
func parseDigits(s string) int64 {
	var v int64
	for i := 0; i < len(s); i++ {
		v = v*10 + int64(s[i]-'0')
	}
	return v
}

// FormatCenti escreve centésimos como "%d.%02d" com sinal.
// WHY do caso zero: sem a checagem, um c == 0 negativo ou um -0 de float sairia "-0.00",
// e o ADR exige "0.00". Como c é int64, o zero já é único; só o formato precisa cuidar disso.
func FormatCenti(c int64) string {
	if c == 0 {
		return "0.00"
	}
	sinal := ""
	if c < 0 {
		sinal = "-"
		c = -c
	}
	return sinal + strconv.FormatInt(c/100, 10) + "." + pad2(c%100)
}

// pad2 escreve 0..99 com dois dígitos. Feito à mão para não depender de fmt no caminho
// quente da chave.
func pad2(n int64) string {
	if n < 10 {
		return "0" + strconv.FormatInt(n, 10)
	}
	return strconv.FormatInt(n, 10)
}

// PDFSubtype mapeia o tipo do domínio para o /Subtype do PDF. A nota é /Text no PDF.
func PDFSubtype(t AnnotType) string {
	switch t {
	case Highlight:
		return "Highlight"
	case Underline:
		return "Underline"
	case Note:
		return "Text"
	}
	return ""
}

// KeyFields são os campos que entram na chave. O subtipo é string de propósito: anotações
// externas podem ser Square ou Ink, que o domínio não modela, e a comparação ainda vale.
//
// Coords: QuadPoints na ordem gravada (highlight e underline, 8 valores por quad) ou
// Rect x0,y0,x1,y1 (nota e os demais). A ordem é a gravada, não a normalizada: o ADR
// fixa a forma canônica pela ordem do arquivo.
type KeyFields struct {
	Page    int
	Subtype string
	Coords  []float64
	Text    string
}

// Canonical monta página|subtipo|geometria|texto, a forma que o ADR 0005 fixa.
//
// WHY os separadores: ';' divide quads e ',' divide coordenadas. Um quad tem 8 valores,
// então sem o ';' dois highlights de 1 quad cada e um de 2 quads poderiam colidir na mesma
// string. Só highlight e underline são agrupados; nota e subtipos externos ficam planos.
func Canonical(f KeyFields) string {
	var geo strings.Builder
	if f.Subtype == "Highlight" || f.Subtype == "Underline" {
		for i := 0; i < len(f.Coords); i += 8 {
			if i > 0 {
				geo.WriteByte(';')
			}
			writeCoords(&geo, f.Coords[i:min(i+8, len(f.Coords))])
		}
	} else {
		writeCoords(&geo, f.Coords)
	}
	// NFC antes de hashear: NFD e NFC do mesmo texto viram a mesma chave.
	texto := norm.NFC.String(f.Text)
	return strconv.Itoa(f.Page) + "|" + f.Subtype + "|" + geo.String() + "|" + texto
}

// writeCoords escreve as coordenadas quantizadas separadas por ','. Separador é ',' dentro
// de um grupo; o ';' entre quads fica com o chamador, que é quem sabe onde o quad acaba.
func writeCoords(b *strings.Builder, coords []float64) {
	for j, v := range coords {
		if j > 0 {
			b.WriteByte(',')
		}
		b.WriteString(FormatCenti(Centi(v)))
	}
}

// DedupKey são os 32 primeiros caracteres hex do sha256 da forma canônica.
// WHY 32 e não 64: é rótulo, não segurança. 128 bits sobram para a unicidade prática, e a
// string cabe no /NM sem estourar o que outros apps leem.
func DedupKey(f KeyFields) string {
	sum := sha256.Sum256([]byte(Canonical(f)))
	return hex.EncodeToString(sum[:])[:32]
}

// NMLabel é só o rótulo gravado em /NM. Nunca entra na decisão de duplicata: um PDF hostil
// pode pré-plantar um /NM igual, e foi exatamente esse ataque que o ADR 0005 corrige.
func NMLabel(f KeyFields) string {
	return "olp-" + DedupKey(f)
}

// SameFields decide duplicata campo a campo (ADR 0005, Emenda 1).
//
// WHY não por hash: um hash é tudo ou nada. Com ele, 72.00 e 72.01 viram chaves diferentes
// e a tolerância de 1 centésimo some. Comparar centésimo a centésimo deixa o app aceitar
// o erro de float que o PDFium devolve (float32) e recusar o que é de fato outra marca.
//
// A tolerância é de um centésimo inteiro: |Centi(a) - Centi(b)| <= 1.
func SameFields(a, b KeyFields) bool {
	if a.Page != b.Page || a.Subtype != b.Subtype {
		return false
	}
	if norm.NFC.String(a.Text) != norm.NFC.String(b.Text) {
		return false
	}
	if len(a.Coords) != len(b.Coords) {
		return false
	}
	for i := range a.Coords {
		if math.Abs(float64(Centi(a.Coords[i])-Centi(b.Coords[i]))) > 1 {
			return false
		}
	}
	return true
}

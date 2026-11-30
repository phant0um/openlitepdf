package domain

// Campos da chave de duplicata de uma anotação do app (ADR 0005). Esta é a ÚNICA função que
// monta os KeyFields do pedido: o worker a usa para o /NM e o store a usa para decidir
// duplicata. Se cada um montasse a geometria por conta própria, a duplicata nunca casaria.

// NoteSize é o lado do ícone da nota em pontos. A nota ocupa um quadrado a partir do canto
// superior esquerdo do primeiro quad (decisão do plano: o quad é a posição).
const NoteSize = 20.0

// NoteRect devolve o Rect da nota (x0,y0,x1,y1) a partir do primeiro quad.
// WHY o Rect sai daqui e não do worker: a chave precisa do mesmo retângulo que vai para o PDF.
func NoteRect(q Quad) []float64 {
	x0 := q[0]
	y1 := q[1]
	return []float64{x0, y1 - NoteSize, x0 + NoteSize, y1}
}

// AnnotKeyFields monta os campos da chave a partir do pedido já validado (quads quantizados
// por ParseQuads e texto sanitizado).
//
// WHY o texto entra para todo subtipo: o ADR 0005 põe o texto na forma canônica sem restrição
// de subtipo (linha 17: `página|subtipo|geometria|texto`) e na decisão (linha 46: "página,
// subtipo e texto NFC iguais"). Para highlight e underline o texto do pedido é sempre "",
// porque normalize recusa texto nesses tipos, então o /NM não muda com esta forma.
func AnnotKeyFields(page int, typ AnnotType, quads []Quad, text string) KeyFields {
	f := KeyFields{Page: page, Subtype: PDFSubtype(typ), Text: text}
	switch typ {
	case Highlight, Underline:
		f.Coords = flatQuads(quads)
	case Note:
		f.Coords = NoteRect(quads[0])
	}
	return f
}

// flatQuads achata os quads em uma lista de coordenadas, mantendo a ordem de cada quad.
// WHY a ordem gravada e não a normalizada: a forma canônica do ADR 0005 usa a ordem do arquivo.
func flatQuads(quads []Quad) []float64 {
	out := make([]float64, 0, len(quads)*8)
	for _, q := range quads {
		out = append(out, q[:]...)
	}
	return out
}

package engine

import "openlitepdf/internal/domain"

// CasaChave diz se a anotação lida do PDF é uma das chaves pedidas. A regra fica no pacote do
// motor e não na UI porque a forma dos Coords tem de bater com a do worker (campoDaAnotacao em
// internal/worker/excluir.go): quads achatados para realce e sublinhado, retângulo para nota.
// WHY a mesma regra da exclusão: esconder e excluir precisam escolher a mesma anotação; se cada
// um montasse a chave por conta própria, a tela poderia esconder uma marca e o arquivo apagar outra.
func CasaChave(a AnnotInfo, chaves []domain.KeyFields) bool {
	f, ok := camposDaAnotacao(a)
	if !ok {
		return false
	}
	for _, c := range chaves {
		if domain.SameFields(f, c) {
			return true
		}
	}
	return false
}

// camposDaAnotacao monta a KeyFields de uma anotação lida. Subtipo fora de realce, sublinhado e
// nota não é anotação do app: não tem chave que a exclusão reconheça, então não casa com nada.
// WHY o Rect da nota é (x0,y0,x1,y1) e não o primeiro quad: a nota é gravada com esse retângulo
// (domain.NoteRect), então é o que o arquivo tem para comparar.
func camposDaAnotacao(a AnnotInfo) (domain.KeyFields, bool) {
	f := domain.KeyFields{Page: a.Page, Subtype: a.Subtype, Text: a.Contents}
	switch a.Subtype {
	case "Highlight", "Underline":
		for _, q := range a.Quads {
			f.Coords = append(f.Coords, q[:]...)
		}
	case "Text":
		f.Coords = []float64{a.Rect.X0, a.Rect.Y0, a.Rect.X1, a.Rect.Y1}
	default:
		return domain.KeyFields{}, false
	}
	return f, true
}

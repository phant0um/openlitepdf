package worker

import "openlitepdf/internal/domain"

// DedupFields devolve os campos de duplicata do pedido, com a MESMA validação e a MESMA
// quantização que o Annotate grava. O store chama esta função; não reimplementa normalize.
//
// WHY media vem de fora: normalize e ParseQuads precisam da MediaBox, e o worker só a lê de
// dentro do PDF que ele mesmo abre. O store já tem o documento aberto pelo engine, então recebe
// a caixa de lá e não abre o arquivo de novo.
//
// WHY erro aqui e não no store: um pedido inválido (quad fora da página, texto vazio em nota)
// seria recusado pelo worker de qualquer forma. Recusar antes evita um backup e um temporário
// que nasceriam só para ser descartados.
func DedupFields(req Request, media domain.Rect) (domain.KeyFields, error) {
	req, typ, err := req.normalize()
	if err != nil {
		return domain.KeyFields{}, err
	}
	quads, err := domain.ParseQuads(req.Quads, media)
	if err != nil {
		return domain.KeyFields{}, err
	}
	return domain.AnnotKeyFields(req.Page, typ, quads, req.Text), nil
}

package store

import (
	"context"
	"errors"
	"fmt"
	"io"

	"openlitepdf/internal/engine"
	"openlitepdf/internal/worker"

	"openlitepdf/internal/domain"
)

// AnnotLister é o que a checagem de duplicata precisa do documento. O pdfium (engine) satisfaz
// esta interface, mas o store não importa o pdfium: quem o conhece é o chamador (o CLI).
//
// PageInfo entra além do que o plano pedia: a ParseQuads precisa da MediaBox para validar o
// pedido, e a caixa mora no motor. Sem ela o store teria de abrir o PDF de novo com o pdfcpu.
type AnnotLister interface {
	Annotations(page int) ([]engine.AnnotInfo, error)
	PageInfo(page int) (engine.PageInfo, error)
}

// Inspector abre o documento de r e devolve quem lê as anotações, mais o fechamento.
//
// WHY o Inspector não fecha r: r é o fd do original, que o Save ainda usa para o backup, o
// hash e o worker. Fechá-lo aqui quebraria o save. O fechamento devolvido só libera o motor.
type Inspector func(ctx context.Context, r io.ReadSeeker) (AnnotLister, func() error, error)

// duplicata diz se o pedido já existe visível na página, decidido campo a campo (ADR 0005).
//
// WHY o /NM não entra: um PDF hostil pode pré-plantar um /NM igual, e o ADR corrige isso
// justamente decidindo pelos campos reais. A chave do pedido vem de worker.DedupFields, a mesma
// função que o worker usa para o /NM, então a geometria comparada é a que seria gravada.
//
// WHY erro de leitura propaga e não vira "não é duplicata": se as anotações não puderam ser
// lidas, um "não" aqui gravaria a marca por cima de um possível duplicado sem que ninguém
// visse. Um erro barra o save; quem chamou decide o que fazer.
//
// WHY ErrAnnotsTruncated segue com a lista parcial: o motor já corta no teto de 10.000 e avisa
// (AC6.12). Falhar por isso bloquearia o save de um PDF legítimo com muitas anotações. A
// consequência é um possível falso "não" dentro do teto, que só regrava uma marca.
func duplicata(ctx context.Context, orig io.ReadSeeker, insp Inspector, req worker.Request) (dup bool, err error) {
	if _, err = orig.Seek(0, io.SeekStart); err != nil {
		return false, fmt.Errorf("voltar original para inspeção: %w", err)
	}
	lista, fecha, err := insp(ctx, orig)
	if err != nil {
		return false, fmt.Errorf("abrir para conferir duplicata: %w", err)
	}
	// O fechamento roda sempre. Erro dele só vale se a leitura deu certo, para não esconder a causa.
	defer func() {
		if cerr := fecha(); cerr != nil && err == nil {
			err = fmt.Errorf("fechar documento da conferência: %w", cerr)
		}
	}()

	pi, err := lista.PageInfo(req.Page)
	if err != nil {
		return false, fmt.Errorf("página %d para conferir duplicata: %w", req.Page, err)
	}
	campos, err := worker.DedupFields(req, pi.MediaBox)
	if err != nil {
		return false, err
	}
	anots, err := lista.Annotations(req.Page)
	if err != nil && !errors.Is(err, engine.ErrAnnotsTruncated) {
		return false, fmt.Errorf("ler anotações da página %d: %w", req.Page, err)
	}
	for _, a := range anots {
		if a.Visible() && domain.SameFields(a.KeyFields(), campos) {
			return true, nil
		}
	}
	return false, nil
}

package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/color"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"openlitepdf/internal/domain"
)

// Título do autor gravado em /T. Nome fixo do app, e não do usuário: o worker não tem
// essa informação, e o pai não a passa.
const author = "OpenLitePDF"

// noteSize é o lado do ícone da nota em pontos. A nota ocupa um quadrado a partir do
// canto superior esquerdo do primeiro quad (decisão do plano: o quad é a posição).
const noteSize = 20.0

func init() {
	// WHY: achado A13 do spike. Com o valor padrão, o pdfcpu lê e tenta criar
	// ~/Library/Application Support/pdfcpu/config.yml dentro de NewDefaultConfiguration, e
	// dá panic se não consegue. Isso é leitura de disco fora da entrada, e o worker não
	// pode tocar nada fora dela. Fica em init para valer também nos testes deste pacote.
	model.ConfigPath = "disable"
}

// Annotate copia o PDF de in para out, valida o pedido contra a página real e anexa a
// anotação como incremento. O original fica como prefixo exato do resultado (AC4.3).
//
// WHY copiar para out antes de validar: o pdfcpu lê a MediaBox a partir de um ReadSeeker,
// e a única entrada que ele lê é a do próprio out. Assim a validação roda sobre os mesmos
// bytes que serão anexados, e não sobre uma segunda leitura que poderia divergir.
func Annotate(in io.Reader, out io.ReadWriteSeeker, req Request) error {
	req, typ, err := req.normalize()
	if err != nil {
		return err
	}

	// Lê um byte além do teto para detectar arquivo grande sem carregar o resto.
	n, err := io.Copy(out, io.LimitReader(in, domain.ReadCapBytes))
	if err != nil {
		return fmt.Errorf("copiar entrada: %w", err)
	}
	if err := domain.CheckFileSize(n); err != nil {
		return err
	}
	// Gancho de teste: no binário de produção é uma função vazia (testhook_default.go).
	afterCopyHook()

	if _, err := out.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("voltar ao início: %w", err)
	}
	ctx := context.Background()
	conf := model.NewDefaultConfiguration()
	// ReadAndValidate e não ReadContext: só o caminho validado preenche PageCount. Sem isso a
	// contagem fica zero e toda página parece fora do documento.
	rc, err := api.ReadAndValidate(ctx, out, conf)
	if err != nil {
		return fmt.Errorf("ler PDF: %w", err)
	}
	if req.Page > rc.PageCount {
		return fmt.Errorf("%w: página %d de %d", domain.ErrPageRange, req.Page, rc.PageCount)
	}

	// PageBoundaries devolve uma entrada por página, na ordem. A MediaBox real, com origem,
	// é o que as coordenadas precisam respeitar; PageDims daria só largura e altura.
	pbs, err := rc.PageBoundaries(ctx, nil)
	if err != nil {
		return fmt.Errorf("MediaBox: %w", err)
	}
	mb := pbs[req.Page-1].MediaBox()
	if mb == nil {
		return errors.New("página sem MediaBox")
	}
	media := domain.Rect{X0: mb.LL.X, Y0: mb.LL.Y, X1: mb.UR.X, Y1: mb.UR.Y}

	quads, err := domain.ParseQuads(req.Quads, media)
	if err != nil {
		return err
	}
	ann := domain.Annotation{Page: req.Page, Type: typ, Quads: quads, Text: req.Text}
	if err := ann.Validate(rc.PageCount, media); err != nil {
		return err
	}

	renderer, err := buildRenderer(typ, quads, req)
	if err != nil {
		return err
	}

	// Seek ao fim antes de anexar: a leitura acima deixou o cursor no meio do arquivo, e
	// um incremento escrito ali sobrescreveria o original em vez de acrescentar. Hoje o
	// WriteIncr do pdfcpu v0.16.4 também faz Seek(0, SeekEnd) (pkg/api/api.go), então esta
	// linha é defesa contra mudança de versão: a mutação que a remove não reprova teste, e
	// quem garante o AC4.3 é verificaIncremental, que confere o prefixo byte a byte.
	if _, err := out.Seek(0, io.SeekEnd); err != nil {
		return fmt.Errorf("ir ao fim: %w", err)
	}
	if err := api.AddAnnotationsAsIncrement(ctx, out, []string{strconv.Itoa(req.Page)}, renderer, conf); err != nil {
		return fmt.Errorf("anexar anotação: %w", err)
	}
	return nil
}

// buildRenderer monta o objeto do pdfcpu e põe o rótulo /NM = olp-<chave> (ADR 0005).
//
// WHY a chave sai dos campos reais e não de req.Date: a idempotência do save compara o que
// está no PDF, e o /NM precisa refletir a geometria que foi de fato gravada. Por isso a chave
// usa as coordenadas quantizadas pelo domínio, na mesma ordem do arquivo.
func buildRenderer(typ domain.AnnotType, quads []domain.Quad, req Request) (model.AnnotationRenderer, error) {
	yellow := &color.SimpleColor{R: 1, G: 1, B: 0}
	subtype := domain.PDFSubtype(typ)

	switch typ {
	case domain.Highlight, domain.Underline:
		coords := flatten(quads)
		nm := domain.NMLabel(domain.KeyFields{Page: req.Page, Subtype: subtype, Coords: coords})
		qp := toQuadPoints(quads)
		box := boundingBox(coords)
		if typ == domain.Highlight {
			return model.NewHighlightAnnotation(box, 0, "", nm, req.Date, model.AnnPrint, yellow,
				0, 0, 1, author, nil, nil, "", "", qp), nil
		}
		return model.NewUnderlineAnnotation(box, 0, "", nm, req.Date, model.AnnPrint, yellow,
			0, 0, 1, author, nil, nil, "", "", qp), nil

	case domain.Note:
		// A nota usa Rect (ADR 0005), então a chave recebe o mesmo retângulo que vai para o PDF.
		x0 := quads[0][0]
		y1 := quads[0][1]
		rect := []float64{x0, y1 - noteSize, x0 + noteSize, y1}
		nm := domain.NMLabel(domain.KeyFields{Page: req.Page, Subtype: subtype, Coords: rect, Text: req.Text})
		r := types.Rectangle{LL: types.Point{X: rect[0], Y: rect[1]}, UR: types.Point{X: rect[2], Y: rect[3]}}
		return model.NewTextAnnotation(r, 0, req.Text, nm, req.Date, model.AnnPrint, yellow,
			author, nil, nil, "", "", 0, 0, 1, false, "Note"), nil
	}
	return nil, fmt.Errorf("%w: %v", domain.ErrAnnotType, typ)
}

// flatten junta os quads na ordem gravada: 8 valores por quad, sem normalizar.
func flatten(quads []domain.Quad) []float64 {
	out := make([]float64, 0, len(quads)*8)
	for _, q := range quads {
		out = append(out, q[:]...)
	}
	return out
}

// toQuadPoints converte os quads do domínio para o tipo do pdfcpu, mantendo a ordem P1..P4.
func toQuadPoints(quads []domain.Quad) types.QuadPoints {
	qp := make(types.QuadPoints, 0, len(quads))
	for _, q := range quads {
		qp = append(qp, types.QuadLiteral{
			P1: types.Point{X: q[0], Y: q[1]},
			P2: types.Point{X: q[2], Y: q[3]},
			P3: types.Point{X: q[4], Y: q[5]},
			P4: types.Point{X: q[6], Y: q[7]},
		})
	}
	return qp
}

// boundingBox devolve a caixa que envolve todos os pontos. /Rect de highlight e underline
// é a envoltória dos quads, que é o que os leitores esperam para hit-test.
func boundingBox(coords []float64) types.Rectangle {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for i := 0; i+1 < len(coords); i += 2 {
		minX = math.Min(minX, coords[i])
		maxX = math.Max(maxX, coords[i])
		minY = math.Min(minY, coords[i+1])
		maxY = math.Max(maxY, coords[i+1])
	}
	return types.Rectangle{LL: types.Point{X: minX, Y: minY}, UR: types.Point{X: maxX, Y: maxY}}
}

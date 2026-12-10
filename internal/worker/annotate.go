package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/color"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"openlitepdf/internal/domain"
)

// Título do autor gravado em /T. Nome fixo do app, e não do usuário: o worker não tem
// essa informação, e o pai não a passa.
const author = "OpenLitePDF"

// truncater é o que o ramo de reescrita precisa da saída além de Seek: encurtar o arquivo.
// WHY asserção de interface: io.ReadWriteSeeker não tem Truncate. Hoje a saída é sempre o
// *os.File do fd 5, que tem; uma saída sem Truncate recusa a reescrita em vez de deixar bytes
// do PDF antigo no fim do novo.
type truncater interface {
	Truncate(size int64) error
}

func init() {
	// WHY: achado A13 do spike. Com o valor padrão, o pdfcpu lê e tenta criar
	// ~/Library/Application Support/pdfcpu/config.yml dentro de NewDefaultConfiguration, e
	// dá panic se não consegue. Isso é leitura de disco fora da entrada, e o worker não
	// pode tocar nada fora dela. Fica em init para valer também nos testes deste pacote.
	model.ConfigPath = "disable"
}

// Annotate copia o PDF de in para out, valida o pedido contra a página real e anexa a
// anotação. Versão efetiva >= 1.4 recebe incremento: o original fica como prefixo exato do
// resultado (AC4.3). Versão efetiva < 1.4 não tem incremento; só é reescrita, com consentimento
// (AC4.5, AC4.6). Devolve Outcome{Rewritten: true} só quando reescreveu.
//
// WHY copiar para out antes de validar: o pdfcpu lê a MediaBox a partir de um ReadSeeker,
// e a única entrada que ele lê é a do próprio out. Assim a validação roda sobre os mesmos
// bytes que serão anexados, e não sobre uma segunda leitura que poderia divergir.
func Annotate(in io.Reader, out io.ReadWriteSeeker, req Request) (Outcome, error) {
	req, typ, err := req.normalize()
	if err != nil {
		return Outcome{}, err
	}

	ctx := context.Background()
	conf := model.NewDefaultConfiguration()
	rc, err := copiaEAbre(ctx, in, out, conf)
	if err != nil {
		return Outcome{}, err
	}
	if req.Page > rc.PageCount {
		return Outcome{}, fmt.Errorf("%w: página %d de %d", domain.ErrPageRange, req.Page, rc.PageCount)
	}

	media, err := mediaDaPagina(ctx, rc, req.Page)
	if err != nil {
		return Outcome{}, err
	}

	quads, err := domain.ParseQuads(req.Quads, media)
	if err != nil {
		return Outcome{}, err
	}
	ann := domain.Annotation{Page: req.Page, Type: typ, Quads: quads, Text: req.Text}
	if err := ann.Validate(rc.PageCount, media); err != nil {
		return Outcome{}, err
	}

	// WHY o sufixo se escolhe aqui: o ID precisa ser livre na página antes de o renderer existir,
	// porque o pdfcpu recusa ID repetido na hora de anexar (ADR 0005, Emenda 3).
	usados, err := nmsDaPagina(ctx, rc, req.Page)
	if err != nil {
		return Outcome{}, fmt.Errorf("ler /NM da página: %w", err)
	}
	nm, err := escolheNM(domain.NMLabel(domain.AnnotKeyFields(req.Page, typ, quads, req.Text)), usados)
	if err != nil {
		return Outcome{}, err
	}
	renderer, err := buildRenderer(typ, quads, req, nm)
	if err != nil {
		return Outcome{}, err
	}

	// WHY a versão efetiva e não o cabeçalho: o catálogo pode declarar /Version 1.5 num arquivo
	// com cabeçalho 1.3 (signed-v13). O PDF aceita incremento ali, então o cabeçalho sozinho não
	// decide. Version() do pdfcpu já faz o maior dos dois (xreftable.go:249).
	if rc.XRefTable.Version() < model.V14 {
		return reescreve(ctx, rc, out, req, renderer)
	}

	// Seek ao fim antes de anexar: a leitura acima deixou o cursor no meio do arquivo, e
	// um incremento escrito ali sobrescreveria o original em vez de acrescentar. Hoje o
	// WriteIncr do pdfcpu v0.16.4 também faz Seek(0, SeekEnd) (pkg/api/api.go), então esta
	// linha é defesa contra mudança de versão: a mutação que a remove não reprova teste, e
	// quem garante o AC4.3 é verificaIncremental, que confere o prefixo byte a byte.
	if _, err := out.Seek(0, io.SeekEnd); err != nil {
		return Outcome{}, fmt.Errorf("ir ao fim: %w", err)
	}
	// WHY incremento mesmo com Rewrite: incremento preserva a assinatura (AC4.10). Reescrever
	// um arquivo que não precisa invalidaria a assinatura sem ganho nenhum.
	if err := api.AddAnnotationsAsIncrement(ctx, out, []string{strconv.Itoa(req.Page)}, renderer, conf); err != nil {
		return Outcome{}, fmt.Errorf("anexar anotação: %w", err)
	}
	return Outcome{}, nil
}

// copiaEAbre copia o original para out e lê a estrutura do PDF pelo próprio out. Usado pela gravação
// e pela exclusão: as duas precisam que a validação rode sobre os bytes que serão anexados.
//
// WHY ReadAndValidate e não ReadContext: só o caminho validado preenche PageCount. Sem isso a
// contagem fica zero e toda página parece fora do documento.
func copiaEAbre(ctx context.Context, in io.Reader, out io.ReadWriteSeeker, conf *model.Configuration) (*model.Context, error) {
	// Lê um byte além do teto para detectar arquivo grande sem carregar o resto.
	n, err := io.Copy(out, io.LimitReader(in, domain.ReadCapBytes))
	if err != nil {
		return nil, fmt.Errorf("copiar entrada: %w", err)
	}
	if err := domain.CheckFileSize(n); err != nil {
		return nil, err
	}
	// Gancho de teste: no binário de produção é uma função vazia (testhook_default.go).
	afterCopyHook()

	if _, err := out.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("voltar ao início: %w", err)
	}
	rc, err := api.ReadAndValidate(ctx, out, conf)
	if err != nil {
		return nil, fmt.Errorf("ler PDF: %w", err)
	}
	return rc, nil
}

// mediaDaPagina devolve a MediaBox real da página, com origem. WHY a MediaBox e não PageDims:
// PageDims daria só largura e altura, e as coordenadas do pedido são absolutas na página.
func mediaDaPagina(ctx context.Context, rc *model.Context, page int) (domain.Rect, error) {
	pbs, err := rc.PageBoundaries(ctx, nil)
	if err != nil {
		return domain.Rect{}, fmt.Errorf("MediaBox: %w", err)
	}
	mb := pbs[page-1].MediaBox()
	if mb == nil {
		return domain.Rect{}, errors.New("página sem MediaBox")
	}
	return domain.Rect{X0: mb.LL.X, Y0: mb.LL.Y, X1: mb.UR.X, Y1: mb.UR.Y}, nil
}

// reescreve grava o PDF inteiro, com a anotação, em out. Só serve para versão efetiva < 1.4,
// onde o incremento não existe: pdfcpu recusa com "incremental writing not supported for PDF
// version < V1.4" (api/annotation.go:150).
//
// WHY a anotação entra no contexto e não num incremento: pdfcpu.AddAnnotations com incr=false
// só mexe no objeto em memória (annotation.go:988), e api.WriteContext grava o arquivo todo
// (api/api.go:169). Sem isso o pdfcpu gravaria incremento, que a versão não aceita.
func reescreve(c context.Context, rc *model.Context, out io.ReadWriteSeeker, req Request, renderer model.AnnotationRenderer) (Outcome, error) {
	// WHY a ordem das recusas: sem consentimento a resposta é a mesma para qualquer arquivo
	// antigo (AC4.5). Com consentimento, a assinatura é a única coisa que ainda pode impedir a
	// gravação, então ela vem antes de qualquer escrita.
	if !req.Rewrite {
		return Outcome{}, domain.ErrNeedRewrite
	}
	// WHY sem Force, recusa: reescrever um PDF assinado invalida a assinatura, e isso só se faz
	// com a escolha explícita do usuário (AC4.6).
	if firmado(rc.XRefTable) && !req.Force {
		return Outcome{}, domain.ErrSignatureWillBreak
	}
	tr, ok := out.(truncater)
	if !ok {
		return Outcome{}, errors.New("saída sem Truncate: não dá para reescrever o PDF")
	}

	added, err := pdfcpu.AddAnnotations(c, rc, types.IntSet{req.Page: true}, renderer, false)
	if err != nil {
		return Outcome{}, fmt.Errorf("anexar anotação: %w", err)
	}
	if !added {
		return Outcome{}, errors.New("nenhuma anotação adicionada")
	}

	// WHY Truncate antes de gravar: o out já tem a cópia do original. Sobrescrever sem encurtar
	// deixaria bytes do PDF antigo depois do fim do novo, e o arquivo ficaria corrompido.
	if err := tr.Truncate(0); err != nil {
		return Outcome{}, fmt.Errorf("zerar saída: %w", err)
	}
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		return Outcome{}, fmt.Errorf("voltar ao início da saída: %w", err)
	}
	if err := api.WriteContext(c, rc, out); err != nil {
		return Outcome{}, fmt.Errorf("gravar PDF reescrito: %w", err)
	}
	return Outcome{Rewritten: true}, nil
}

// firmado diz se o PDF tem assinatura digital, usando o que o pdfcpu já lê no AcroForm na
// validação. Duas fontes, e basta uma:
//   - SignatureExist: bit 1 de /SigFlags do AcroForm (validate/form.go:893).
//   - Signatures com Signed: campo /FT /Sig com /V (cacheSig, validate/form.go:313 e 352).
//
// WHY as duas: /SigFlags é a sinalização do documento, mas um campo assinado sem o bit ainda é
// assinatura. Não checa validade criptográfica: um PDF com assinatura quebrada continua assinado
// para o que importa aqui, que é não invalidar sem aviso.
func firmado(x *model.XRefTable) bool {
	if x.SignatureExist {
		return true
	}
	for _, porObjeto := range x.Signatures {
		for _, s := range porObjeto {
			if s.Signed {
				return true
			}
		}
	}
	return false
}

// buildRenderer monta o objeto do pdfcpu e põe o rótulo /NM = olp-<chave> (ADR 0005).
//
// WHY a chave sai dos campos reais e não de req.Date: a idempotência do save compara o que
// está no PDF, e o /NM precisa refletir a geometria que foi de fato gravada. Por isso a chave
// usa as coordenadas quantizadas pelo domínio, na mesma ordem do arquivo.
func buildRenderer(typ domain.AnnotType, quads []domain.Quad, req Request, nm string) (model.AnnotationRenderer, error) {
	// WHY a cor vem do pedido e não fixa: AC17.4. O zero value (pendente antiga) cai no amarelo
	// padrão dentro de domain.CorDestaque.RGB. Sublinhado e nota não têm cor escolhida, então o
	// normalize recusa Cor neles e a cor deles fica no padrão.
	c, ok := domain.CorDestaque(req.Cor).RGB()
	if !ok {
		return nil, fmt.Errorf("%w: %d", domain.ErrCorDestaque, req.Cor)
	}
	// WHY float32: é o tipo que o pdfcpu usa em SimpleColor; a conversão é exata para 0, 0.55, 1 etc.
	cor := &color.SimpleColor{R: float32(c.R), G: float32(c.G), B: float32(c.B)}
	// WHY nm chega pronto: quem monta a chave é domain.AnnotKeyFields (o mesmo caminho que o store
	// usa), e o sufixo de colisão é escolhido por escolheNM antes daqui.

	switch typ {
	case domain.Highlight, domain.Underline:
		coords := flatten(quads)
		qp := toQuadPoints(quads)
		box := boundingBox(coords)
		if typ == domain.Highlight {
			return model.NewHighlightAnnotation(box, 0, "", nm, req.Date, model.AnnPrint, cor,
				0, 0, 1, author, nil, nil, "", "", qp), nil
		}
		return model.NewUnderlineAnnotation(box, 0, "", nm, req.Date, model.AnnPrint, cor,
			0, 0, 1, author, nil, nil, "", "", qp), nil

	case domain.Note:
		// A nota usa Rect (ADR 0005): o mesmo retângulo que entra na chave vai para o PDF.
		rect := domain.NoteRect(quads[0])
		r := types.Rectangle{LL: types.Point{X: rect[0], Y: rect[1]}, UR: types.Point{X: rect[2], Y: rect[3]}}
		return model.NewTextAnnotation(r, 0, req.Text, nm, req.Date, model.AnnPrint, cor,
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

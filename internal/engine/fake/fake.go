// Package fake é um engine.Engine de mentira para testes da UI e da CLI.
//
// WHY existe: o motor real precisa do WASM e de PDFs de verdade. Testar a UI com ele seria
// lento e frágil. O fake deixa cada teste montar a página exata que quer (anotações, quads,
// links) e checar o que o app fez com ela. Ele não prova que o PDFium lê direito; isso é
// trabalho do adapter e dos seus testes com PDFs reais (T022).
package fake

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"strconv"
	"strings"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// Fake implementa engine.Engine. Todos os campos são configuráveis pelo teste.
type Fake struct {
	// Pages são as páginas do documento, na ordem. Página n do app é Pages[n-1].
	Pages []FakePage
	// OutlineItems é o sumário devolvido por Outline.
	OutlineItems []engine.OutlineItem
	// OpenErr é devolvido por Open; enquanto ele estiver setado, o documento não abre.
	OpenErr error
	// RenderErr é devolvido por RenderPage antes de qualquer alocação, para testar o
	// caminho de erro da UI sem precisar de uma página que falhe de verdade.
	RenderErr error
	// Calls registra cada chamada em ordem ("Open", "RenderPage:2"...). Os testes da UI
	// e da CLI usam isso para provar que o app pediu o que devia pedir.
	Calls []string

	open bool
}

// FakePage é uma página montada pelo teste.
type FakePage struct {
	Info   engine.PageInfo
	Annots []engine.AnnotInfo
	Links  []engine.Link
	// Lines é o texto da página, um item por quad. SelectionText e Search leem daqui.
	Lines []FakeLine
	// Color é a cor preenchida no render. Zero value é transparente, então testes que
	// comparam pixels devem setar uma cor explícita.
	Color color.RGBA
}

// FakeLine é um trecho de texto com o quad que o delimita.
type FakeLine struct {
	Quad domain.Quad
	Text string
}

// Garante em compilação que o fake continua cumprindo o contrato do motor.
var _ engine.Engine = (*Fake)(nil)

// Open marca o documento como aberto. Respeita ctx para espelhar o adapter real, que
// também precisa abandonar a leitura quando o usuário cancela.
func (f *Fake) Open(ctx context.Context, r io.ReadSeeker) error {
	f.Calls = append(f.Calls, "Open")
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.OpenErr != nil {
		return f.OpenErr
	}
	f.open = true
	return nil
}

// PageCount devolve o número de páginas.
func (f *Fake) PageCount() (int, error) {
	f.Calls = append(f.Calls, "PageCount")
	if !f.open {
		return 0, engine.ErrNotOpen
	}
	return len(f.Pages), nil
}

// PageInfo devolve MediaBox e rotação da página.
func (f *Fake) PageInfo(page int) (engine.PageInfo, error) {
	f.Calls = append(f.Calls, callName("PageInfo", page))
	p, err := f.page(page)
	if err != nil {
		return engine.PageInfo{}, err
	}
	return p.Info, nil
}

// RenderPage devolve uma imagem preenchida com a cor da página. O tamanho é MediaBox×Scale,
// arredondado para cima (ceil) para nunca devolver 1 px a menos que o pedido.
func (f *Fake) RenderPage(ctx context.Context, page int, opt engine.RenderOptions) (*image.RGBA, error) {
	f.Calls = append(f.Calls, callName("RenderPage", page))
	p, err := f.page(page)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.RenderErr != nil {
		return nil, f.RenderErr
	}
	box := p.Info.MediaBox.Normalize()
	w := int64(math.Ceil((box.X1 - box.X0) * opt.Scale))
	h := int64(math.Ceil((box.Y1 - box.Y0) * opt.Scale))
	// Checagem antes do make: sem ela, um MediaBox hostil reservaria memória antes de o teto valer.
	if err := domain.CheckRenderSize(w, h); err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	fillRGBA(img, p.Color)
	return img, nil
}

// Search devolve uma ocorrência por linha que contém o termo, com o retângulo da linha.
// Ignora caixa (AC3.2) como o adapter real, que usa FPDFText_FindStart sem MATCHCASE. WHY:
// se o fake fosse sensível a caixa, um teste de UI passaria com um termo que o motor real acha
// em maiúscula, e o fake deixaria de ser substituto fiel.
func (f *Fake) Search(ctx context.Context, query string) ([]engine.SearchHit, error) {
	f.Calls = append(f.Calls, "Search")
	if !f.open {
		return nil, engine.ErrNotOpen
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if query == "" {
		return nil, nil
	}
	var hits []engine.SearchHit
	for i, p := range f.Pages {
		var rects []domain.Rect
		hit := engine.SearchHit{Page: i + 1}
		for _, ln := range p.Lines {
			// WHY domain.Ocorrencias: o fake segue a mesma regra do motor real (acento, caixa, aspas,
			// hífen de fim de linha), para os testes da UI verem o que a pessoa vê (AC25.6).
			ocs := domain.Ocorrencias(ln.Text, query)
			if len(ocs) == 0 {
				continue
			}
			// WHY o trecho vem da primeira linha que casa: o fake junta as linhas da página numa
			// ocorrência só, e a UI precisa de algum texto para desenhar a lista (AC20.4). HOW em
			// runes: os índices de Ocorrencias contam runes, então "ç" e "ã" não cortam no meio.
			if len(rects) == 0 {
				rs := []rune(ln.Text)
				ini, n := ocs[0][0], ocs[0][1]
				hit.Antes = string(rs[:ini])
				hit.Termo = string(rs[ini : ini+n])
				hit.Depois = string(rs[ini+n:])
			}
			rects = append(rects, quadBounds(ln.Quad))
		}
		if len(rects) > 0 {
			hit.Rects = rects
			hits = append(hits, hit)
		}
	}
	return hits, nil
}

// Annotations devolve as anotações da página. Acima de domain.MaxAnnotsListed, corta e
// devolve engine.ErrAnnotsTruncated junto da lista parcial (AC6.12: a lista para em 10.000
// com aviso). O corte é por chamada: o teto total do documento é responsabilidade de quem
// soma as páginas.
func (f *Fake) Annotations(page int) ([]engine.AnnotInfo, error) {
	f.Calls = append(f.Calls, callName("Annotations", page))
	p, err := f.page(page)
	if err != nil {
		return nil, err
	}
	if len(p.Annots) > domain.MaxAnnotsListed {
		// Copia o prefixo para o chamador não mexer no slice do teste.
		out := make([]engine.AnnotInfo, domain.MaxAnnotsListed)
		copy(out, p.Annots[:domain.MaxAnnotsListed])
		return out, engine.ErrAnnotsTruncated
	}
	return p.Annots, nil
}

// Links devolve os links da página.
func (f *Fake) Links(page int) ([]engine.Link, error) {
	f.Calls = append(f.Calls, callName("Links", page))
	p, err := f.page(page)
	if err != nil {
		return nil, err
	}
	return p.Links, nil
}

// Outline devolve o sumário configurado.
func (f *Fake) Outline() ([]engine.OutlineItem, error) {
	f.Calls = append(f.Calls, "Outline")
	if !f.open {
		return nil, engine.ErrNotOpen
	}
	return f.OutlineItems, nil
}

// SelectionText devolve o texto dos quads pedidos, uma linha por quad achado, juntas com "\n".
// O fake casa quad exato; o adapter real casa por interseção. Quad sem linha correspondente é ignorado.
func (f *Fake) SelectionText(page int, quads []domain.Quad) (string, error) {
	f.Calls = append(f.Calls, callName("SelectionText", page))
	p, err := f.page(page)
	if err != nil {
		return "", err
	}
	var parts []string
	for _, q := range quads {
		for _, ln := range p.Lines {
			if ln.Quad == q {
				parts = append(parts, ln.Text)
				break
			}
		}
	}
	return strings.Join(parts, "\n"), nil
}

// TextQuads devolve os quads das linhas cujo retângulo cruza o retângulo formado por de e ate.
// O fake não tem caractere: usa a linha inteira como unidade, então o resultado é mais largo
// que o do adapter real. WHY aproximação aceita: o teste da UI quer saber se o app pediu e
// usou os quads certos; a precisão por caractere é provada no adapter (selection_integration).
// Ponto NaN ou infinito é ErrQuadNonFinite, o mesmo erro que o adapter devolve.
func (f *Fake) TextQuads(page int, de, ate domain.Point) ([]domain.Quad, error) {
	f.Calls = append(f.Calls, callName("TextQuads", page))
	p, err := f.page(page)
	if err != nil {
		return nil, err
	}
	if !de.Finito() || !ate.Finito() {
		return nil, fmt.Errorf("%w: ponto de arrasto", domain.ErrQuadNonFinite)
	}
	arrasto := domain.Rect{X0: de.X, Y0: de.Y, X1: ate.X, Y1: ate.Y}.Normalize()
	var out []domain.Quad
	for _, ln := range p.Lines {
		if cruza(quadBounds(ln.Quad), arrasto) {
			out = append(out, ln.Quad)
		}
	}
	return out, nil
}

// cruza diz se dois retângulos normalizados se tocam. Borda encostada conta como cruzamento,
// como em Contains: um arrasto que termina exatamente na margem da linha deve pegar a linha.
func cruza(a, b domain.Rect) bool {
	return a.X0 <= b.X1 && b.X0 <= a.X1 && a.Y0 <= b.Y1 && b.Y0 <= a.Y1
}

// Close marca o documento como fechado. Depois dele, os métodos devolvem ErrNotOpen.
func (f *Fake) Close() error {
	f.Calls = append(f.Calls, "Close")
	f.open = false
	return nil
}

// page valida o intervalo e devolve a página. Página 0 e n+1 caem aqui como ErrPageRange.
func (f *Fake) page(n int) (FakePage, error) {
	if !f.open {
		return FakePage{}, engine.ErrNotOpen
	}
	if n < 1 || n > len(f.Pages) {
		return FakePage{}, domain.ErrPageRange
	}
	return f.Pages[n-1], nil
}

// callName monta o nome da chamada com a página, para os testes conferirem a página pedida.
func callName(method string, page int) string {
	return method + ":" + strconv.Itoa(page)
}

// quadBounds devolve o retângulo mínimo que cobre os 4 pontos do quad (x1 y1 ... x4 y4).
// Quad não tem ordem garantida de canto, então varre todos os pontos.
func quadBounds(q domain.Quad) domain.Rect {
	r := domain.Rect{X0: q[0], Y0: q[1], X1: q[0], Y1: q[1]}
	for i := 0; i < 8; i += 2 {
		r.X0 = math.Min(r.X0, q[i])
		r.X1 = math.Max(r.X1, q[i])
		r.Y0 = math.Min(r.Y0, q[i+1])
		r.Y1 = math.Max(r.Y1, q[i+1])
	}
	return r
}

// fillRGBA pinta a imagem inteira com c.
func fillRGBA(img *image.RGBA, c color.RGBA) {
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i+0] = c.R
		img.Pix[i+1] = c.G
		img.Pix[i+2] = c.B
		img.Pix[i+3] = c.A
	}
}

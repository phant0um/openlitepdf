package pdfium

import (
	"fmt"
	"math"
	"strings"

	"github.com/klippa-app/go-pdfium/requests"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// SelectionText devolve o texto sob cada quad, uma linha por quad, juntas com "\n" (AC9.8a).
// WHY uma chamada por quad e não uma só: cada quad é uma linha da seleção do usuário, e
// o PDFium devolve o texto de uma caixa de cada vez; juntar aqui preserva essa separação.
//
// O prazo é o mesmo da busca e da navegação (e.deadline): uma página com texto hostil não
// pode prender o motor. Página fora do intervalo é ErrPageRange, como em PageInfo.
func (e *Engine) SelectionText(page int, quads []domain.Quad) (string, error) {
	if e.doc == "" {
		return "", engine.ErrNotOpen
	}
	n, err := e.PageCount()
	if err != nil {
		return "", err
	}
	if page < 1 || page > n {
		return "", fmt.Errorf("%w: página %d, documento tem %d", domain.ErrPageRange, page, n)
	}
	var lines []string
	err = e.deadline(func() error {
		var serr error
		lines, serr = e.selectionLines(page, quads)
		return serr
	})
	if err != nil {
		return "", err
	}
	return joinLines(lines), nil
}

// selectionLines lê o texto de cada quad na página, na ordem recebida. Carrega o text page
// uma vez e fecha sempre, como searchPage: um handle aberto vaza memória no WASM.
func (e *Engine) selectionLines(page int, quads []domain.Quad) (lines []string, err error) {
	tp, err := e.inst.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: e.pageRef(page)})
	if err != nil {
		return nil, fmt.Errorf("texto da página %d: %w", page, e.traduzCarga(err))
	}
	defer func() {
		if _, cerr := e.inst.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: tp.TextPage}); cerr != nil && err == nil {
			err = fmt.Errorf("fechar texto da página %d: %w", page, cerr)
		}
	}()

	lines = make([]string, 0, len(quads))
	for _, q := range quads {
		// WHY a caixa envolvente: o PDFium recorta texto por retângulo, não por quadrilátero.
		// Um quad inclinado ou com pontos em outra ordem vira o retângulo que o contém.
		l, t, r, b := quadBounds(q)
		res, gerr := e.inst.FPDFText_GetBoundedText(&requests.FPDFText_GetBoundedText{
			TextPage: tp.TextPage,
			Left:     l,
			Top:      t,
			Right:    r,
			Bottom:   b,
		})
		if gerr != nil {
			return nil, fmt.Errorf("texto da seleção na página %d: %w", page, gerr)
		}
		lines = append(lines, res.Text)
	}
	return lines, nil
}

// quadBounds devolve a caixa envolvente do quad em coordenadas PDF (origem embaixo): l e r
// são o menor e o maior x; b e t, o menor e o maior y. WHY min/max e não os pontos 1 e 3:
// o QuadPoints do PDF não garante ordem (há leitores que gravam o ponto superior primeiro),
// e pegar pontos fixos daria uma caixa invertida que o PDFium lê como vazia.
func quadBounds(q domain.Quad) (l, t, r, b float64) {
	l, r = math.Inf(1), math.Inf(-1)
	b, t = math.Inf(1), math.Inf(-1)
	for i := 0; i < len(q); i += 2 {
		x, y := q[i], q[i+1]
		l = math.Min(l, x)
		r = math.Max(r, x)
		b = math.Min(b, y)
		t = math.Max(t, y)
	}
	return l, t, r, b
}

// joinLines transforma as linhas cruas do PDFium no texto da seleção. Cada linha passa por
// Sanitize no modo MultiLine (C0 exceto \n e \t, DEL, C1 e bidi saem) antes de ser juntada,
// porque o texto vai para o clipboard e sai de um arquivo hostil. Linha que fica vazia
// (quad sem texto, ou só controle) é omitida: uma linha vazia no meio da seleção seria
// uma quebra inventada que o texto original não tinha.
//
// Espaço e tab no fim da linha saem. WHY: o PDFium inclui o espaço seguinte quando o glifo
// dele começa na borda direita do quad (medido em basic.pdf p2: "termo-conhecido "). No fim
// de uma linha da seleção esse espaço é artefato da caixa, não texto que o usuário marcou;
// o "\n" já faz a separação. O início da linha fica intacto, porque recuo pode ser conteúdo.
func joinLines(lines []string) string {
	kept := make([]string, 0, len(lines))
	for _, ln := range lines {
		if s := strings.TrimRight(domain.Sanitize(ln, domain.MultiLine), " \t"); s != "" {
			kept = append(kept, s)
		}
	}
	return strings.Join(kept, "\n")
}

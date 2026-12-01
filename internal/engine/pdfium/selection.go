package pdfium

import (
	"fmt"
	"math"
	"strings"

	"github.com/klippa-app/go-pdfium/references"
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

// textTolerance é a folga, em pt, ao redor do ponto do clique para achar um caractere. WHY 2 pt:
// o clique cai na caixa do glifo ou logo ao lado dele; uma folga maior pegaria o caractere
// de uma linha vizinha, e uma menor perderia o início do arrasto em entrelinhas apertadas.
const textTolerance = 2.0

// textToleranciaX é a folga horizontal dos dois pontos do arrasto. WHY larga nos dois: quem
// começa ou termina na margem de uma linha (à direita do último caractere, ou à esquerda do
// primeiro) quer a seleção até a borda da linha. Com a folga estreita o ponto cairia no espaço
// vazio (índice -1) e a linha inteira sumiria, e só o arrasto de um lado funcionaria. A folga
// vertical continua estreita, para não pegar a linha de cima ou a de baixo.
// Limitação conhecida: em layout de duas colunas, um ponto na margem de uma coluna pode pegar o
// caractere da outra coluna na mesma altura. O PDFium devolve o caractere mais próximo dentro da
// tolerância, então o da própria coluna costuma ganhar; não há fixture de duas colunas no repo.
const textToleranciaX = 1000.0

// TextQuads devolve os quads do texto entre os caracteres sob de e ate, uma caixa por linha que o
// intervalo cruza (AC8.3). Sob o ponto não há caractere: devolve vazio, sem erro, porque arrastar
// sobre margem é gesto normal e não falha.
//
// WHY índice de caractere e não retângulo: o arrasto segue a ordem do texto, então um intervalo
// de caracteres pega a linha inteira do meio e para exatamente onde o usuário soltou. Um retângulo
// cortaria o fim de cada linha intermediária pela largura do arrasto.
func (e *Engine) TextQuads(page int, de, ate domain.Point) ([]domain.Quad, error) {
	if e.doc == "" {
		return nil, engine.ErrNotOpen
	}
	if !de.Finito() || !ate.Finito() {
		return nil, fmt.Errorf("%w: ponto de arrasto", domain.ErrQuadNonFinite)
	}
	n, err := e.PageCount()
	if err != nil {
		return nil, err
	}
	if page < 1 || page > n {
		return nil, fmt.Errorf("%w: página %d, documento tem %d", domain.ErrPageRange, page, n)
	}
	var quads []domain.Quad
	err = e.deadline(func() error {
		var terr error
		quads, terr = e.textQuads(page, de, ate)
		return terr
	})
	if err != nil {
		return nil, err
	}
	return quads, nil
}

// textQuads faz a consulta no text page. Um índice -1 (nenhum caractere na tolerância) em
// qualquer ponto encerra a consulta sem quads: sem o caractere inicial ou final o intervalo não
// existe. Carrega e fecha o text page como selectionLines, pelo mesmo motivo de vazamento no WASM.
func (e *Engine) textQuads(page int, de, ate domain.Point) (quads []domain.Quad, err error) {
	tp, err := e.inst.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: e.pageRef(page)})
	if err != nil {
		return nil, fmt.Errorf("texto da página %d: %w", page, e.traduzCarga(err))
	}
	defer func() {
		if _, cerr := e.inst.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: tp.TextPage}); cerr != nil && err == nil {
			err = fmt.Errorf("fechar texto da página %d: %w", page, cerr)
		}
	}()

	ini, err := e.charAt(tp.TextPage, de)
	if err != nil || ini < 0 {
		return nil, err
	}
	fim, err := e.charAt(tp.TextPage, ate)
	if err != nil || fim < 0 {
		return nil, err
	}
	// WHY min/max: o arrasto pode ir de baixo para cima ou da direita para a esquerda; o texto
	// segue a ordem de leitura, não a do gesto.
	if fim < ini {
		ini, fim = fim, ini
	}
	cont, err := e.inst.FPDFText_CountRects(&requests.FPDFText_CountRects{
		TextPage:   tp.TextPage,
		StartIndex: ini,
		Count:      fim - ini + 1,
	})
	if err != nil {
		return nil, fmt.Errorf("retângulos da seleção na página %d: %w", page, err)
	}
	quads = make([]domain.Quad, 0, cont.Count)
	for i := 0; i < cont.Count; i++ {
		r, gerr := e.inst.FPDFText_GetRect(&requests.FPDFText_GetRect{TextPage: tp.TextPage, Index: i})
		if gerr != nil {
			return nil, fmt.Errorf("retângulo %d da seleção na página %d: %w", i, page, gerr)
		}
		// WHY rectQuad na ordem do QuadPoints: o mesmo formato que a UI manda de volta para
		// SelectionText e para o pedido de anotação, então não há conversão no meio do caminho.
		quads = append(quads, domain.Quad{r.Left, r.Bottom, r.Right, r.Bottom, r.Left, r.Top, r.Right, r.Top})
	}
	return quads, nil
}

// charAt devolve o índice do caractere sob o ponto, ou -1 quando não há nenhum na tolerância.
func (e *Engine) charAt(tp references.FPDF_TEXTPAGE, p domain.Point) (int, error) {
	res, err := e.inst.FPDFText_GetCharIndexAtPos(&requests.FPDFText_GetCharIndexAtPos{
		TextPage:   tp,
		X:          p.X,
		Y:          p.Y,
		XTolerance: textToleranciaX,
		YTolerance: textTolerance,
	})
	if err != nil {
		return 0, fmt.Errorf("caractere sob o arrasto: %w", err)
	}
	return res.CharIndex, nil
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

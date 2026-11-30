package pdfium

import (
	"fmt"
	"math"
	"strings"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// Annotations devolve as anotações da página 1-based, só para leitura: nada é executado e
// não há form fill environment (mesma regra de Links). O teto de domain.MaxAnnotsListed corta
// a lista e devolve engine.ErrAnnotsTruncated (AC6.12). WHY teto: um PDF hostil pode ter
// milhões de anotações; sem teto a lista e a memória crescem sem limite.
func (e *Engine) Annotations(page int) ([]engine.AnnotInfo, error) {
	if e.doc == "" {
		return nil, engine.ErrNotOpen
	}
	n, err := e.PageCount()
	if err != nil {
		return nil, err
	}
	if page < 1 || page > n {
		return nil, fmt.Errorf("%w: página %d, documento tem %d", domain.ErrPageRange, page, n)
	}
	var out []engine.AnnotInfo
	truncated := false
	// O prazo cobre a enumeração inteira da página (e.deadline): 10.000 anotações passam do
	// prazo de página se o PDF for pesado, e aí o motor é recuperado pelo mesmo mecanismo de
	// Links e Outline.
	err = e.deadline(func() error {
		p := e.pageRef(page)
		c, err := e.inst.FPDFPage_GetAnnotCount(&requests.FPDFPage_GetAnnotCount{Page: p})
		if err != nil {
			return fmt.Errorf("contar anotações: %w", err)
		}
		for i := 0; i < c.Count; i++ {
			// O teto checa antes de ler: só marca truncado se havia uma anotação a mais.
			if len(out) == domain.MaxAnnotsListed {
				truncated = true
				return nil
			}
			a, err := e.readAnnot(p, i, page)
			if err != nil {
				return err
			}
			out = append(out, a)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if truncated {
		return out, engine.ErrAnnotsTruncated
	}
	return out, nil
}

// readAnnot abre a anotação de índice idx em /Annots e lê os campos que a decisão de
// duplicata e de visibilidade (ADR 0005, Emenda 1) usam. WHY o índice vem em AnnotsIndex: é a
// posição em /Annots, e o desempate do painel (T016) depende dela para ordenar anotações
// com o mesmo Rect.
func (e *Engine) readAnnot(p requests.Page, idx, page int) (info engine.AnnotInfo, err error) {
	h, err := e.inst.FPDFPage_GetAnnot(&requests.FPDFPage_GetAnnot{Page: p, Index: idx})
	if err != nil {
		return info, fmt.Errorf("abrir anotação %d: %w", idx, err)
	}
	// FPDF_ANNOTATION é string no go-pdfium; o handle nulo do PDFium vira "".
	if h.Annotation == "" {
		return info, fmt.Errorf("abrir anotação %d: handle nulo", idx)
	}
	an := h.Annotation
	// O fechamento roda sempre, mesmo em erro (um handle aberto vaza memória no WASM). Erro
	// de fechamento só aparece se a leitura deu certo, para não esconder a causa original.
	defer func() {
		if _, cerr := e.inst.FPDFPage_CloseAnnot(&requests.FPDFPage_CloseAnnot{Annotation: an}); cerr != nil && err == nil {
			err = fmt.Errorf("fechar anotação %d: %w", idx, cerr)
		}
	}()

	info.Page = page
	info.AnnotsIndex = idx

	st, err := e.inst.FPDFAnnot_GetSubtype(&requests.FPDFAnnot_GetSubtype{Annotation: an})
	if err != nil {
		return info, fmt.Errorf("subtipo da anotação %d: %w", idx, err)
	}
	info.Subtype = subtypeName(st.Subtype)

	r, err := e.inst.FPDFAnnot_GetRect(&requests.FPDFAnnot_GetRect{Annotation: an})
	if err != nil {
		return info, fmt.Errorf("retângulo da anotação %d: %w", idx, err)
	}
	// Coordenadas PDF (origem embaixo), como em PageInfo e readLink.
	info.Rect = domain.Rect{X0: float64(r.Rect.Left), Y0: float64(r.Rect.Bottom), X1: float64(r.Rect.Right), Y1: float64(r.Rect.Top)}

	info.Quads, err = e.readQuads(an, idx)
	if err != nil {
		return info, err
	}

	if info.Contents, err = e.stringValue(an, "Contents", idx); err != nil {
		return info, err
	}
	if info.NM, err = e.stringValue(an, "NM", idx); err != nil {
		return info, err
	}

	fl, err := e.inst.FPDFAnnot_GetFlags(&requests.FPDFAnnot_GetFlags{Annotation: an})
	if err != nil {
		return info, fmt.Errorf("flags da anotação %d: %w", idx, err)
	}
	info.Flags = engine.AnnotFlags(fl.Flags)

	// /CA só é lido se existe: GetNumberValue sem a chave daria 0, e 0 é invisível. Sem a
	// chave, o padrão do PDF 32000-1 é opacidade 1 (normalizeCA cuida disso).
	hasCA, err := e.inst.FPDFAnnot_HasKey(&requests.FPDFAnnot_HasKey{Annotation: an, Key: "CA"})
	if err != nil {
		return info, fmt.Errorf("chave CA da anotação %d: %w", idx, err)
	}
	var ca float64
	if hasCA.HasKey {
		v, err := e.inst.FPDFAnnot_GetNumberValue(&requests.FPDFAnnot_GetNumberValue{Annotation: an, Key: "CA"})
		if err != nil {
			return info, fmt.Errorf("CA da anotação %d: %w", idx, err)
		}
		ca = float64(v.Value)
	}
	info.CA = normalizeCA(ca, hasCA.HasKey)

	hasOC, err := e.inst.FPDFAnnot_HasKey(&requests.FPDFAnnot_HasKey{Annotation: an, Key: "OC"})
	if err != nil {
		return info, fmt.Errorf("chave OC da anotação %d: %w", idx, err)
	}
	info.HasOC = hasOC.HasKey

	// /AP é lido em dois passos: a chave diz se existe, e o stream normal diz se desenha algo.
	// WHY os dois: um /AP vazio (hidden-dup-ap.pdf) tem a chave e não desenha nada, e a Emenda 2
	// o trata como invisível. Só a chave não distingue esse caso de um /AP com conteúdo.
	hasAP, err := e.inst.FPDFAnnot_HasKey(&requests.FPDFAnnot_HasKey{Annotation: an, Key: "AP"})
	if err != nil {
		return info, fmt.Errorf("chave AP da anotação %d: %w", idx, err)
	}
	info.HasAP = hasAP.HasKey
	if info.HasAP {
		ap, err := e.inst.FPDFAnnot_GetAP(&requests.FPDFAnnot_GetAP{Annotation: an, AppearanceMode: enums.FPDF_ANNOT_APPEARANCEMODE_NORMAL})
		if err != nil {
			return info, fmt.Errorf("aparência normal da anotação %d: %w", idx, err)
		}
		info.APDrawable = desenhavel(ap.Value)
	}
	return info, nil
}

// desenhavel diz se o conteúdo do stream de aparência tem algo além de espaço. WHY o NUL entra
// na lista: o PDFium devolve o stream como texto de 16 bits em alguns caminhos, e um byte zero
// entre cada caractere faria um stream vazio parecer conteúdo.
func desenhavel(conteudo string) bool {
	return strings.Trim(conteudo, " \t\r\n\f\x00") != ""
}

// readQuads lê os attachment points (QuadPoints) da anotação. Só anotações de marcação
// têm; as outras saem com nil. Cada quad vem na ordem x1,y1..x4,y4 do /QuadPoints gravado:
// o ADR 0005 exige a ordem do arquivo, então não se reordena.
func (e *Engine) readQuads(an references.FPDF_ANNOTATION, idx int) ([]domain.Quad, error) {
	cnt, err := e.inst.FPDFAnnot_CountAttachmentPoints(&requests.FPDFAnnot_CountAttachmentPoints{Annotation: an})
	if err != nil {
		return nil, fmt.Errorf("quads da anotação %d: %w", idx, err)
	}
	// Teto por anotação: um PDF hostil pode pôr milhares de quads num único highlight. Acima de
	// MaxQuads a alocação não cresce; o corte é silencioso de propósito, porque a UI já tem a
	// anotação com quads suficientes para aparecer.
	n := cnt.Count
	if n > domain.MaxQuads {
		n = domain.MaxQuads
	}
	if n == 0 {
		return nil, nil
	}
	quads := make([]domain.Quad, 0, n)
	for i := uint64(0); i < n; i++ {
		q, err := e.inst.FPDFAnnot_GetAttachmentPoints(&requests.FPDFAnnot_GetAttachmentPoints{Annotation: an, Index: i})
		if err != nil {
			return nil, fmt.Errorf("quad %d da anotação %d: %w", i, idx, err)
		}
		p := q.QuadPoints
		quads = append(quads, domain.Quad{
			float64(p.X1), float64(p.Y1),
			float64(p.X2), float64(p.Y2),
			float64(p.X3), float64(p.Y3),
			float64(p.X4), float64(p.Y4),
		})
	}
	return quads, nil
}

// stringValue lê uma chave de texto. Chave ausente vira "" (GetStringValue devolve vazio).
// O texto sai cru: sanitizar é da UI, como em OutlineItem.
func (e *Engine) stringValue(an references.FPDF_ANNOTATION, key string, idx int) (string, error) {
	v, err := e.inst.FPDFAnnot_GetStringValue(&requests.FPDFAnnot_GetStringValue{Annotation: an, Key: key})
	if err != nil {
		return "", fmt.Errorf("%s da anotação %d: %w", key, idx, err)
	}
	return v.Value, nil
}

// normalizeCA decide o valor de /CA usado por Visible. Ausente vale 1 (PDF 32000-1: opacidade
// padrão). WHY NaN, negativo e acima de 1 viram 0: são valores hostis, e tratá-los como
// invisível é o lado seguro da Emenda 1 (uma marca oculta não pode suprimir a marca nova).
func normalizeCA(v float64, has bool) float64 {
	if !has {
		return 1
	}
	if math.IsNaN(v) || v < 0 || v > 1 {
		return 0
	}
	return v
}

// subtypeName traduz o enum do PDFium para o nome PDF do subtipo. Tipo fora da tabela vira
// "Unknown": a lista continua útil e nenhuma anotação some por ter um subtipo novo.
func subtypeName(t enums.FPDF_ANNOTATION_SUBTYPE) string {
	switch t {
	case enums.FPDF_ANNOT_SUBTYPE_TEXT:
		return "Text"
	case enums.FPDF_ANNOT_SUBTYPE_LINK:
		return "Link"
	case enums.FPDF_ANNOT_SUBTYPE_FREETEXT:
		return "FreeText"
	case enums.FPDF_ANNOT_SUBTYPE_LINE:
		return "Line"
	case enums.FPDF_ANNOT_SUBTYPE_SQUARE:
		return "Square"
	case enums.FPDF_ANNOT_SUBTYPE_CIRCLE:
		return "Circle"
	case enums.FPDF_ANNOT_SUBTYPE_POLYGON:
		return "Polygon"
	case enums.FPDF_ANNOT_SUBTYPE_POLYLINE:
		return "PolyLine"
	case enums.FPDF_ANNOT_SUBTYPE_HIGHLIGHT:
		return "Highlight"
	case enums.FPDF_ANNOT_SUBTYPE_UNDERLINE:
		return "Underline"
	case enums.FPDF_ANNOT_SUBTYPE_SQUIGGLY:
		return "Squiggly"
	case enums.FPDF_ANNOT_SUBTYPE_STRIKEOUT:
		return "StrikeOut"
	case enums.FPDF_ANNOT_SUBTYPE_STAMP:
		return "Stamp"
	case enums.FPDF_ANNOT_SUBTYPE_CARET:
		return "Caret"
	case enums.FPDF_ANNOT_SUBTYPE_INK:
		return "Ink"
	case enums.FPDF_ANNOT_SUBTYPE_POPUP:
		return "Popup"
	case enums.FPDF_ANNOT_SUBTYPE_FILEATTACHMENT:
		return "FileAttachment"
	case enums.FPDF_ANNOT_SUBTYPE_SOUND:
		return "Sound"
	case enums.FPDF_ANNOT_SUBTYPE_MOVIE:
		return "Movie"
	case enums.FPDF_ANNOT_SUBTYPE_WIDGET:
		return "Widget"
	case enums.FPDF_ANNOT_SUBTYPE_SCREEN:
		return "Screen"
	case enums.FPDF_ANNOT_SUBTYPE_PRINTERMARK:
		return "PrinterMark"
	case enums.FPDF_ANNOT_SUBTYPE_TRAPNET:
		return "TrapNet"
	case enums.FPDF_ANNOT_SUBTYPE_WATERMARK:
		return "Watermark"
	case enums.FPDF_ANNOT_SUBTYPE_THREED:
		return "3D"
	case enums.FPDF_ANNOT_SUBTYPE_RICHMEDIA:
		return "RichMedia"
	case enums.FPDF_ANNOT_SUBTYPE_XFAWIDGET:
		return "XFAWidget"
	case enums.FPDF_ANNOT_SUBTYPE_REDACT:
		return "Redact"
	}
	return "Unknown"
}

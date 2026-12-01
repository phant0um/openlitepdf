package pdfium

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// Tetos da busca. WHY maxQueryRunes: busca é por termo; uma query gigante só custa CPU dentro
// do WASM, porque o PDFium compara caractere a caractere em cada página.
// WHY maxSearchHits: um termo como "a" num PDF de 10.000 páginas gera milhões de ocorrências;
// sem teto a lista e a memória crescem sem limite. O corte avisa (ErrSearchTruncated).
const (
	maxQueryRunes = 256
	maxSearchHits = 10000
)

// validQuery recusa o termo antes de qualquer chamada ao motor. Vazio (ou só espaço) não tem
// o que procurar. Controle C0/C1 e bidi (ex.: U+202E) mudam a ordem visual do texto, então um
// termo com eles pode parecer outro: Sanitize troca esses caracteres, e a diferença é a recusa.
func validQuery(q string) error {
	if strings.TrimSpace(q) == "" || utf8.RuneCountInString(q) > maxQueryRunes {
		return domain.ErrSearchQuery
	}
	if domain.Sanitize(q, domain.SingleLine) != q {
		return domain.ErrSearchQuery
	}
	return nil
}

// Search devolve uma ocorrência por entrada do resultado, em ordem de página. Busca sem
// MATCHCASE (flags 0): o PDFium ignora caixa por padrão, o que cumpre AC3.2. Página sem o termo
// não entra na lista, e termo ausente dá lista vazia sem erro (AC3.3).
func (e *Engine) Search(ctx context.Context, query string) ([]engine.SearchHit, error) {
	if e.doc == "" {
		return nil, engine.ErrNotOpen
	}
	if err := validQuery(query); err != nil {
		return nil, err
	}
	// Cancelamento do chamador é checado entre páginas. WHY não dentro do prazo da página:
	// e.deadline usa o próprio contexto e cancela a instância; o ctx do chamador só decide
	// se vale continuar a varredura.
	n, err := e.PageCount()
	if err != nil {
		return nil, err
	}
	var hits []engine.SearchHit
	for page := 1; page <= n; page++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var got []engine.SearchHit
		var over bool
		err := e.deadline(func() error {
			var serr error
			got, over, serr = e.searchPage(page, query, maxSearchHits-len(hits))
			return serr
		})
		if err != nil {
			return nil, err
		}
		hits = append(hits, got...)
		if over {
			return hits, engine.ErrSearchTruncated
		}
	}
	return hits, nil
}

// searchPage procura o termo numa página e devolve até room ocorrências. over diz que havia
// mais uma ocorrência além do room: só então o corte é real, então o aviso não sai à toa.
func (e *Engine) searchPage(page int, query string, room int) (hits []engine.SearchHit, over bool, err error) {
	tp, err := e.inst.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: e.pageRef(page)})
	if err != nil {
		return nil, false, fmt.Errorf("texto da página %d: %w", page, e.traduzCarga(err))
	}
	// O fechamento roda sempre (um handle aberto vaza memória no WASM). Erro de fechamento só
	// aparece se a busca deu certo, para não esconder a causa original.
	defer func() {
		if _, cerr := e.inst.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: tp.TextPage}); cerr != nil && err == nil {
			err = fmt.Errorf("fechar texto da página %d: %w", page, cerr)
		}
	}()

	// Flags 0 = sem MATCHCASE: o PDFium casa sem diferenciar caixa (AC3.2). StartIndex 0 começa
	// no primeiro caractere da página.
	fs, err := e.inst.FPDFText_FindStart(&requests.FPDFText_FindStart{TextPage: tp.TextPage, Find: query, Flags: 0, StartIndex: 0})
	if err != nil {
		return nil, false, fmt.Errorf("iniciar busca na página %d: %w", page, err)
	}
	defer func() {
		if _, cerr := e.inst.FPDFText_FindClose(&requests.FPDFText_FindClose{Search: fs.Search}); cerr != nil && err == nil {
			err = fmt.Errorf("fechar busca na página %d: %w", page, cerr)
		}
	}()

	for {
		next, err := e.inst.FPDFText_FindNext(&requests.FPDFText_FindNext{Search: fs.Search})
		if err != nil {
			return nil, false, fmt.Errorf("próxima ocorrência na página %d: %w", page, err)
		}
		if !next.GotMatch {
			return hits, false, nil
		}
		// O teto checa antes de ler a ocorrência: só marca corte se havia uma a mais.
		if len(hits) == room {
			return hits, true, nil
		}
		hit, err := e.readHit(tp.TextPage, fs.Search, page)
		if err != nil {
			return nil, false, err
		}
		hits = append(hits, hit)
	}
}

// readHit monta uma ocorrência: página e um rect por trecho da linha. Um termo que quebra
// linha gera mais de um rect, porque o PDFium separa a ocorrência em retângulos por linha.
func (e *Engine) readHit(tp references.FPDF_TEXTPAGE, sch references.FPDF_SCHHANDLE, page int) (engine.SearchHit, error) {
	idx, err := e.inst.FPDFText_GetSchResultIndex(&requests.FPDFText_GetSchResultIndex{Search: sch})
	if err != nil {
		return engine.SearchHit{}, fmt.Errorf("índice da ocorrência na página %d: %w", page, err)
	}
	cnt, err := e.inst.FPDFText_GetSchCount(&requests.FPDFText_GetSchCount{Search: sch})
	if err != nil {
		return engine.SearchHit{}, fmt.Errorf("tamanho da ocorrência na página %d: %w", page, err)
	}
	rc, err := e.inst.FPDFText_CountRects(&requests.FPDFText_CountRects{TextPage: tp, StartIndex: idx.Index, Count: cnt.Count})
	if err != nil {
		return engine.SearchHit{}, fmt.Errorf("retângulos da ocorrência na página %d: %w", page, err)
	}
	// O PDFium devolve -1 para índice inválido. Sem essa checagem o laço não rodaria e a
	// ocorrência sairia sem rect, o que parece achado de verdade mas não é.
	if rc.Count < 0 {
		return engine.SearchHit{}, fmt.Errorf("ocorrência com índice inválido na página %d", page)
	}
	hit := engine.SearchHit{Page: page}
	for i := 0; i < rc.Count; i++ {
		r, err := e.inst.FPDFText_GetRect(&requests.FPDFText_GetRect{TextPage: tp, Index: i})
		if err != nil {
			return engine.SearchHit{}, fmt.Errorf("retângulo da ocorrência na página %d: %w", page, err)
		}
		// Coordenadas PDF (origem embaixo), como nas outras leituras do adapter.
		hit.Rects = append(hit.Rects, domain.Rect{X0: r.Left, Y0: r.Bottom, X1: r.Right, Y1: r.Top})
	}
	return hit, nil
}

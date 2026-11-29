package pdfium

import (
	"context"
	"fmt"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// Tetos da navegação. WHY: outline circular ou gigante travaria a UI, e um PDF hostil pode
// ter milhares de links numa página. O teto corta e avisa (ErrOutlineTruncated,
// ErrLinksTruncated) em vez de falhar, para a parte já lida continuar útil.
const (
	maxOutlineItems = 10000
	maxOutlineDepth = 64
	maxLinksPerPage = domain.MaxAnnotsListed
)

// walkGuard guarda o estado de uma enumeração de outline: quais bookmarks já entraram,
// quantos entraram e se algum corte aconteceu. WHY separado do Engine: é lógica pura,
// testável sem WASM (pdfium_test.go).
type walkGuard struct {
	seen      map[string]bool
	items     int
	truncated bool
}

func newWalkGuard() *walkGuard {
	return &walkGuard{seen: make(map[string]bool)}
}

// admit diz se um bookmark entra na lista. Handle já visto é ciclo: corta sem marcar
// truncado, porque aquele nó já saiu por outro caminho e nada se perdeu. Ao bater o teto
// de itens, corta e marca truncado, porque aí sim há conteúdo que ficou de fora.
func (g *walkGuard) admit(handle string) bool {
	if g.seen[handle] {
		return false
	}
	if g.items >= maxOutlineItems {
		g.truncated = true
		return false
	}
	g.seen[handle] = true
	g.items++
	return true
}

// tooDeep corta a descida quando a profundidade chega ao teto. Profundidade 0 são os
// itens do topo; o teto de 64 níveis passa de qualquer sumário real.
func (g *walkGuard) tooDeep(depth int) bool {
	if depth >= maxOutlineDepth {
		g.truncated = true
		return true
	}
	return false
}

// actionKindOf traduz o tipo de ação do PDFium para o tipo do domínio. O PDFium junta
// JavaScript, Named, SubmitForm e ImportData sob UNSUPPORTED, então aqui todos viram
// ActionUnknown. Para a allowlist basta: só GoTo e URI acionam (domain.DecideAction). Se a
// CLI precisar distinguir JavaScript de Named, a informação vem de outra fonte (limite registrado).
func actionKindOf(t enums.FPDF_ACTION_ACTION) domain.ActionKind {
	switch t {
	case enums.FPDF_ACTION_ACTION_GOTO:
		return domain.ActionGoTo
	case enums.FPDF_ACTION_ACTION_URI:
		return domain.ActionURI
	case enums.FPDF_ACTION_ACTION_REMOTEGOTO:
		return domain.ActionGoToR
	case enums.FPDF_ACTION_ACTION_LAUNCH:
		return domain.ActionLaunch
	case enums.FPDF_ACTION_ACTION_EMBEDDEDGOTO:
		return domain.ActionGoToE
	}
	return domain.ActionUnknown
}

// deadline roda fn sob o prazo de pageTimeout(), com o mesmo mecanismo de RenderPage.
// WHY: enumerar sumário ou links de um PDF hostil pode não acabar nunca. O prazo cancela
// instCancel (o wazero só observa o ctx dado a ele), a instância cai, e a próxima chamada
// passa por ensure e sobe outra. Estouro vira ErrWorkerTimeout: o tipo próprio para
// "motor não respondeu", porque ErrRenderTimeout fala em renderização de página.
func (e *Engine) deadline(fn func() error) error {
	cancelInst := e.instCancel
	rctx, cancel := context.WithTimeout(context.Background(), pageTimeout())
	defer cancel()
	stop := context.AfterFunc(rctx, cancelInst)
	err := fn()
	// Ordem igual à de RenderPage: stop antes de ler rctx.Err, para o Err refletir o
	// que houve durante a enumeração.
	stop()
	if err != nil && rctx.Err() != nil {
		return fmt.Errorf("%w: enumeração passou de %s", domain.ErrWorkerTimeout, pageTimeout())
	}
	return err
}

// Outline devolve a árvore de bookmarks com títulos crus e páginas 1-based. Item sem
// destino (ou com destino inválido) continua na lista com Page 0: aparece no sumário mas
// não navega. Título não é sanitizado aqui (ver o comentário de OutlineItem em engine.go).
func (e *Engine) Outline() ([]engine.OutlineItem, error) {
	if e.doc == "" {
		return nil, engine.ErrNotOpen
	}
	n, err := e.PageCount()
	if err != nil {
		return nil, err
	}
	g := newWalkGuard()
	var items []engine.OutlineItem
	err = e.deadline(func() error {
		var werr error
		items, werr = e.walkOutline(nil, 0, n, g)
		return werr
	})
	if err != nil {
		return nil, err
	}
	if g.truncated {
		return items, engine.ErrOutlineTruncated
	}
	return items, nil
}

// walkOutline lista os irmãos a partir do primeiro filho de parent (nil = topo).
func (e *Engine) walkOutline(parent *references.FPDF_BOOKMARK, depth, n int, g *walkGuard) ([]engine.OutlineItem, error) {
	if g.tooDeep(depth) {
		return nil, nil
	}
	first, err := e.inst.FPDFBookmark_GetFirstChild(&requests.FPDFBookmark_GetFirstChild{Document: e.doc, Bookmark: parent})
	if err != nil {
		return nil, fmt.Errorf("primeiro bookmark: %w", err)
	}
	var items []engine.OutlineItem
	for cur := first.Bookmark; cur != nil; {
		if !g.admit(string(*cur)) {
			break
		}
		item, err := e.outlineItem(*cur, depth, n, g)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
		next, err := e.inst.FPDFBookmark_GetNextSibling(&requests.FPDFBookmark_GetNextSibling{Document: e.doc, Bookmark: *cur})
		if err != nil {
			return nil, fmt.Errorf("próximo bookmark: %w", err)
		}
		cur = next.Bookmark
	}
	return items, nil
}

// outlineItem monta um item e desce para os filhos dele.
func (e *Engine) outlineItem(bm references.FPDF_BOOKMARK, depth, n int, g *walkGuard) (engine.OutlineItem, error) {
	title, err := e.inst.FPDFBookmark_GetTitle(&requests.FPDFBookmark_GetTitle{Bookmark: bm})
	if err != nil {
		return engine.OutlineItem{}, fmt.Errorf("título do bookmark: %w", err)
	}
	page, err := e.bookmarkPage(bm, n)
	if err != nil {
		return engine.OutlineItem{}, err
	}
	children, err := e.walkOutline(&bm, depth+1, n, g)
	if err != nil {
		return engine.OutlineItem{}, err
	}
	return engine.OutlineItem{Title: title.Title, Page: page, Children: children}, nil
}

// bookmarkPage acha a página do destino do bookmark. Tenta o destino direto e, sem ele,
// a ação GoTo: PDFs montam bookmark das duas formas.
func (e *Engine) bookmarkPage(bm references.FPDF_BOOKMARK, n int) (int, error) {
	d, err := e.inst.FPDFBookmark_GetDest(&requests.FPDFBookmark_GetDest{Document: e.doc, Bookmark: bm})
	if err != nil {
		return 0, fmt.Errorf("destino do bookmark: %w", err)
	}
	if d.Dest != nil {
		return e.destPage(d.Dest, n)
	}
	a, err := e.inst.FPDFBookmark_GetAction(&requests.FPDFBookmark_GetAction{Bookmark: bm})
	if err != nil {
		return 0, fmt.Errorf("ação do bookmark: %w", err)
	}
	if a.Action == nil {
		return 0, nil
	}
	return e.gotoPage(*a.Action, n)
}

// gotoPage devolve a página de uma ação só quando ela é GoTo interno. Qualquer outro tipo
// dá 0: no sumário, um Launch ou URI não é navegação interna.
func (e *Engine) gotoPage(act references.FPDF_ACTION, n int) (int, error) {
	t, err := e.inst.FPDFAction_GetType(&requests.FPDFAction_GetType{Action: act})
	if err != nil {
		return 0, fmt.Errorf("tipo da ação: %w", err)
	}
	if actionKindOf(t.Type) != domain.ActionGoTo {
		return 0, nil
	}
	d, err := e.inst.FPDFAction_GetDest(&requests.FPDFAction_GetDest{Document: e.doc, Action: act})
	if err != nil {
		return 0, fmt.Errorf("destino da ação: %w", err)
	}
	return e.destPage(d.Dest, n)
}

// destPage traduz um destino em página 1-based. Destino nil ou índice fora do documento
// dá 0: um PDF hostil não pode mandar a UI para página inexistente.
func (e *Engine) destPage(dest *references.FPDF_DEST, n int) (int, error) {
	if dest == nil {
		return 0, nil
	}
	idx, err := e.inst.FPDFDest_GetDestPageIndex(&requests.FPDFDest_GetDestPageIndex{Document: e.doc, Dest: *dest})
	if err != nil {
		return 0, fmt.Errorf("página do destino: %w", err)
	}
	// O PDFium é 0-based e devolve -1 quando o destino não aponta página válida.
	if idx.Index < 0 || idx.Index >= n {
		return 0, nil
	}
	return idx.Index + 1, nil
}

// Links devolve os links clicáveis da página 1-based, com a ação já classificada. Nada é
// executado: não há form fill environment, nem FORM_DoDocumentOpenAction, nem
// FORM_DoPageAAction (AC6.6). Só leitura de handles. /OpenAction e /AA da página não entram
// aqui: não são links clicáveis, e DecideAction os trata como ignorados.
func (e *Engine) Links(page int) ([]engine.Link, error) {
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
	var links []engine.Link
	truncated := false
	err = e.deadline(func() error {
		p := e.pageRef(page)
		start := 0
		for {
			en, err := e.inst.FPDFLink_Enumerate(&requests.FPDFLink_Enumerate{Page: p, StartPos: start})
			if err != nil {
				return fmt.Errorf("enumerar links: %w", err)
			}
			if en.Link == nil {
				return nil
			}
			// O teto checa antes de ler o link: só marca truncado se havia um link a mais.
			if len(links) == maxLinksPerPage {
				truncated = true
				return nil
			}
			l, err := e.readLink(*en.Link, n)
			if err != nil {
				return err
			}
			links = append(links, l)
			if en.NextStartPos == nil {
				return nil
			}
			start = *en.NextStartPos
		}
	})
	if err != nil {
		return nil, err
	}
	if truncated {
		return links, engine.ErrLinksTruncated
	}
	return links, nil
}

// readLink preenche Rect e a ação de um link. Ação tem precedência sobre destino, como no
// PDF (um Link tem /A ou /Dest). Link sem nenhum dos dois não aciona nada: ActionUnknown.
func (e *Engine) readLink(lk references.FPDF_LINK, n int) (engine.Link, error) {
	var out engine.Link
	r, err := e.inst.FPDFLink_GetAnnotRect(&requests.FPDFLink_GetAnnotRect{Link: lk})
	if err != nil {
		return out, fmt.Errorf("retângulo do link: %w", err)
	}
	if r.Rect != nil {
		// Coordenadas PDF (origem embaixo), como em PageInfo.
		out.Rect = domain.Rect{X0: float64(r.Rect.Left), Y0: float64(r.Rect.Bottom), X1: float64(r.Rect.Right), Y1: float64(r.Rect.Top)}
	}
	a, err := e.inst.FPDFLink_GetAction(&requests.FPDFLink_GetAction{Link: lk})
	if err != nil {
		return out, fmt.Errorf("ação do link: %w", err)
	}
	if a.Action != nil {
		return out, e.fillAction(&out, *a.Action, n)
	}
	d, err := e.inst.FPDFLink_GetDest(&requests.FPDFLink_GetDest{Document: e.doc, Link: lk})
	if err != nil {
		return out, fmt.Errorf("destino do link: %w", err)
	}
	if d.Dest == nil {
		out.Kind = domain.ActionUnknown
		return out, nil
	}
	out.Kind = domain.ActionGoTo
	out.DestPage, err = e.destPage(d.Dest, n)
	return out, err
}

// fillAction preenche Kind, URI e DestPage conforme o tipo. Só GoTo lê destino e só URI
// lê o caminho. Launch, GoToR e GoToE não têm leitura aqui: nunca se abre arquivo nem
// processo (AC6.6), então nem o caminho do arquivo é lido.
func (e *Engine) fillAction(out *engine.Link, act references.FPDF_ACTION, n int) error {
	t, err := e.inst.FPDFAction_GetType(&requests.FPDFAction_GetType{Action: act})
	if err != nil {
		return fmt.Errorf("tipo da ação: %w", err)
	}
	out.Kind = actionKindOf(t.Type)
	switch out.Kind {
	case domain.ActionGoTo:
		d, err := e.inst.FPDFAction_GetDest(&requests.FPDFAction_GetDest{Document: e.doc, Action: act})
		if err != nil {
			return fmt.Errorf("destino da ação: %w", err)
		}
		out.DestPage, err = e.destPage(d.Dest, n)
		return err
	case domain.ActionURI:
		u, err := e.inst.FPDFAction_GetURIPath(&requests.FPDFAction_GetURIPath{Document: e.doc, Action: act})
		if err != nil {
			return fmt.Errorf("URI da ação: %w", err)
		}
		if u.URIPath != nil {
			out.URI = *u.URIPath
		}
	}
	return nil
}

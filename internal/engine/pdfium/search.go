package pdfium

import (
	"context"
	"fmt"
	"strings"
	"unicode"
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

// Search devolve uma ocorrência por entrada do resultado, em ordem de página. A busca ignora
// caixa (AC3.2), acento, aspas tipográficas e hífen de fim de linha (spec 006): o termo e o texto
// passam por domain.Normaliza. Página sem o termo não entra na lista, e termo ausente dá lista
// vazia sem erro (AC3.3).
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

	// WHY contar uma vez por página: o total limita a leitura do texto e a janela do trecho de cada
	// ocorrência, e é o mesmo para todas as ocorrências da página.
	cc, err := e.inst.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: tp.TextPage})
	if err != nil {
		return nil, false, fmt.Errorf("caracteres da página %d: %w", page, err)
	}
	if cc.Count <= 0 {
		return nil, false, nil
	}
	// WHY o texto inteiro e não FPDFText_FindStart: a busca do PDFium não tira acento, não junta a
	// palavra partida no fim da linha e não iguala aspas curvas e retas (sonda da spec 006). Lida a
	// página uma vez, a normalização e a busca rodam em Go (domain.Ocorrencias, AC25.1).
	txt, err := e.inst.FPDFText_GetText(&requests.FPDFText_GetText{TextPage: tp.TextPage, StartIndex: 0, Count: cc.Count})
	if err != nil {
		return nil, false, fmt.Errorf("texto da página %d: %w", page, err)
	}
	for _, oc := range domain.Ocorrencias(txt.Text, query) {
		// WHY pular a ocorrência fora da página: o índice vem do texto em runes, e o PDFium conta
		// caracteres. Os dois só divergem com caractere fora do plano básico (emoji, por exemplo).
		// Pedir retângulos fora da faixa faria o motor devolver -1 e derrubar a busca inteira.
		if oc[0]+oc[1] > cc.Count {
			continue
		}
		// O teto checa antes de ler a ocorrência: só marca corte se havia uma a mais.
		if len(hits) == room {
			return hits, true, nil
		}
		hit, err := e.readHit(tp.TextPage, page, cc.Count, oc[0], oc[1])
		if err != nil {
			return nil, false, err
		}
		hits = append(hits, hit)
	}
	return hits, false, nil
}

// readHit monta uma ocorrência que começa no caractere ini e tem n caracteres: página e um rect
// por trecho da linha. Um termo que quebra linha gera mais de um rect, porque o PDFium separa a
// faixa em retângulos por linha.
func (e *Engine) readHit(tp references.FPDF_TEXTPAGE, page, total, ini, n int) (engine.SearchHit, error) {
	rc, err := e.inst.FPDFText_CountRects(&requests.FPDFText_CountRects{TextPage: tp, StartIndex: ini, Count: n})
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
	if j, ok := janelaTrecho(ini, n, total, domain.ContextoBusca); ok {
		if hit.Antes, err = e.textoTrecho(tp, j.antesIni, j.antesN, true); err != nil {
			return engine.SearchHit{}, fmt.Errorf("texto antes da ocorrência na página %d: %w", page, err)
		}
		if hit.Termo, err = e.textoTrecho(tp, ini, n, false); err != nil {
			return engine.SearchHit{}, fmt.Errorf("texto da ocorrência na página %d: %w", page, err)
		}
		if hit.Depois, err = e.textoTrecho(tp, j.depoisIni, j.depoisN, true); err != nil {
			return engine.SearchHit{}, fmt.Errorf("texto depois da ocorrência na página %d: %w", page, err)
		}
	}
	return hit, nil
}

// janela guarda os índices do texto antes e depois de uma ocorrência.
type janela struct {
	antesIni, antesN, depoisIni, depoisN int
}

// janelaTrecho calcula onde ler o texto em volta de uma ocorrência que começa em inicio e tem
// tamanho caracteres, numa página de total caracteres. Cada lado tem até contexto caracteres.
// HOW: o lado de antes começa em inicio-contexto, preso em 0; o de depois termina em
// fim+contexto, preso em total. Assim o trecho nunca atravessa para outra página (AC20.1).
// WHY ok falso para índice estranho: o índice vem do PDFium lendo arquivo hostil. Uma janela
// fora de [0, total] pediria texto fora da página; sem janela, a ocorrência fica sem trecho,
// mas continua com página e retângulos (o salto funciona).
func janelaTrecho(inicio, tamanho, total, contexto int) (janela, bool) {
	if inicio < 0 || tamanho <= 0 || total <= 0 || contexto < 0 || inicio > total-tamanho {
		return janela{}, false
	}
	fim := inicio + tamanho
	ai := max(0, inicio-contexto)
	df := min(total, fim+contexto)
	return janela{antesIni: ai, antesN: inicio - ai, depoisIni: fim, depoisN: df - fim}, true
}

// textoTrecho lê n caracteres a partir de ini e saneia o texto. n zero devolve vazio sem chamar
// o motor. WHY Sanitize aqui, no adapter: o texto do PDF pode trazer controle bidi (U+202E) ou
// quebra de linha; saneado na origem, nenhuma tela recebe o texto cru (AC20.2).
// bordas diz se o espaço das pontas conta: vale para Antes e Depois, não para o Termo.
func (e *Engine) textoTrecho(tp references.FPDF_TEXTPAGE, ini, n int, bordas bool) (string, error) {
	if n <= 0 {
		return "", nil
	}
	r, err := e.inst.FPDFText_GetText(&requests.FPDFText_GetText{TextPage: tp, StartIndex: ini, Count: n})
	if err != nil {
		return "", err
	}
	txt := hifenVisivel(r.Text)
	if bordas {
		return saneiaComBordas(txt), nil
	}
	return domain.Sanitize(txt, domain.SingleLine), nil
}

// hifenVisivel troca o U+FFFE, que o PDFium põe no lugar do hífen de fim de linha, por "-"
// (AC26.1). WHY "-" e não juntar a palavra: o trecho mostra o que está impresso na Página, e lá
// há um hífen. WHY antes do Sanitize: U+FFFE não é controle nem bidi, então o Sanitize o deixa
// passar, e a lista desenharia um caractere inválido no meio da palavra.
func hifenVisivel(s string) string {
	return strings.ReplaceAll(s, string(rune(0xFFFE)), "-")
}

// saneiaComBordas saneia o texto e devolve um espaço em cada ponta que tinha espaço ou quebra.
// WHY: Sanitize em SingleLine apara as pontas, e a lista junta Antes + Termo + Depois. Sem o
// espaço, "termo-conhecido" e "na pagina" virariam "termo-conhecidona pagina". Só um espaço volta,
// nunca o caractere original: uma quebra ou um tab da ponta também viram espaço, como no meio.
func saneiaComBordas(raw string) string {
	meio := domain.Sanitize(raw, domain.SingleLine)
	rs := []rune(raw)
	if len(rs) == 0 {
		return meio
	}
	ini, fim := unicode.IsSpace(rs[0]), unicode.IsSpace(rs[len(rs)-1])
	if meio == "" {
		// Só espaço ou controle: no máximo um espaço, que ainda separa o termo do vizinho.
		if ini || fim {
			return " "
		}
		return ""
	}
	if ini {
		meio = " " + meio
	}
	if fim {
		meio += " "
	}
	return meio
}

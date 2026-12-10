// Package engine é a fronteira entre o app e o motor de PDF. O app fala só com esta
// interface; o motor real (go-pdfium em WASM, T022) e o fake (engine/fake) ficam atrás dela.
//
// WHY a interface não tem nenhum tipo do go-pdfium: se um tipo do motor vazasse para cá,
// o app passaria a depender do motor e o fake deixaria de ser substituto fiel. O adapter
// traduz tudo para os tipos deste pacote e de domain.
//
// Uma instância de Engine = um Documento aberto. Para abrir outro arquivo, use outra instância.
// WHY: o motor guarda estado do documento (páginas carregadas, memória); misturar dois
// documentos numa instância tornaria o teto de memória e o timeout impossíveis de atribuir.
package engine

import (
	"context"
	"errors"
	"image"
	"io"

	"openlitepdf/internal/domain"
)

// ErrNotOpen é devolvido por qualquer método antes de Open com sucesso (ou depois de Close).
var ErrNotOpen = errors.New("documento não aberto")

// ErrAnnotsTruncated avisa que Annotations cortou a lista no teto de domain.MaxAnnotsListed.
// WHY é aviso e não falha: AC6.12 diz que a lista para em 10.000 com aviso. Um erro fatal
// esconderia as 10.000 anotações já enumeradas; o chamador mostra o aviso e segue com a lista parcial.
var ErrAnnotsTruncated = errors.New("lista de anotações cortada no teto")

// ErrLinksTruncated avisa que Links cortou a página no teto de domain.MaxAnnotsListed.
// WHY aviso e não falha, como em ErrAnnotsTruncated: os links já lidos continuam clicáveis.
var ErrLinksTruncated = errors.New("lista de links cortada no teto")

// ErrSearchTruncated avisa que Search cortou a lista no teto de maxSearchHits do adapter.
// WHY aviso e não falha, como nos outros Truncated: as ocorrências já achadas continuam navegáveis.
var ErrSearchTruncated = errors.New("lista de resultados da busca cortada no teto")

// ErrOutlineTruncated avisa que Outline cortou o sumário no teto de itens ou de
// profundidade. WHY aviso: o sumário parcial ainda navega; um erro esconderia tudo.
var ErrOutlineTruncated = errors.New("sumário cortado no teto")

// PageInfo descreve a página já com rotação aplicada.
//
// Desvio do plano: plan.md não lista PageInfo, mas a T016 ordena "em coordenadas já
// rotacionadas". O painel e o render precisam de MediaBox e Rotation; sem isto cada um
// reimplementaria a rotação.
type PageInfo struct {
	MediaBox domain.Rect
	// Rotation é 0, 90, 180 ou 270 (o /Rotate do PDF, já normalizado pelo adapter).
	Rotation int
}

// RenderOptions controla o raster de uma página.
type RenderOptions struct {
	// Scale é o fator sobre o MediaBox em pontos. 1.0 = 72 dpi.
	Scale float64
	// Annotations liga o desenho das anotações (no PDFium, FPDF_ANNOT).
	Annotations bool
	// Print liga o modo de impressão do PDFium (FPDF_PRINTING), conforme ADR 0008. Esse ADR
	// ainda está "Proposto"; a regra de quais anotações saem na impressão cabe ao motor.
	Print bool
	// Esconder lista anotações (chave canônica do app) que o render deixa de pintar, sem tocar no
	// documento. Vazia = render normal. WHY campo e não método novo: a UI já chama RenderPage, e a
	// lista vazia mantém o comportamento de hoje sem mudar a assinatura da interface.
	Esconder []domain.KeyFields
}

// SearchHit é uma OCORRÊNCIA do termo, não uma página: a mesma página pode ter várias. Rects
// são os retângulos dessa ocorrência; um termo que quebra linha gera mais de um rect.
// WHY por ocorrência: a navegação de busca salta para cada uma; agrupar por página perderia a posição.
type SearchHit struct {
	Page  int
	Rects []domain.Rect
	// Antes, Termo e Depois são o texto em volta da ocorrência, para a lista do painel de busca
	// (AC20.1). Termo tem a caixa do PDF, não a do termo buscado. Antes e Depois têm até
	// domain.ContextoBusca caracteres e não atravessam para outra página. Os três já chegam
	// saneados (domain.Sanitize, SingleLine): o texto vem de arquivo hostil.
	Antes  string
	Termo  string
	Depois string
}

// AnnotFlags são os bits de /F de uma anotação (PDF 32000-1 §12.5.3, Table 165).
type AnnotFlags uint32

const (
	// FlagInvisible é o bit 1 (valor 1): anotação desconhecida pelo leitor não aparece.
	FlagInvisible AnnotFlags = 1 << 0
	// FlagHidden é o bit 2 (valor 2): anotação oculta, não desenhada nem impressa.
	FlagHidden AnnotFlags = 1 << 1
	// FlagPrint é o bit 3 (valor 4): anotação deve sair na impressão.
	FlagPrint AnnotFlags = 1 << 2
	// FlagNoView é o bit 6 (valor 32): anotação não aparece na tela.
	FlagNoView AnnotFlags = 1 << 5
)

// minVisibleCA é o limiar de /CA da Emenda 1 do ADR 0005: opacidade abaixo de 0,1 conta como invisível.
const minVisibleCA = 0.1

// AnnotInfo é uma anotação lida da página, com os campos que a decisão de duplicata precisa.
//
// Subtype é o /Subtype do PDF ("Highlight", "Text", "Square"...), não o tipo do domínio.
// WHY: anotações externas podem ser de tipos que o domínio não modela, e a chave de
// duplicata (ADR 0005) compara o subtipo como string.
//
// CA: o adapter deve preencher 1.0 quando /CA estiver ausente, que é o default do PDF.
// WHY: o zero value de float64 é 0, e 0 seria lido como anotação invisível.
type AnnotInfo struct {
	Page        int
	AnnotsIndex int
	Subtype     string
	Rect        domain.Rect
	Quads       []domain.Quad
	Contents    string
	NM          string
	Flags       AnnotFlags
	CA          float64
	HasOC       bool
	// HasAP diz se a chave /AP existe no dicionário da anotação.
	HasAP bool
	// APDrawable diz se o stream /AP normal tem conteúdo que não é só espaço. Só faz sentido
	// com HasAP; sem /AP fica false.
	APDrawable bool
}

// Visible diz se a anotação conta como visível para a decisão de duplicata.
//
// Segue ADR 0005, Emenda 1 (2026-11-17): Invisible, Hidden ou NoView; /OC presente; /CA < 0,1;
// Rect com área 0. Emenda 2 (2026-11-30) trata /AP:
//   - /AP presente sem conteúdo desenhável é invisível (Emenda 1). O negativo é
//     testdata/hidden-dup-ap.pdf.
//   - /AP ausente é invisível, exceto em Highlight, Underline e Text. O pdfcpu v0.16.4 grava
//     essas três sem /AP, e o leitor sintetiza a aparência. Sem a exceção, a marca do próprio
//     app nunca contaria como duplicata e o AC4.15 ficaria impossível. A T037 provou o caso
//     renderizando a anotação sem /AP com o PDFium.
//
// WHY tratar como invisível o que não dá para provar visível: a Emenda deixa a dúvida para
// o lado seguro. Se uma marca oculta fosse tratada como visível, o app suprimiria uma
// anotação nova por causa de uma duplicata que o leitor nem mostra.
func (a AnnotInfo) Visible() bool {
	if a.Flags&(FlagInvisible|FlagHidden|FlagNoView) != 0 {
		return false
	}
	if a.HasOC {
		return false
	}
	// WHY a negação de >= e > e não < e <=: NaN é falso em qualquer comparação com número. Com
	// "a.CA < minVisibleCA", um /CA NaN passava como opaco; com "área <= 0", um Rect NaN também.
	// Escrito pela negação do lado seguro, NaN cai em invisível, como a Emenda 1 manda na dúvida.
	if !(a.CA >= minVisibleCA) {
		return false
	}
	if !(rectArea(a.Rect) > 0) {
		return false
	}
	return a.aparenciaVisivel()
}

// aparenciaVisivel aplica a regra de /AP da Emenda 2. Com /AP, vale o conteúdo desenhável.
// Sem /AP, só os subtipos que o leitor desenha sozinho contam como visíveis.
func (a AnnotInfo) aparenciaVisivel() bool {
	if a.HasAP {
		return a.APDrawable
	}
	switch a.Subtype {
	case "Highlight", "Underline", "Text":
		return true
	}
	return false
}

// rectArea usa Normalize porque o Rect lido pode vir com X1<X0 ou Y1<Y0; sem normalizar,
// a área sairia negativa e uma anotação real seria tomada por área zero.
func rectArea(r domain.Rect) float64 {
	n := r.Normalize()
	return (n.X1 - n.X0) * (n.Y1 - n.Y0)
}

// KeyFields monta os campos da chave de duplicata (ADR 0005).
//
// Highlight e Underline usam QuadPoints na ordem gravada; as demais usam o Rect.
// WHY a ordem gravada e não a normalizada: a forma canônica do ADR 0005 pega os pontos
// na ordem do arquivo, e reordená-los mudaria a chave de uma anotação igual.
func (a AnnotInfo) KeyFields() domain.KeyFields {
	coords := []float64{a.Rect.X0, a.Rect.Y0, a.Rect.X1, a.Rect.Y1}
	if a.Subtype == "Highlight" || a.Subtype == "Underline" {
		coords = flattenQuads(a.Quads)
	}
	return domain.KeyFields{Page: a.Page, Subtype: a.Subtype, Coords: coords, Text: a.Contents}
}

// flattenQuads achata os quads em uma lista de coordenadas, mantendo a ordem de cada quad.
func flattenQuads(qs []domain.Quad) []float64 {
	out := make([]float64, 0, len(qs)*8)
	for _, q := range qs {
		out = append(out, q[:]...)
	}
	return out
}

// Link é um link clicável da página. Kind diz o que o clique faz; URI e DestPage são
// preenchidos conforme o Kind (domain.DecideAction decide se a URI pode ser aberta).
type Link struct {
	Rect     domain.Rect
	Kind     domain.ActionKind
	URI      string
	DestPage int
}

// OutlineItem é um item do sumário (bookmarks). Title vem cru do PDF.
// WHY cru: o sanitizador (domain/sanitize.go) é da UI e da CLI, que sabem onde o texto
// vai aparecer. Se o engine já sanitizasse, a CLI receberia um texto diferente do arquivo.
type OutlineItem struct {
	Title    string
	Page     int
	Children []OutlineItem
}

// Engine é o contrato do motor. Páginas são 1-based, como no resto do app (ADR 0005).
// Páginas fora do intervalo devolvem domain.ErrPageRange.
type Engine interface {
	// Open lê o documento. O adapter copia o conteúdo para memória com teto (T022), porque
	// o motor precisa de bytes contíguos e um io.ReadSeeker não cabe nele direto.
	Open(ctx context.Context, r io.ReadSeeker) error
	PageCount() (int, error)
	PageInfo(page int) (PageInfo, error)
	// RenderPage chama domain.CheckRenderSize antes de alocar a imagem e respeita ctx.
	// WHY antes de alocar: w*h pode ser enorme por causa de um MediaBox hostil; a checagem
	// precisa vir antes da alocação para o processo não tentar reservar a memória primeiro.
	RenderPage(ctx context.Context, page int, opt RenderOptions) (*image.RGBA, error)
	Search(ctx context.Context, query string) ([]SearchHit, error)
	Annotations(page int) ([]AnnotInfo, error)
	Links(page int) ([]Link, error)
	Outline() ([]OutlineItem, error)
	// SelectionText devolve o texto sob as quads, uma linha por quad, separadas por "\n" (AC9.8).
	SelectionText(page int, quads []domain.Quad) (string, error)
	// TextQuads devolve os quads dos caracteres entre de e ate (arrasto de seleção, AC8.3), um
	// por linha de texto que o intervalo cruza. Lista vazia, sem erro, quando nenhum caractere
	// está sob os dois pontos: área sem texto não é falha.
	// WHY o motor responde e não a UI: só o motor sabe onde cada caractere está na página.
	TextQuads(page int, de, ate domain.Point) ([]domain.Quad, error)
	Close() error
}

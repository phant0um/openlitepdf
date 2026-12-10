// Package anotacoes monta as linhas de Anotações (o painel da UI e o export da CLI, T106) a partir
// do motor e das pendentes. Não importa Gio nem internal/ui: a CLI headless reusa a mesma montagem.
//
// WHY um pacote e não a UI exportando: a montagem é regra de dado (ordem, trecho, teto), não de
// tela. Se ficasse em internal/ui, a CLI importaria a janela para gerar um Markdown.
package anotacoes

import (
	"errors"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// Leitura devolve o texto sob os quads de uma página. É o SelectionText do motor, injetado como
// parâmetro para a montagem rodar sem PDFium no teste.
type Leitura func(pagina int, quads []domain.Quad) (string, error)

// Linhas lê as anotações de todas as páginas pelo motor e monta as linhas do painel e do export.
// Devolve engine.ErrAnnotsTruncated junto da lista parcial quando o teto de 10.000 cortou (AC6.12):
// o chamador decide se mostra o aviso. Erro do motor que não seja o aviso aborta e não devolve linhas.
//
// WHY parar de ler ao passar do teto: sem isso um PDF com muitas páginas cheias de anotações
// encheria a memória antes do corte. Passar de 10.000 já prova que há corte, então o aviso é exato.
func Linhas(eng engine.Engine, paginas []engine.PageInfo, pend []domain.Annotation) ([]domain.PanelRow, error) {
	var doc []engine.AnnotInfo
	// WHY contar só as que entram no painel: o teto vale para linhas (AC14.3). Contar Popup e Link
	// aqui pararia a leitura antes de chegar às anotações que a pessoa de fato vê.
	linhas := 0
	cortou := false
	for p := 1; p <= len(paginas); p++ {
		as, err := eng.Annotations(p)
		if errors.Is(err, engine.ErrAnnotsTruncated) {
			cortou = true
		} else if err != nil {
			return nil, err
		}
		doc = append(doc, as...)
		for _, a := range as {
			if entraNoPainel(a.Subtype) {
				linhas++
			}
		}
		if linhas > domain.MaxAnnotsListed {
			cortou = true
			break
		}
	}
	rows, cortouMonta := Monta(doc, pend, paginas, eng.SelectionText)
	if cortou || cortouMonta {
		return rows, engine.ErrAnnotsTruncated
	}
	return rows, nil
}

// Monta monta as linhas a partir das anotações do arquivo e das pendentes, e devolve na ordem do
// AC9.4 (domain.SortPanel). Não toca o motor: a leitura do texto entra por parâmetro. O bool é
// verdadeiro quando o teto de domain.MaxAnnotsListed cortou linhas.
//
// WHY o teto conta linhas e não anotações do arquivo: o export (AC11.4) e o painel mostram cada
// linha, então "no máximo 10.000 linhas" é o limite que a pessoa lê. Pendentes contam no mesmo teto.
//
// WHY o corte antes de ordenar: o que entra no teto é a ordem de /Annots, que é a que o motor
// enumera. Ordenar antes cortaria por posição na página, o que mudaria o conjunto sem aviso útil.
//
// WHY paraVisual nas duas fontes: AnnotInfo.Rect vem do motor sem /Rotate, e as pendentes têm
// quads no mesmo espaço do PDF. PanelRow exige o retângulo já girado para a tela; sem isso a ordem
// de cima para baixo sai errada em página girada.
//
// WHY trecho só para marcação: o trecho é o texto que a marcação cobre. Nota e forma não cobrem
// texto, então ficam com ExcerptUnavailable, e o comentário nunca entra no lugar (AC9.4).
//
// WHY pendentes depois do arquivo no AnnotsIndex: a pendente ainda não tem posição em /Annots.
// Empilhá-la depois das do arquivo dá índice único e estável, que o desempate de SortPanel exige.
func Monta(doc []engine.AnnotInfo, pend []domain.Annotation, paginas []engine.PageInfo, leitura Leitura) ([]domain.PanelRow, bool) {
	rows := make([]domain.PanelRow, 0, min(len(doc)+len(pend), domain.MaxAnnotsListed))
	cortou := false
	// WHY as chaves das exclusões pendentes: a anotação do arquivo que tem exclusão na fila some do painel
	// até o Salvar (AC19.3). Casa-se pela chave canônica, não pelo índice em /Annots (AC19.6).
	excluidas := map[string]bool{}
	for _, p := range pend {
		if p.Excluir && len(p.Quads) > 0 {
			excluidas[domain.Canonical(domain.AnnotKeyFields(p.Page, p.Type, p.Quads, p.Text))] = true
		}
	}
	for _, a := range doc {
		// WHY antes do teto: a linha descartada não deve contar nem cortar as que ficam (AC14.3).
		if !entraNoPainel(a.Subtype) || excluidas[domain.Canonical(a.KeyFields())] {
			continue
		}
		if len(rows) == domain.MaxAnnotsListed {
			cortou = true
			break
		}
		trecho := ""
		if ehMarcaDeTexto(a.Subtype) {
			trecho = textoSob(leitura, a.Page, a.Quads)
		}
		rows = append(rows, domain.PanelRow{
			Page:        a.Page,
			Subtype:     a.Subtype,
			Rect:        paraVisualSePossivel(a.Rect, a.Page, paginas),
			Key:         domain.Canonical(a.KeyFields()),
			AnnotsIndex: a.AnnotsIndex,
			Excerpt:     domain.PanelExcerpt(trecho),
			Texto:       domain.TextoCopia(trecho),
			Comment:     a.Contents,
		})
	}
	for i, p := range pend {
		if len(rows) == domain.MaxAnnotsListed {
			cortou = true
			break
		}
		// WHY pular sem quads: AnnotKeyFields lê quads[0] em nota e a chave não existe sem ele.
		// Pendente validada sempre tem quad; a guarda só impede um pânico se a regra mudar.
		// WHY pular exclusão: ela não é uma linha nova; a anotação do arquivo já saiu acima.
		if p.Excluir || len(p.Quads) == 0 {
			continue
		}
		subtipo := domain.PDFSubtype(p.Type)
		trecho := ""
		if ehMarcaDeTexto(subtipo) {
			trecho = textoSob(leitura, p.Page, p.Quads)
		}
		rows = append(rows, domain.PanelRow{
			Page:        p.Page,
			Subtype:     subtipo,
			Rect:        paraVisualSePossivel(CaixaDosQuads(p.Quads), p.Page, paginas),
			Key:         domain.Canonical(domain.AnnotKeyFields(p.Page, p.Type, p.Quads, p.Text)),
			AnnotsIndex: len(doc) + i,
			Excerpt:     domain.PanelExcerpt(trecho),
			Texto:       domain.TextoCopia(trecho),
			Comment:     p.Text,
		})
	}
	domain.SortPanel(rows)
	return rows, cortou
}

// paraVisualSePossivel converte o retângulo da página n. Página fora da lista fica como veio:
// não há como girar sem o MediaBox, e o motor nunca devolve página fora do intervalo.
func paraVisualSePossivel(r domain.Rect, n int, paginas []engine.PageInfo) domain.Rect {
	if n < 1 || n > len(paginas) {
		return r
	}
	return ParaVisual(r, paginas[n-1])
}

// ParaVisual leva um retângulo do espaço do PDF (sem /Rotate, y para cima) para o da página exibida,
// também com y para cima. Os dois cantos são girados e o resultado normalizado, porque a rotação de
// 90 graus troca X e Y e o canto de origem muda.
func ParaVisual(r domain.Rect, pag engine.PageInfo) domain.Rect {
	box := pag.MediaBox.Normalize()
	x0, y0 := girado(r.X0, r.Y0, box, pag.Rotation)
	x1, y1 := girado(r.X1, r.Y1, box, pag.Rotation)
	return domain.Rect{X0: x0, Y0: y0, X1: x1, Y1: y1}.Normalize()
}

// girado converte um ponto (x,y) do espaço do PDF para o da tela, na rotação em graus horários de
// /Rotate. A origem sai do canto de baixo à esquerda da caixa, com y para cima em ambos os espaços.
// WHY a tabela: é a rotação do PDF; cada caso diz para onde vai o canto superior esquerdo.
func girado(x, y float64, box domain.Rect, rotacao int) (float64, float64) {
	switch rotacao {
	case 90:
		return y - box.Y0, box.X1 - x
	case 180:
		return box.X1 - x, box.Y1 - y
	case 270:
		return box.Y1 - y, x - box.X0
	}
	return x - box.X0, y - box.Y0
}

// entraNoPainel diz se uma Anotação do arquivo vira linha do painel e do export (AC14.1).
//
// WHY Popup sai: é a janela de comentário filha de um realce. O texto já vem em Contents da pai,
// então a linha do Popup seria uma cópia sem trecho. WHY Link sai: é hiperlink, não marca texto
// nem guarda comentário, então a linha não teria o que a pessoa lesse.
//
// WHY pelo subtipo e não por Contents vazio: uma nota criada sem texto continua sendo algo que a
// pessoa fez, e esconderia essa marcação sem motivo.
func entraNoPainel(subtipo string) bool {
	return subtipo != "Popup" && subtipo != "Link"
}

// ehMarcaDeTexto diz se o subtipo cobre texto do PDF. Só realce e sublinhado; as outras
// anotações não têm trecho a mostrar.
func ehMarcaDeTexto(subtipo string) bool {
	return subtipo == "Highlight" || subtipo == "Underline"
}

// textoSob lê o texto sob os quads. Sem quads não há o que ler, e erro do motor vira texto vazio:
// a linha segue no painel com ExcerptUnavailable, em vez de sumir ou mostrar o comentário.
func textoSob(leitura Leitura, pagina int, quads []domain.Quad) string {
	if len(quads) == 0 {
		return ""
	}
	s, err := leitura(pagina, quads)
	if err != nil {
		return ""
	}
	return s
}

// CaixaDosQuads devolve a caixa que envolve todos os quads, no espaço em que estão. A pendente não
// tem Rect próprio; a caixa dos quads é o retângulo que a pessoa marcou.
func CaixaDosQuads(qs []domain.Quad) domain.Rect {
	r := domain.Rect{X0: qs[0][0], Y0: qs[0][1], X1: qs[0][0], Y1: qs[0][1]}
	for _, q := range qs {
		for i := 0; i < 8; i += 2 {
			r.X0 = min(r.X0, q[i])
			r.X1 = max(r.X1, q[i])
			r.Y0 = min(r.Y0, q[i+1])
			r.Y1 = max(r.Y1, q[i+1])
		}
	}
	return r
}

package ui

import (
	"context"
	"errors"
	"log"

	"openlitepdf/internal/cli"
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// painelLarguraDp é a largura da coluna do painel, em dp. WHY fixa: o painel é uma coluna lateral
// sempre visível (sem atalho); largura fixa deixa a página ocupar o resto sem recalcular a cada quadro.
const painelLarguraDp = 280

// leituraTexto devolve o texto sob os quads de uma página. É o SelectionText do motor, injetado
// como parâmetro para a montagem das linhas rodar sem PDFium no teste.
type leituraTexto func(pagina int, quads []domain.Quad) (string, error)

// montaPainel monta as linhas do painel a partir das anotações do arquivo e das pendentes, e
// devolve na ordem do AC9.4 (SortPanel). Não toca o motor: a leitura do texto entra por parâmetro.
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
func montaPainel(doc []engine.AnnotInfo, pend []domain.Annotation, paginas []engine.PageInfo, leitura leituraTexto) []domain.PanelRow {
	rows := make([]domain.PanelRow, 0, len(doc)+len(pend))
	for _, a := range doc {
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
			Comment:     a.Contents,
		})
	}
	for i, p := range pend {
		// WHY pular sem quads: AnnotKeyFields lê quads[0] em nota e a chave não existe sem ele.
		// Pendente validada sempre tem quad; a guarda só impede um pânico se a regra mudar.
		if len(p.Quads) == 0 {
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
			Rect:        paraVisualSePossivel(caixaDosQuads(p.Quads), p.Page, paginas),
			Key:         domain.Canonical(domain.AnnotKeyFields(p.Page, p.Type, p.Quads, p.Text)),
			AnnotsIndex: len(doc) + i,
			Excerpt:     domain.PanelExcerpt(trecho),
			Comment:     p.Text,
		})
	}
	domain.SortPanel(rows)
	return rows
}

// paraVisualSePossivel converte o retângulo da página n. Página fora da lista fica como veio:
// não há como girar sem o MediaBox, e o motor nunca devolve página fora do intervalo.
func paraVisualSePossivel(r domain.Rect, n int, paginas []engine.PageInfo) domain.Rect {
	if n < 1 || n > len(paginas) {
		return r
	}
	return paraVisual(r, paginas[n-1])
}

// paraVisual leva um retângulo do espaço do PDF (sem /Rotate, y para cima) para o da página exibida,
// também com y para cima. Os dois cantos são girados e o resultado normalizado, porque a rotação de
// 90 graus troca X e Y e o canto de origem muda.
func paraVisual(r domain.Rect, pag engine.PageInfo) domain.Rect {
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

// ehMarcaDeTexto diz se o subtipo cobre texto do PDF. Só realce e sublinhado; as outras
// anotações não têm trecho a mostrar.
func ehMarcaDeTexto(subtipo string) bool {
	return subtipo == "Highlight" || subtipo == "Underline"
}

// textoSob lê o texto sob os quads. Sem quads não há o que ler, e erro do motor vira texto vazio:
// a linha segue no painel com ExcerptUnavailable, em vez de sumir ou mostrar o comentário.
func textoSob(leitura leituraTexto, pagina int, quads []domain.Quad) string {
	if len(quads) == 0 {
		return ""
	}
	s, err := leitura(pagina, quads)
	if err != nil {
		return ""
	}
	return s
}

// caixaDosQuads devolve a caixa que envolve todos os quads, no espaço em que estão. A pendente não
// tem Rect próprio; a caixa dos quads é o retângulo que a pessoa marcou.
func caixaDosQuads(qs []domain.Quad) domain.Rect {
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

// paginaDaLinha devolve a página da linha i, para o clique levar ao início dela. Índice fora da
// lista devolve falso: o clique num espaço vazio do painel não move a leitura.
func paginaDaLinha(rows []domain.PanelRow, i int) (int, bool) {
	if i < 0 || i >= len(rows) {
		return 0, false
	}
	return rows[i].Page, true
}

// deveAplicarPainel diz se o resultado de uma leitura pode entrar no painel. Só a geração atual
// vale: se o documento foi aberto ou recarregado depois que a leitura começou, as linhas são de
// outro estado e não podem sobrescrever as da geração nova.
func deveAplicarPainel(geracaoAtual, geracaoDaLeitura uint64) bool {
	return geracaoAtual == geracaoDaLeitura
}

// leLinhasDoMotor lê as anotações de todas as páginas pelo motor que o render já tem aberto. WHY
// o motor do render e não um segundo: Faz serializa o acesso no dono, então a leitura não corre
// junto com um render; e após o save o recarregamento (recarregaMotor) já deixou o motor com os
// bytes gravados. Lista cortada no teto (ErrAnnotsTruncated) segue com a parcial: aviso (AC6.12).
func leLinhasDoMotor(eng engine.Engine, paginas []engine.PageInfo, pend []domain.Annotation) ([]domain.PanelRow, error) {
	var doc []engine.AnnotInfo
	for p := 1; p <= len(paginas); p++ {
		as, err := eng.Annotations(p)
		if err != nil && !errors.Is(err, engine.ErrAnnotsTruncated) {
			return nil, err
		}
		doc = append(doc, as...)
	}
	return montaPainel(doc, pend, paginas, eng.SelectionText), nil
}

// atualizaPainel relê o painel do documento aberto. Roda numa goroutine. HOW: a geração e as pendentes
// são lidas sob e.mu; a leitura do motor roda no dono (Faz), fora da trava; o resultado só entra se
// a geração ainda for a mesma (deveAplicarPainel). WHY o descarte: um Abre ou recarregamento no meio
// da leitura torna as linhas velhas.
func (e *estado) atualizaPainel() {
	e.mu.Lock()
	a := e.anota
	var pend []domain.Annotation
	if a != nil {
		pend = a.ed.Pendentes()
	}
	gen := e.geracao
	e.mu.Unlock()
	if a == nil {
		return
	}
	var linhas []domain.PanelRow
	err := e.rend.Faz(func(eng engine.Engine) error {
		var err error
		linhas, err = leLinhasDoMotor(eng, a.infos, pend)
		return err
	})
	if err != nil {
		// WHY só log: o painel é leitura auxiliar. Um erro aqui não pode abrir pergunta nem travar
		// o documento; a coluna segue com as linhas anteriores.
		log.Printf("painel: %v", err)
		return
	}
	e.mu.Lock()
	if deveAplicarPainel(e.geracao, gen) {
		e.painel = linhas
	}
	e.mu.Unlock()
	e.w.Invalidate()
}

// errPaginasMudaram recusa o recarregamento quando o arquivo passou a ter outro número de páginas.
// WHY recusar: o Modelo guarda a geometria de cada página; um save não muda o número delas, e se
// mudar a vista sairia errada. Nesse caso o motor antigo segue e o erro vai ao log.
var errPaginasMudaram = errors.New("recarregamento com outro número de páginas")

// recarregaMotor reabre o arquivo no motor do render depois de um save bem-sucedido. WHY: o motor
// aberto ainda tem os bytes de antes do save, então a anotação gravada sumia da tela. Só troca o
// motor: o Modelo (zoom e rolagem) e e.anota ficam como estão. abreCaminho não serve, porque
// pergunta a troca e reseta a vista. Falha no Abre mantém o motor antigo.
func (e *estado) recarregaMotor() error {
	e.mu.Lock()
	a := e.anota
	e.mu.Unlock()
	if a == nil {
		return nil
	}
	err := e.rend.Abre(func() (engine.Engine, error) {
		eng, err := cli.OpenDocument(context.Background(), a.grav.Caminho)
		if err != nil {
			return nil, err
		}
		infos, err := lePaginas(eng)
		if err != nil {
			_ = eng.Close()
			return nil, err
		}
		if len(infos) != len(a.infos) {
			_ = eng.Close()
			return nil, errPaginasMudaram
		}
		return eng, nil
	})
	if err != nil {
		return err
	}
	// WHY depois do Abre e não dentro dele: dentro do dono, a trava de e.mu poderia esperar um Faz
	// de quem a segura, e o dono esperaria a trava: impasse.
	e.mu.Lock()
	e.geracao++
	e.mu.Unlock()
	return nil
}

// recarregaEAtualiza é o caminho depois de um save bem-sucedido: recarrega o motor e relê o painel,
// nessa ordem, para a leitura pegar os bytes gravados. Roda numa goroutine.
func (e *estado) recarregaEAtualiza() {
	if err := e.recarregaMotor(); err != nil {
		log.Printf("recarregar após salvar: %v", err)
	}
	e.atualizaPainel()
}

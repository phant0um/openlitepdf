package ui

import (
	"errors"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// quadEm monta um quad de 8 pontos com a caixa (x0,y0)-(x1,y1), na ordem de QuadPoints.
func quadEm(x0, y0, x1, y1 float64) domain.Quad {
	return domain.Quad{x0, y1, x1, y1, x0, y0, x1, y0}
}

// paginaCom devolve uma página de 200x100 pt com a rotação dada, para os testes de girar.
func paginaCom(rot int) []engine.PageInfo {
	return []engine.PageInfo{{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 200, Y1: 100}, Rotation: rot}}
}

// leituraFixa devolve o mesmo texto para qualquer quad. O teste controla o trecho sem motor.
func leituraFixa(texto string) leituraTexto {
	return func(int, []domain.Quad) (string, error) { return texto, nil }
}

// leituraErro simula o motor recusando a leitura do texto sob os quads.
func leituraErro(int, []domain.Quad) (string, error) { return "", errors.New("motor recusou") }

// Marcação com texto recuperável: o trecho é o texto que o motor devolveu, não o comentário.
func TestMontaPainelTrechoDoTextoMarcado(t *testing.T) {
	doc := []engine.AnnotInfo{{Page: 1, Subtype: "Highlight", AnnotsIndex: 0,
		Quads: []domain.Quad{quadEm(10, 10, 50, 20)}, Contents: "comentário do autor"}}
	rows := montaPainel(doc, nil, paginaCom(0), leituraFixa("texto marcado"))
	if len(rows) != 1 || rows[0].Excerpt != "texto marcado" {
		t.Fatalf("trecho = %+v, quer \"texto marcado\"", rows)
	}
	if rows[0].Comment != "comentário do autor" {
		t.Errorf("comentário = %q, quer o do autor preservado", rows[0].Comment)
	}
}

// Nota não cobre texto: a linha mostra ExcerptUnavailable e nunca o comentário no lugar (AC9.4).
// Negativo plantado: se a guarda de ehMarcaDeTexto sumir, a leitura devolve o texto e o teste reprova.
func TestMontaPainelSemTrechoNuncaUsaComentario(t *testing.T) {
	doc := []engine.AnnotInfo{{Page: 1, Subtype: "Text", Quads: []domain.Quad{quadEm(0, 0, 5, 5)}, Contents: "comentário do autor"}}
	rows := montaPainel(doc, nil, paginaCom(0), leituraFixa("texto que não deve aparecer"))
	if rows[0].Excerpt != domain.ExcerptUnavailable {
		t.Fatalf("trecho = %q, quer %q", rows[0].Excerpt, domain.ExcerptUnavailable)
	}
}

// Erro do motor na leitura não derruba o painel: a linha segue com trecho indisponível.
func TestMontaPainelErroDeLeituraViraTrechoIndisponivel(t *testing.T) {
	doc := []engine.AnnotInfo{{Page: 1, Subtype: "Underline", Quads: []domain.Quad{quadEm(0, 0, 5, 5)}}}
	rows := montaPainel(doc, nil, paginaCom(0), leituraErro)
	if len(rows) != 1 || rows[0].Excerpt != domain.ExcerptUnavailable {
		t.Fatalf("linhas = %+v, quer uma linha com %q", rows, domain.ExcerptUnavailable)
	}
}

// Pendente entra depois das do arquivo: AnnotsIndex continua a sequência e a chave não é vazia.
func TestMontaPainelPendenteDepoisDoArquivo(t *testing.T) {
	doc := []engine.AnnotInfo{{Page: 1, Subtype: "Highlight", AnnotsIndex: 0, Quads: []domain.Quad{quadEm(0, 40, 5, 50)}}}
	pend := []domain.Annotation{{Page: 1, Type: domain.Highlight, Quads: []domain.Quad{quadEm(0, 50, 5, 60)}}}
	rows := montaPainel(doc, pend, paginaCom(0), leituraFixa("x"))
	if len(rows) != 2 {
		t.Fatalf("linhas = %d, quer 2", len(rows))
	}
	var pendente domain.PanelRow
	for _, r := range rows {
		if r.AnnotsIndex == 1 {
			pendente = r
		}
	}
	if pendente.Key == "" || pendente.Excerpt != "x" {
		t.Errorf("pendente = %+v, quer AnnotsIndex 1, chave e trecho preenchidos", pendente)
	}
}

// Pendente sem quads não tem chave nem caixa; a montagem a deixa de fora em vez de entrar com lixo.
func TestMontaPainelPendenteSemQuadsEFicaFora(t *testing.T) {
	pend := []domain.Annotation{{Page: 1, Type: domain.Note, Text: "sem quad"}}
	if rows := montaPainel(nil, pend, paginaCom(0), leituraFixa("")); len(rows) != 0 {
		t.Fatalf("linhas = %d, quer 0", len(rows))
	}
}

// A ordem é a do AC9.4: página antes de tudo. Negativo plantado: tirar SortPanel de montaPainel
// deixa a página 2 na frente e este teste reprova.
func TestMontaPainelOrdenaPorPagina(t *testing.T) {
	doc := []engine.AnnotInfo{
		{Page: 2, Subtype: "Text", AnnotsIndex: 0},
		{Page: 1, Subtype: "Text", AnnotsIndex: 1},
	}
	pags := append(paginaCom(0), paginaCom(0)...)
	rows := montaPainel(doc, nil, pags, leituraFixa(""))
	if rows[0].Page != 1 || rows[1].Page != 2 {
		t.Fatalf("páginas = %d,%d, quer 1,2", rows[0].Page, rows[1].Page)
	}
}

// Com a página girada, a ordem de cima para baixo muda: o que está mais alto na tela vem antes.
// A=(10,10)-(20,20) e B=(150,50)-(160,60) no espaço do PDF. Sem girar, B está mais alta (topo 60 > 20).
// Girada 90 graus, A vai para o topo da tela (Y 180..190) e B desce (Y 40..50). Negativo plantado:
// trocar paraVisualSePossivel por "return r" faz B vir primeiro na página 90 e este teste reprova.
func TestMontaPainelRotacaoMudaAOrdem(t *testing.T) {
	a := domain.Rect{X0: 10, Y0: 10, X1: 20, Y1: 20}
	b := domain.Rect{X0: 150, Y0: 50, X1: 160, Y1: 60}
	doc := []engine.AnnotInfo{
		{Page: 1, Subtype: "Text", AnnotsIndex: 0, Rect: a},
		{Page: 1, Subtype: "Text", AnnotsIndex: 1, Rect: b},
	}
	rows := montaPainel(doc, nil, paginaCom(0), leituraFixa(""))
	if rows[0].AnnotsIndex != 1 {
		t.Errorf("rotação 0: primeira = índice %d, quer 1 (B, mais alta no PDF)", rows[0].AnnotsIndex)
	}
	rows = montaPainel(doc, nil, paginaCom(90), leituraFixa(""))
	if rows[0].AnnotsIndex != 0 {
		t.Fatalf("rotação 90: primeira = índice %d, quer 0 (A, mais alta na tela)", rows[0].AnnotsIndex)
	}
	want := domain.Rect{X0: 10, Y0: 180, X1: 20, Y1: 190}
	if rows[0].Rect != want {
		t.Errorf("rect girado = %+v, quer %+v", rows[0].Rect, want)
	}
}

// Os quatro ângulos de /Rotate. Um canto (10,10)-(20,20) numa caixa de 200x100 vai para lugares
// diferentes em cada rotação; errar a direção do giro troca 90 por 270 e este teste reprova.
func TestParaVisualAngulos(t *testing.T) {
	r := domain.Rect{X0: 10, Y0: 10, X1: 20, Y1: 20}
	casos := map[int]domain.Rect{
		0:   {X0: 10, Y0: 10, X1: 20, Y1: 20},
		90:  {X0: 10, Y0: 180, X1: 20, Y1: 190},
		180: {X0: 180, Y0: 80, X1: 190, Y1: 90},
		270: {X0: 80, Y0: 10, X1: 90, Y1: 20},
	}
	for rot, want := range casos {
		if got := paraVisual(r, paginaCom(rot)[0]); got != want {
			t.Errorf("rotação %d: %+v, quer %+v", rot, got, want)
		}
	}
}

// O clique leva à página da linha; índice fora da lista não leva a lugar nenhum.
func TestPaginaDaLinha(t *testing.T) {
	rows := []domain.PanelRow{{Page: 3}, {Page: 7}}
	if p, ok := paginaDaLinha(rows, 1); !ok || p != 7 {
		t.Errorf("linha 1 = (%d,%v), quer (7,true)", p, ok)
	}
	if _, ok := paginaDaLinha(rows, 2); ok {
		t.Error("índice fora da lista devolveu ok")
	}
	if _, ok := paginaDaLinha(rows, -1); ok {
		t.Error("índice negativo devolveu ok")
	}
}

// A caixa dos quads cobre o menor e o maior ponto de todos, mesmo com quads fora de ordem.
func TestCaixaDosQuadsCobreTodos(t *testing.T) {
	r := caixaDosQuads([]domain.Quad{quadEm(10, 20, 30, 40), quadEm(5, 25, 12, 60)})
	want := domain.Rect{X0: 5, Y0: 20, X1: 30, Y1: 60}
	if r != want {
		t.Errorf("caixa = %+v, quer %+v", r, want)
	}
}

// Só a geração atual entra: resultado de leitura antiga (documento trocado ou recarregado no meio)
// é descartado. Negativo plantado: deveAplicarPainel que devolve sempre true reprova o caso velho.
func TestDeveAplicarPainelSoGeracaoAtual(t *testing.T) {
	if !deveAplicarPainel(3, 3) {
		t.Error("geração igual foi descartada")
	}
	if deveAplicarPainel(4, 3) {
		t.Error("leitura de geração antiga entrou no painel")
	}
}

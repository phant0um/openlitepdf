package anotacoes

import (
	"context"
	"errors"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/engine/fake"
)

// quadEm monta um quad de 8 pontos com a caixa (x0,y0)-(x1,y1), na ordem de QuadPoints.
func quadEm(x0, y0, x1, y1 float64) domain.Quad {
	return domain.Quad{x0, y1, x1, y1, x0, y0, x1, y0}
}

// paginaCom devolve uma página de 200x100 pt com a rotação dada.
func paginaCom(rot int) []engine.PageInfo {
	return []engine.PageInfo{{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 200, Y1: 100}, Rotation: rot}}
}

// leituraFixa devolve o mesmo texto para qualquer quad.
func leituraFixa(texto string) Leitura {
	return func(int, []domain.Quad) (string, error) { return texto, nil }
}

// abreFake monta um motor fake aberto com as páginas dadas. O fake ignora o leitor, então nil basta.
func abreFake(t *testing.T, pags ...fake.FakePage) *fake.Fake {
	t.Helper()
	f := &fake.Fake{Pages: pags}
	if err := f.Open(context.Background(), nil); err != nil {
		t.Fatalf("Open: %v", err)
	}
	return f
}

// anotsSinteticas gera n anotações de texto na página, com Rect distinto para não empatar na ordem.
func anotsSinteticas(pagina, n int) []engine.AnnotInfo {
	out := make([]engine.AnnotInfo, n)
	for i := range out {
		out[i] = engine.AnnotInfo{Page: pagina, Subtype: "Text", AnnotsIndex: i,
			Rect: domain.Rect{X0: float64(i % 150), Y0: 10, X1: float64(i%150) + 1, Y1: 11}}
	}
	return out
}

// A ordem de Monta é a de domain.SortPanel: página antes de tudo, depois de cima para baixo.
// Monta a mesma entrada, ordena uma cópia com SortPanel e exige igualdade campo a campo. Negativo
// plantado: tirar SortPanel de Monta deixa a página 2 na frente e este teste reprova.
func TestMontaOrdemIgualASortPanel(t *testing.T) {
	doc := []engine.AnnotInfo{
		{Page: 2, Subtype: "Text", AnnotsIndex: 0, Rect: domain.Rect{X0: 0, Y0: 10, X1: 5, Y1: 15}},
		{Page: 1, Subtype: "Text", AnnotsIndex: 1, Rect: domain.Rect{X0: 0, Y0: 10, X1: 5, Y1: 15}},
		{Page: 1, Subtype: "Text", AnnotsIndex: 2, Rect: domain.Rect{X0: 0, Y0: 60, X1: 5, Y1: 65}},
	}
	pags := append(paginaCom(0), paginaCom(0)...)
	got, cortou := Monta(doc, nil, pags, leituraFixa(""))
	if cortou {
		t.Fatal("cortou com 3 linhas")
	}
	want := append([]domain.PanelRow(nil), got...)
	domain.SortPanel(want)
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("linha %d = %+v, quer %+v (SortPanel)", i, got[i], want[i])
		}
	}
	if got[0].AnnotsIndex != 2 || got[1].AnnotsIndex != 1 || got[2].Page != 2 {
		t.Errorf("ordem: índices %d,%d e página %d; quer 2,1 (página 1, topo primeiro) e depois a página 2", got[0].AnnotsIndex, got[1].AnnotsIndex, got[2].Page)
	}
}

// Texto sob os quads só entra em realce e sublinhado; nota recebe ExcerptUnavailable e nunca o
// comentário. A leitura conta as chamadas: nota não deve chamar o motor.
// Negativo plantado: se a guarda de ehMarcaDeTexto sumir, a nota ganha o texto e este teste reprova.
func TestMontaTextoSobQuads(t *testing.T) {
	doc := []engine.AnnotInfo{
		{Page: 1, Subtype: "Highlight", AnnotsIndex: 0, Quads: []domain.Quad{quadEm(10, 10, 50, 20)}, Contents: "comentário"},
		{Page: 1, Subtype: "Text", AnnotsIndex: 1, Quads: []domain.Quad{quadEm(0, 0, 5, 5)}, Contents: "outro comentário"},
	}
	chamadas := 0
	leitura := func(pagina int, quads []domain.Quad) (string, error) {
		chamadas++
		if pagina != 1 || len(quads) != 1 {
			t.Errorf("leitura pediu página %d com %d quads; quer 1 e 1", pagina, len(quads))
		}
		return "texto marcado", nil
	}
	rows, _ := Monta(doc, nil, paginaCom(0), leitura)
	if chamadas != 1 {
		t.Errorf("leitura chamada %d vezes; quer 1 (só o realce)", chamadas)
	}
	byIdx := map[int]domain.PanelRow{}
	for _, r := range rows {
		byIdx[r.AnnotsIndex] = r
	}
	if byIdx[0].Excerpt != "texto marcado" || byIdx[0].Comment != "comentário" {
		t.Errorf("realce = %+v; quer trecho do texto e comentário preservado", byIdx[0])
	}
	if byIdx[1].Excerpt != domain.ExcerptUnavailable {
		t.Errorf("nota trecho = %q; quer %q", byIdx[1].Excerpt, domain.ExcerptUnavailable)
	}
}

// Erro do motor na leitura não derruba a montagem: a linha segue com trecho indisponível.
func TestMontaErroDeLeituraViraTrechoIndisponivel(t *testing.T) {
	doc := []engine.AnnotInfo{{Page: 1, Subtype: "Underline", Quads: []domain.Quad{quadEm(0, 0, 5, 5)}}}
	erro := func(int, []domain.Quad) (string, error) { return "", errors.New("motor recusou") }
	rows, _ := Monta(doc, nil, paginaCom(0), erro)
	if len(rows) != 1 || rows[0].Excerpt != domain.ExcerptUnavailable {
		t.Fatalf("linhas = %+v; quer uma linha com %q", rows, domain.ExcerptUnavailable)
	}
}

// O teto conta linhas: 10.001 anotações entram como 10.000 e o bool diz que cortou. Negativo
// plantado: sem o corte em Monta, o tamanho vira 10.001 e este teste reprova.
func TestMontaTetoDe10000ComAviso(t *testing.T) {
	doc := anotsSinteticas(1, domain.MaxAnnotsListed+1)
	rows, cortou := Monta(doc, nil, paginaCom(0), leituraFixa(""))
	if len(rows) != domain.MaxAnnotsListed {
		t.Fatalf("linhas = %d; quer %d", len(rows), domain.MaxAnnotsListed)
	}
	if !cortou {
		t.Error("cortou = false com 10.001 anotações; quer true")
	}
}

// Pendente também conta no teto: com o arquivo já cheio, a pendente é cortada e o aviso sai.
func TestMontaPendenteEntraNoTeto(t *testing.T) {
	doc := anotsSinteticas(1, domain.MaxAnnotsListed)
	pend := []domain.Annotation{{Page: 1, Type: domain.Note, Text: "extra", Quads: []domain.Quad{quadEm(0, 0, 5, 5)}}}
	rows, cortou := Monta(doc, pend, paginaCom(0), leituraFixa(""))
	if len(rows) != domain.MaxAnnotsListed || !cortou {
		t.Fatalf("linhas = %d, cortou = %v; quer %d e true", len(rows), cortou, domain.MaxAnnotsListed)
	}
}

// Exatamente 10.000 anotações numa página não é corte: o motor não avisa e Linhas não devolve erro.
// Sem esse caso, um teste de teto poderia passar com um aviso falso a cada documento cheio.
func TestLinhasExatamenteNoTetoNaoAvisa(t *testing.T) {
	f := abreFake(t, fake.FakePage{Info: engine.PageInfo{MediaBox: domain.Rect{X1: 200, Y1: 100}},
		Annots: anotsSinteticas(1, domain.MaxAnnotsListed)})
	rows, err := Linhas(f, paginaCom(0), nil)
	if err != nil {
		t.Fatalf("err = %v; quer nil com exatamente %d", err, domain.MaxAnnotsListed)
	}
	if len(rows) != domain.MaxAnnotsListed {
		t.Errorf("linhas = %d; quer %d", len(rows), domain.MaxAnnotsListed)
	}
}

// Documento com mais de 10.000 espalhado por páginas: Linhas para em 10.000 e devolve o aviso do
// motor, que é o sentinela que o CLI já trata com tolerarAviso. O teto vale no documento inteiro, não
// só por página. Negativo plantado: sem a parada em Linhas e o corte em Monta, o total passa de 10.000.
func TestLinhasTetoDocumentoInteiroComAviso(t *testing.T) {
	pags := make([]fake.FakePage, 3)
	for i := range pags {
		pags[i] = fake.FakePage{Info: engine.PageInfo{MediaBox: domain.Rect{X1: 200, Y1: 100}},
			Annots: anotsSinteticas(i+1, 6000)}
	}
	f := abreFake(t, pags...)
	info := []engine.PageInfo{paginaCom(0)[0], paginaCom(0)[0], paginaCom(0)[0]}
	rows, err := Linhas(f, info, nil)
	if !errors.Is(err, engine.ErrAnnotsTruncated) {
		t.Fatalf("err = %v; quer ErrAnnotsTruncated", err)
	}
	if len(rows) != domain.MaxAnnotsListed {
		t.Errorf("linhas = %d; quer %d", len(rows), domain.MaxAnnotsListed)
	}
}

// Erro que não é o aviso aborta a leitura e não devolve linhas: o painel e o export não mostram parcial
// como se fosse completa. Página fora do intervalo do motor é um erro de verdade.
func TestLinhasErroDeMotorAborta(t *testing.T) {
	f := abreFake(t, fake.FakePage{Info: engine.PageInfo{MediaBox: domain.Rect{X1: 200, Y1: 100}}})
	info := []engine.PageInfo{paginaCom(0)[0], paginaCom(0)[0]}
	rows, err := Linhas(f, info, nil)
	if err == nil || rows != nil {
		t.Fatalf("linhas = %v, err = %v; quer erro e nil", rows, err)
	}
}

// ParaVisual vale para os quatro ângulos de /Rotate; errar a direção do giro troca 90 por 270.
func TestParaVisualAngulos(t *testing.T) {
	r := domain.Rect{X0: 10, Y0: 10, X1: 20, Y1: 20}
	casos := map[int]domain.Rect{
		0:   {X0: 10, Y0: 10, X1: 20, Y1: 20},
		90:  {X0: 10, Y0: 180, X1: 20, Y1: 190},
		180: {X0: 180, Y0: 80, X1: 190, Y1: 90},
		270: {X0: 80, Y0: 10, X1: 90, Y1: 20},
	}
	for rot, want := range casos {
		if got := ParaVisual(r, paginaCom(rot)[0]); got != want {
			t.Errorf("rotação %d: %+v, quer %+v", rot, got, want)
		}
	}
}

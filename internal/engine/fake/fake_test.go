package fake

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// newDoc devolve um fake aberto com duas páginas de 100x100 pt, para os testes não repetirem setup.
func newDoc(t *testing.T) *Fake {
	t.Helper()
	box := domain.Rect{X0: 0, Y0: 0, X1: 100, Y1: 100}
	f := &Fake{Pages: []FakePage{
		{Info: engine.PageInfo{MediaBox: box}, Color: color.RGBA{R: 255, A: 255}},
		{Info: engine.PageInfo{MediaBox: box}},
	}}
	if err := f.Open(context.Background(), bytes.NewReader(nil)); err != nil {
		t.Fatalf("Open: %v", err)
	}
	return f
}

// Sem Open, todo método devolve ErrNotOpen: o app não pode ler um documento que não abriu.
func TestSemOpenDevolveErrNotOpen(t *testing.T) {
	f := &Fake{Pages: []FakePage{{}}}
	ctx := context.Background()
	if _, err := f.PageCount(); !errors.Is(err, engine.ErrNotOpen) {
		t.Errorf("PageCount: %v", err)
	}
	if _, err := f.PageInfo(1); !errors.Is(err, engine.ErrNotOpen) {
		t.Errorf("PageInfo: %v", err)
	}
	if _, err := f.RenderPage(ctx, 1, engine.RenderOptions{Scale: 1}); !errors.Is(err, engine.ErrNotOpen) {
		t.Errorf("RenderPage: %v", err)
	}
	if _, err := f.Search(ctx, "x"); !errors.Is(err, engine.ErrNotOpen) {
		t.Errorf("Search: %v", err)
	}
	if _, err := f.Annotations(1); !errors.Is(err, engine.ErrNotOpen) {
		t.Errorf("Annotations: %v", err)
	}
	if _, err := f.Links(1); !errors.Is(err, engine.ErrNotOpen) {
		t.Errorf("Links: %v", err)
	}
	if _, err := f.Outline(); !errors.Is(err, engine.ErrNotOpen) {
		t.Errorf("Outline: %v", err)
	}
	if _, err := f.SelectionText(1, nil); !errors.Is(err, engine.ErrNotOpen) {
		t.Errorf("SelectionText: %v", err)
	}
}

// Close desliga o documento: depois dele, volta a valer ErrNotOpen.
func TestCloseDesligaDocumento(t *testing.T) {
	f := newDoc(t)
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := f.PageCount(); !errors.Is(err, engine.ErrNotOpen) {
		t.Fatalf("depois de Close, PageCount: %v", err)
	}
}

// Open com OpenErr devolve o erro configurado e não abre o documento.
func TestOpenErrPropaga(t *testing.T) {
	f := &Fake{OpenErr: domain.ErrMalformed}
	err := f.Open(context.Background(), bytes.NewReader(nil))
	if !errors.Is(err, domain.ErrMalformed) {
		t.Fatalf("Open = %v, quer ErrMalformed", err)
	}
	if _, err := f.PageCount(); !errors.Is(err, engine.ErrNotOpen) {
		t.Fatalf("depois de OpenErr, PageCount = %v, quer ErrNotOpen", err)
	}
}

// Página 0 e n+1 são fora do intervalo; página 1 e n são válidas (1-based).
func TestPaginaForaDoIntervaloDevolveErrPageRange(t *testing.T) {
	f := newDoc(t)
	ctx := context.Background()
	for _, p := range []int{0, 3, -1} {
		if _, err := f.PageInfo(p); !errors.Is(err, domain.ErrPageRange) {
			t.Errorf("PageInfo(%d) = %v, quer ErrPageRange", p, err)
		}
		if _, err := f.RenderPage(ctx, p, engine.RenderOptions{Scale: 1}); !errors.Is(err, domain.ErrPageRange) {
			t.Errorf("RenderPage(%d) = %v, quer ErrPageRange", p, err)
		}
		if _, err := f.Annotations(p); !errors.Is(err, domain.ErrPageRange) {
			t.Errorf("Annotations(%d) = %v, quer ErrPageRange", p, err)
		}
	}
	for _, p := range []int{1, 2} {
		if _, err := f.PageInfo(p); err != nil {
			t.Errorf("PageInfo(%d) = %v, quer nil", p, err)
		}
	}
}

// Render com ctx cancelado não produz imagem e devolve context.Canceled.
func TestRenderRespeitaCtxCancelado(t *testing.T) {
	f := newDoc(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	img, err := f.RenderPage(ctx, 1, engine.RenderOptions{Scale: 1})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RenderPage com ctx cancelado = %v, quer context.Canceled", err)
	}
	if img != nil {
		t.Fatal("imagem devolvida com ctx cancelado")
	}
}

// Render gigante: MediaBox enorme vira erro de CheckRenderSize antes da alocação.
// O sentinela é o de limits.go; errors.Is prova que o fake chamou a checagem real.
func TestRenderGiganteDevolveErroDeTamanho(t *testing.T) {
	f := newDoc(t)
	f.Pages[0].Info.MediaBox = domain.Rect{X0: 0, Y0: 0, X1: 1e6, Y1: 1e6}
	_, err := f.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 1})
	if !errors.Is(err, domain.ErrPageTooLarge) {
		t.Fatalf("RenderPage gigante = %v, quer ErrPageTooLarge", err)
	}
}

// Render normal preenche a imagem com a cor da página e respeita o tamanho MediaBox×Scale.
func TestRenderPreencheComCorDaPagina(t *testing.T) {
	f := newDoc(t)
	img, err := f.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 2})
	if err != nil {
		t.Fatalf("RenderPage: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 200 || b.Dy() != 200 {
		t.Fatalf("tamanho = %v, quer 200x200", b)
	}
	if img.Pix[0] != 255 || img.Pix[3] != 255 {
		t.Fatalf("primeiro pixel = %v, quer vermelho opaco", img.Pix[:4])
	}
}

// Render do erro configurado sobe sem alocar nada.
func TestRenderErrPropaga(t *testing.T) {
	f := newDoc(t)
	f.RenderErr = domain.ErrRenderTimeout
	_, err := f.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 1})
	if !errors.Is(err, domain.ErrRenderTimeout) {
		t.Fatalf("RenderPage = %v, quer ErrRenderTimeout", err)
	}
}

// Acima de domain.MaxAnnotsListed a lista para no teto e devolve ErrAnnotsTruncated (AC6.12).
// WHY aviso e não erro: a lista parcial ainda é útil e a UI mostra o aviso.
func TestAnnotationsTetoDe10000ComAviso(t *testing.T) {
	f := newDoc(t)
	n := domain.MaxAnnotsListed + 1
	annots := make([]engine.AnnotInfo, n)
	for i := range annots {
		annots[i] = engine.AnnotInfo{Page: 1, AnnotsIndex: i, CA: 1}
	}
	f.Pages[0].Annots = annots
	got, err := f.Annotations(1)
	if !errors.Is(err, engine.ErrAnnotsTruncated) {
		t.Fatalf("Annotations = %v, quer ErrAnnotsTruncated", err)
	}
	if len(got) != domain.MaxAnnotsListed {
		t.Fatalf("len = %d, quer %d", len(got), domain.MaxAnnotsListed)
	}
	if got[len(got)-1].AnnotsIndex != domain.MaxAnnotsListed-1 {
		t.Fatal("corte não preservou a ordem: último item errado")
	}
}

// Abaixo do teto, a lista vem inteira e sem aviso.
func TestAnnotationsAbaixoDoTetoSemAviso(t *testing.T) {
	f := newDoc(t)
	f.Pages[0].Annots = []engine.AnnotInfo{{Page: 1, CA: 1}, {Page: 1, CA: 1}}
	got, err := f.Annotations(1)
	if err != nil || len(got) != 2 {
		t.Fatalf("Annotations = %d itens, err %v; quer 2, nil", len(got), err)
	}
}

// SelectionText junta uma linha por quad achado, com "\n" entre elas (AC9.8).
func TestSelectionTextUmaLinhaPorQuad(t *testing.T) {
	f := newDoc(t)
	q1 := domain.Quad{0, 0, 10, 0, 0, 10, 10, 10}
	q2 := domain.Quad{0, 20, 10, 20, 0, 30, 10, 30}
	f.Pages[0].Lines = []FakeLine{{Quad: q1, Text: "primeira"}, {Quad: q2, Text: "segunda"}}
	got, err := f.SelectionText(1, []domain.Quad{q1, q2})
	if err != nil {
		t.Fatalf("SelectionText: %v", err)
	}
	if got != "primeira\nsegunda" {
		t.Fatalf("SelectionText = %q, quer %q", got, "primeira\nsegunda")
	}
}

// Search acha a página e devolve o retângulo da linha que contém o termo.
func TestSearchDevolvePaginaERect(t *testing.T) {
	f := newDoc(t)
	f.Pages[1].Lines = []FakeLine{{Quad: domain.Quad{5, 5, 15, 5, 5, 9, 15, 9}, Text: "alvo aqui"}}
	hits, err := f.Search(context.Background(), "alvo")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) != 1 || hits[0].Page != 2 || len(hits[0].Rects) != 1 {
		t.Fatalf("hits = %+v, quer uma página 2 com um rect", hits)
	}
	want := domain.Rect{X0: 5, Y0: 5, X1: 15, Y1: 9}
	if hits[0].Rects[0] != want {
		t.Fatalf("rect = %+v, quer %+v", hits[0].Rects[0], want)
	}
}

// Busca ignora caixa (AC3.2): o termo em maiúscula acha a mesma linha que a minúscula.
// Sem isto, o fake aceitaria um contrato que o adapter real não tem.
func TestSearchIgnoraCaixa(t *testing.T) {
	f := newDoc(t)
	f.Pages[1].Lines = []FakeLine{{Quad: domain.Quad{5, 5, 15, 5, 5, 9, 15, 9}, Text: "Termo Conhecido"}}
	ctx := context.Background()
	minus, err := f.Search(ctx, "termo conhecido")
	if err != nil {
		t.Fatalf("Search minúscula: %v", err)
	}
	maius, err := f.Search(ctx, "TERMO CONHECIDO")
	if err != nil {
		t.Fatalf("Search maiúscula: %v", err)
	}
	if len(minus) != 1 || len(maius) != 1 || maius[0].Page != minus[0].Page || maius[0].Rects[0] != minus[0].Rects[0] {
		t.Fatalf("maiúscula = %+v, minúscula = %+v; quer o mesmo resultado", maius, minus)
	}
}

// Cada chamada entra em Calls, na ordem, com a página pedida: a UI e a CLI testam por aqui.
func TestCallsRegistraChamadasEmOrdem(t *testing.T) {
	f := newDoc(t)
	ctx := context.Background()
	_, _ = f.PageCount()
	_, _ = f.RenderPage(ctx, 2, engine.RenderOptions{Scale: 1})
	_, _ = f.Annotations(1)
	want := []string{"Open", "PageCount", "RenderPage:2", "Annotations:1"}
	if len(f.Calls) != len(want) {
		t.Fatalf("Calls = %v, quer %v", f.Calls, want)
	}
	for i := range want {
		if f.Calls[i] != want[i] {
			t.Fatalf("Calls = %v, quer %v", f.Calls, want)
		}
	}
}

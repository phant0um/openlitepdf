//go:build integration

package pdfium

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/klippa-app/go-pdfium/requests"
	"github.com/tetratelabs/wazero"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// testdataPath resolve um fixture a partir deste pacote (internal/engine/pdfium).
// WHY absoluto: o teste de isolamento passa caminho do host ao motor, e o caminho
// precisa existir independente do diretório de trabalho do `go test`.
func testdataPath(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func newEngine(t *testing.T) *Engine {
	t.Helper()
	e, err := New(context.Background(), Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e
}

func openFixture(t *testing.T, e *Engine, name string) {
	t.Helper()
	f, err := os.Open(testdataPath(t, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := e.Open(context.Background(), f); err != nil {
		t.Fatalf("Open %s: %v", name, err)
	}
}

// isolationHolds diz se o motor NÃO enxerga o arquivo do host. Usa um caminho absoluto
// de um PDF real: com FS vazio o PDFium responde "unable to read file"; com "/" montado
// abre o arquivo. Um PDF real evita o falso sinal de /etc/hosts, que com FS montado
// falha por formato e pareceria isolado (spike A1).
func isolationHolds(e *Engine, path string) bool {
	_, err := e.inst.OpenDocument(&requests.OpenDocument{FilePath: &path})
	return err != nil
}

func TestPageCountBasico(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "basic.pdf")

	n, err := e.PageCount()

	if err != nil {
		t.Fatalf("PageCount: %v", err)
	}
	if n < 2 {
		t.Fatalf("PageCount = %d, quer >= 2 (basic.pdf tem a página 2 com texto, spike A1)", n)
	}
}

// AC4.14: o leitor é fechado logo após o Open. Se os bytes não estivessem em memória,
// PageInfo falharia com "incorrect page".
func TestDocumentoSobreviveAoFechamentoDoLeitor(t *testing.T) {
	e := newEngine(t)
	f, err := os.Open(testdataPath(t, "basic.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Open(context.Background(), f); err != nil {
		t.Fatalf("Open: %v", err)
	}
	f.Close()

	info, err := e.PageInfo(1)

	if err != nil {
		t.Fatalf("PageInfo depois de fechar o leitor: %v", err)
	}
	if info.MediaBox.X1 <= info.MediaBox.X0 {
		t.Fatalf("MediaBox inválida: %+v", info.MediaBox)
	}
	// Contrato 1-based: 0 e n+1 caem fora, com o mesmo sentinela do fake.
	n, err := e.PageCount()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []int{0, n + 1} {
		if _, err := e.PageInfo(p); !errors.Is(err, domain.ErrPageRange) {
			t.Errorf("PageInfo(%d) = %v; quer ErrPageRange", p, err)
		}
	}
}

// AC6.3: com a config de produção o motor não enxerga o host.
func TestIsolamentoEmProducao(t *testing.T) {
	e := newEngine(t)
	if !isolationHolds(e, testdataPath(t, "basic.pdf")) {
		t.Fatal("o motor leu um caminho do host com a config de produção")
	}
}

// AC6.3 negativo plantado: montar "/" tem que fazer o teste acima reprovar. Se o
// isolationHolds continuar true com "/" montado, o detector não detecta nada.
func TestIsolamentoNegativoPlantado(t *testing.T) {
	restore := fsConfigHook
	fsConfigHook = func() wazero.FSConfig {
		return wazero.NewFSConfig().WithDirMount("/", "/")
	}
	t.Cleanup(func() { fsConfigHook = restore })

	e := newEngine(t)
	if isolationHolds(e, testdataPath(t, "basic.pdf")) {
		t.Fatal("FS montado em / e isolamento ainda diz 'holds': o teste não detecta a quebra")
	}
}

// AC6.1 (parcial, o resto é de T023/T024): documento acima do teto de páginas abre, e
// PageCount recusa com ErrTooManyPages.
func TestPageCountRecusaMuitasPaginas(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "hostile-many-pages.pdf")

	_, err := e.PageCount()

	if !errors.Is(err, domain.ErrTooManyPages) {
		t.Fatalf("PageCount = %v, quer ErrTooManyPages", err)
	}
}

// AC6.10: teto reduzido (32 páginas de 64 KiB, abaixo do piso de 289 do módulo) faz a
// criação do motor reprovar com erro, sem panic.
func TestTetoDeMemoriaReduzidoDevolveErro(t *testing.T) {
	restore := memoryPagesHook
	memoryPagesHook = func() uint32 { return 32 }
	t.Cleanup(func() { memoryPagesHook = restore })

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic com teto reduzido: %v", r)
		}
	}()
	e, err := New(context.Background(), Options{})
	if err == nil {
		_ = e.Close()
		t.Fatal("New aceitou teto abaixo do piso do módulo; quer erro")
	}
}

// AC6.10 negativo plantado: sem WithMemoryLimitPages (hook 0), o mesmo caminho abre.
// Prova que é o teto, e não outra coisa, que faz o teste acima reprovar.
func TestTetoDeMemoriaNegativoPlantado(t *testing.T) {
	restore := memoryPagesHook
	memoryPagesHook = func() uint32 { return 0 }
	t.Cleanup(func() { memoryPagesHook = restore })

	e, err := New(context.Background(), Options{})
	if err != nil {
		t.Fatalf("New sem teto: %v", err)
	}
	t.Cleanup(func() { _ = e.Close() })
	openFixture(t, e, "basic.pdf")
}

// Recarga: ctx cancelado derruba a instância; reload com ctx novo devolve o documento.
func TestRecargaDepoisDeCancelamento(t *testing.T) {
	e, err := New(context.Background(), Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = e.Close() })
	openFixture(t, e, "basic.pdf")

	// Simula o que um prazo de página estourado faz: cancela o ctx da instância, e o
	// WithCloseOnContextDone fecha o módulo WASM.
	e.instCancel()

	// A chamada seguinte, sem reload manual, recria a instância e reabre os bytes.
	if n, err := e.PageCount(); err != nil || n < 2 {
		t.Fatalf("PageCount depois da instância morta = %d, %v; quer >= 2", n, err)
	}
}

// Regressão: o ctx curto de quem chama New ou RenderPage não pode matar a instância.
// Se matasse, cada ação da UI recriaria o runtime WASM (spike A16: pior em RSS e tempo).
func TestCtxDoChamadorNaoMataInstancia(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	e, err := New(ctx, Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = e.Close() })
	openFixture(t, e, "basic.pdf")
	rctx, rcancel := context.WithTimeout(context.Background(), time.Minute)
	if _, err := e.RenderPage(rctx, 1, engine.RenderOptions{Scale: 1}); err != nil {
		t.Fatalf("RenderPage: %v", err)
	}
	inst := e.inst
	cancel()
	rcancel()
	// Dá tempo para um AfterFunc indevido rodar e o módulo fechar.
	time.Sleep(200 * time.Millisecond)
	if e.instCtx.Err() != nil {
		t.Fatal("cancelar o ctx do chamador matou a instância")
	}
	if _, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 1}); err != nil {
		t.Fatalf("RenderPage depois: %v", err)
	}
	if e.inst != inst {
		t.Fatal("a instância foi recriada sem prazo estourado")
	}
}

// openRenderFixture sobe o motor com os hooks já ajustados pelo teste e abre o fixture.
// WHY hooks antes do New: teto e prazo são lidos na criação; trocá-los depois não vale.
// Cada teste restaura o hook com Cleanup, porque são globais do pacote.
func openRenderFixture(t *testing.T, name string) *Engine {
	t.Helper()
	e := newEngine(t)
	openFixture(t, e, name)
	return e
}

// AC1.1: basic.pdf pág. 1 a 144 dpi (Scale 2) sai com MediaBox x 2, e o canto é branco.
// O fundo branco confirma só o preenchimento; a ordem de canais fica sem prova aqui.
func TestRenderBasicoEscala2(t *testing.T) {
	e := openRenderFixture(t, "basic.pdf")
	info, err := e.PageInfo(1)
	if err != nil {
		t.Fatal(err)
	}
	img, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 2})
	if err != nil {
		t.Fatalf("RenderPage: %v", err)
	}
	wantW := int(math.Ceil((info.MediaBox.X1 - info.MediaBox.X0) * 2))
	wantH := int(math.Ceil((info.MediaBox.Y1 - info.MediaBox.Y0) * 2))
	if img.Bounds().Dx() != wantW || img.Bounds().Dy() != wantH {
		t.Fatalf("bounds = %v; quer %dx%d", img.Bounds(), wantW, wantH)
	}
	if got := img.RGBAAt(0, 0); got != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("canto = %v; quer branco", got)
	}
}

// AC2.4: escala que passa de 64 MP é recusada antes de qualquer render; escala inválida é
// ErrRenderSize. O prazo de 1 s confirma que nada rodou no motor.
func TestRenderRecusaAntesDeAlocar(t *testing.T) {
	e := openRenderFixture(t, "basic.pdf")

	start := time.Now()
	_, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 100000.0 / 72})
	if !errors.Is(err, domain.ErrPageTooLarge) {
		t.Fatalf("escala 100000/72: err = %v; quer ErrPageTooLarge", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("recusa levou %s; quer < 1 s (render não deveria rodar)", d)
	}

	for _, s := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if _, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: s}); !errors.Is(err, domain.ErrRenderSize) {
			t.Errorf("escala %v: err = %v; quer ErrRenderSize", s, err)
		}
	}
}

// Contrato 1-based: 0 e n+1 caem fora com ErrPageRange, como em PageInfo.
func TestRenderPaginaForaDoIntervalo(t *testing.T) {
	e := openRenderFixture(t, "basic.pdf")
	n, err := e.PageCount()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []int{0, n + 1} {
		if _, err := e.RenderPage(context.Background(), p, engine.RenderOptions{Scale: 1}); !errors.Is(err, domain.ErrPageRange) {
			t.Errorf("RenderPage(%d) = %v; quer ErrPageRange", p, err)
		}
	}
}

// AC6.5: prazo de 1 ms estoura um render de ~31 MP (basic.pdf a Scale 8). O erro vira
// ErrRenderTimeout e, depois do cancelamento, o render seguinte com prazo normal funciona
// (a instância foi fechada e recriada).
func TestRenderEstouraPrazoEDepoisRecupera(t *testing.T) {
	restore := pageTimeoutHook
	pageTimeoutHook = func() time.Duration { return time.Millisecond }
	t.Cleanup(func() { pageTimeoutHook = restore })
	e := openRenderFixture(t, "basic.pdf")

	_, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 8})
	if !errors.Is(err, domain.ErrRenderTimeout) {
		t.Fatalf("render com prazo de 1 ms: err = %v; quer ErrRenderTimeout", err)
	}

	pageTimeoutHook = restore
	if _, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 1}); err != nil {
		t.Fatalf("render depois do cancelamento: %v", err)
	}
}

// AC6.5 negativo plantado: com o prazo de produção, o mesmo render pesado passa. Isso
// prova que foi o prazo que cortou no teste acima, e não o render em si.
func TestRenderPesadoPassaComPrazoNormal(t *testing.T) {
	e := openRenderFixture(t, "basic.pdf")
	start := time.Now()
	img, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 8})
	if err != nil {
		t.Fatalf("render com prazo normal: %v", err)
	}
	t.Logf("render pesado (Scale 8, %dx%d) em %s", img.Bounds().Dx(), img.Bounds().Dy(), time.Since(start))
}

// Ctx do chamador cancelado antes da chamada: erro de contexto, e a chamada seguinte
// funciona sem recriar nada manualmente.
func TestRenderCtxCanceladoPeloChamador(t *testing.T) {
	e := openRenderFixture(t, "basic.pdf")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := e.RenderPage(ctx, 1, engine.RenderOptions{Scale: 1})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RenderPage com ctx cancelado: err = %v; quer context.Canceled", err)
	}
	if _, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 1}); err != nil {
		t.Fatalf("render depois do ctx cancelado: %v", err)
	}
}

// AC6.10: teto de 512 páginas (32 MiB) e render de ~40 MP (Scale 9 sobre a carta) devolve
// erro sem panic. O render precisa de ~157 MB de bitmap, então estoura o teto.
func TestRenderTetoDeMemoriaDevolveErro(t *testing.T) {
	restore := memoryPagesHook
	memoryPagesHook = func() uint32 { return 512 }
	t.Cleanup(func() { memoryPagesHook = restore })
	e := openRenderFixture(t, "basic.pdf")

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic com teto de 512 páginas: %v", r)
		}
	}()
	if _, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 9}); err == nil {
		t.Fatal("render de ~40 MP com teto de 32 MiB passou; quer erro")
	}
}

// Anotações: com FPDF_ANNOT a anotação aparece e a página sai diferente. Medido com
// hidden-dup-oc.pdf: 28 bytes (7 pixels) mudam; os outros fixtures com /Annot não mudam
// nada. A diferença é pequena, então o teste exige só que mude alguma coisa.
func TestRenderAnotacaoMudaPixels(t *testing.T) {
	e := openRenderFixture(t, "hidden-dup-oc.pdf")
	sem, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 1})
	if err != nil {
		t.Fatalf("sem anotação: %v", err)
	}
	com, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 1, Annotations: true})
	if err != nil {
		t.Fatalf("com anotação: %v", err)
	}
	if bytes.Equal(sem.Pix, com.Pix) {
		t.Fatal("FPDF_ANNOT não mudou nenhum pixel do fixture com anotação")
	}
}

// AC6.10 negativo plantado: sem teto (hook 0) o mesmo render passa. Prova que é o teto
// que reprova no teste acima.
func TestRenderSemTetoPassaMesmoRender(t *testing.T) {
	restore := memoryPagesHook
	memoryPagesHook = func() uint32 { return 0 }
	t.Cleanup(func() { memoryPagesHook = restore })
	e := openRenderFixture(t, "basic.pdf")

	img, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 9})
	if err != nil {
		t.Fatalf("render de ~40 MP sem teto: %v", err)
	}
	if img.Bounds().Dx()*img.Bounds().Dy() < 39_000_000 {
		t.Fatalf("bounds %v; quer ~40 MP", img.Bounds())
	}
}

// AC2.2: os bookmarks de outline.pdf saem com título e página 1-based. Os valores vêm de
// buildOutline em testdata/gen/fixtures.go: Capitulo 1 aponta para a página 1, Capitulo 2 para a 2.
func TestOutlineDoOutlinePdf(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "outline.pdf")
	items, err := e.Outline()
	if err != nil {
		t.Fatalf("Outline: %v", err)
	}
	want := []struct {
		title string
		page  int
	}{{"Capitulo 1", 1}, {"Capitulo 2", 2}}
	if len(items) != len(want) {
		t.Fatalf("itens = %d; quer %d", len(items), len(want))
	}
	for i, w := range want {
		if items[i].Title != w.title || items[i].Page != w.page {
			t.Errorf("item %d = %q na página %d; quer %q na página %d", i, items[i].Title, items[i].Page, w.title, w.page)
		}
	}
}

// basic.pdf não tem sumário: a lista sai vazia e sem erro.
func TestOutlineVazioSemSumario(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "basic.pdf")
	items, err := e.Outline()
	if err != nil || len(items) != 0 {
		t.Fatalf("basic.pdf: items = %v, err = %v; quer vazio e nil", items, err)
	}
}

// Hostil: Outline tem que terminar. hostile-circular.pdf não tem sumário (buildCircular só
// faz a árvore de páginas circular), então aqui se prova o término no arquivo; a guarda de
// ciclo do sumário é coberta pelo teste puro de walkGuard. Erro é aceito, travar não.
func TestOutlineTerminaEmPdfHostil(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "hostile-circular.pdf")
	done := make(chan error, 1)
	go func() {
		_, err := e.Outline()
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Logf("Outline devolveu erro (aceito, não travou): %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Outline não terminou em 10 s")
	}
}

// AC6.6: actions.pdf tem uma ação por link, na ordem de buildActions. Os tipos vêm do
// mapa do PDFium: JavaScript, Named, SubmitForm e ImportData entram como UNSUPPORTED, então
// viram Unknown. Só GoTo e URI permitida acionam. Nenhum processo filho é criado: o WASM
// não tem exec, e o teste de isolamento da sandbox cobre o resto.
func TestLinksActionsPdf(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "actions.pdf")
	links, err := e.Links(1)
	if err != nil {
		t.Fatalf("Links(1): %v", err)
	}
	// Só 9 links: /OpenAction (URI https://example.com/abrir) e /AA da página não entram.
	// Se entrassem, o tamanho passaria de 9; é o negativo do AC6.6 nesta lista.
	kinds := []domain.ActionKind{
		domain.ActionGoTo, domain.ActionURI, domain.ActionLaunch, domain.ActionGoToR,
		domain.ActionUnknown, domain.ActionUnknown, domain.ActionUnknown,
		domain.ActionGoToE, domain.ActionUnknown,
	}
	if len(links) != len(kinds) {
		t.Fatalf("links = %d; quer %d (OpenAction ou AA apareceu na lista?)", len(links), len(kinds))
	}
	for i, l := range links {
		if l.Kind != kinds[i] {
			t.Errorf("link %d: Kind = %v; quer %v", i, l.Kind, kinds[i])
		}
		// Retângulos de buildActions: x = 72, y = 600 + 30*i, altura 20.
		if wantY := float64(600 + 30*i); math.Abs(l.Rect.Y0-wantY) > 0.5 || math.Abs(l.Rect.X0-72) > 0.5 {
			t.Errorf("link %d: Rect = %+v; quer origem em (72, %v)", i, l.Rect, wantY)
		}
		d := domain.DecideAction(l.Kind, domain.TriggerLinkClick, l.URI)
		wantAct := i == 0 || i == 1
		if d.Actionable != wantAct {
			t.Errorf("link %d (%v): Actionable = %v; quer %v", i, l.Kind, d.Actionable, wantAct)
		}
	}
	if links[0].DestPage != 2 {
		t.Errorf("GoTo interno: DestPage = %d; quer 2", links[0].DestPage)
	}
	if links[1].URI != "https://example.com/ajuda" || !domain.DecideAction(links[1].Kind, domain.TriggerLinkClick, links[1].URI).Allowed {
		t.Errorf("URI https permitida: URI = %q; quer https://example.com/ajuda e Allowed", links[1].URI)
	}
	// A mesma URI como /OpenAction não abre nada: é ignorada fora do clique.
	if d := domain.DecideAction(domain.ActionURI, domain.TriggerOpenAction, links[1].URI); !d.Ignored || d.Actionable {
		t.Errorf("URI em OpenAction: %+v; quer ignorada", d)
	}
}

// Página 2 de actions.pdf não tem anotação: lista vazia e nil. Página 0 e n+1 são
// ErrPageRange, como em RenderPage.
func TestLinksPaginaSemLinkEFaixa(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "actions.pdf")
	if links, err := e.Links(2); err != nil || len(links) != 0 {
		t.Fatalf("Links(2): %v, %v; quer vazio e nil", links, err)
	}
	for _, p := range []int{0, 3} {
		if _, err := e.Links(p); !errors.Is(err, domain.ErrPageRange) {
			t.Errorf("Links(%d): err = %v; quer ErrPageRange", p, err)
		}
	}
}

//go:build integration

package pdfium

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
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

// unicaAnotacao abre a página e exige exatamente uma anotação. Os fixtures hidden-dup têm uma
// só; se aparecer outra, o teste para aqui em vez de comparar a anotação errada.
func unicaAnotacao(t *testing.T, e *Engine, page int) engine.AnnotInfo {
	t.Helper()
	got, err := e.Annotations(page)
	if err != nil {
		t.Fatalf("Annotations(%d): %v", page, err)
	}
	if len(got) != 1 {
		t.Fatalf("anotações = %d; quer 1", len(got))
	}
	return got[0]
}

// hostile-hidden-dup.pdf (testdata/gen/fixtures.go, buildHostileHiddenDup): Highlight, Rect
// [72 688 200 700], QuadPoints [72 700 200 700 72 688 200 688], /F 2 (Hidden), /CA 1, sem /OC,
// sem /Contents, /NM "olp-" + 32 hex. Invisível pela flag Hidden.
func TestAnotacaoHiddenDupFlagHidden(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "hostile-hidden-dup.pdf")
	a := unicaAnotacao(t, e, 1)
	if a.Subtype != "Highlight" {
		t.Errorf("Subtype = %q; quer Highlight", a.Subtype)
	}
	if a.Rect != (domain.Rect{X0: 72, Y0: 688, X1: 200, Y1: 700}) {
		t.Errorf("Rect = %+v; quer 72,688,200,700", a.Rect)
	}
	if a.Flags != engine.FlagHidden {
		t.Errorf("Flags = %b; quer só FlagHidden", a.Flags)
	}
	if a.CA != 1 || a.HasOC {
		t.Errorf("CA = %v, HasOC = %v; quer CA 1 e sem OC", a.CA, a.HasOC)
	}
	if a.Contents != "" {
		t.Errorf("Contents = %q; quer vazio", a.Contents)
	}
	if !strings.HasPrefix(a.NM, "olp-") || len(a.NM) != 36 {
		t.Errorf("NM = %q; quer olp- + 32 hex", a.NM)
	}
	if a.AnnotsIndex != 0 || a.Page != 1 {
		t.Errorf("AnnotsIndex = %d, Page = %d; quer 0 e 1", a.AnnotsIndex, a.Page)
	}
	if a.Visible() {
		t.Error("Visible() = true; a flag Hidden tem que torná-la invisível (ADR 0005 Emenda 1)")
	}
}

// Quad: o highlight de referência tem um quad só, e as 8 coordenadas saem na ordem do
// /QuadPoints gravado (x1,y1 .. x4,y4). ADR 0005 exige essa ordem; trocar não passa.
func TestAnotacaoQuadNaOrdemDoArquivo(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "hostile-hidden-dup.pdf")
	a := unicaAnotacao(t, e, 1)
	want := domain.Quad{72, 700, 200, 700, 72, 688, 200, 688}
	if len(a.Quads) != 1 || a.Quads[0] != want {
		t.Fatalf("Quads = %v; quer [%v]", a.Quads, want)
	}
}

// hidden-dup-oc.pdf (buildHiddenDupOC): Highlight com /F 4 (Print), /OC para OCG em /OFF,
// /AP com conteúdo desenhável, /CA 1. A única causa de invisibilidade é a presença do /OC.
func TestAnotacaoHiddenDupOC(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "hidden-dup-oc.pdf")
	a := unicaAnotacao(t, e, 1)
	if a.Subtype != "Highlight" || a.Flags != engine.FlagPrint {
		t.Errorf("Subtype = %q, Flags = %b; quer Highlight e só FlagPrint", a.Subtype, a.Flags)
	}
	if !a.HasOC {
		t.Error("HasOC = false; o fixture tem /OC")
	}
	if a.CA != 1 {
		t.Errorf("CA = %v; quer 1", a.CA)
	}
	if !strings.HasPrefix(a.NM, "olp-") {
		t.Errorf("NM = %q; quer prefixo olp-", a.NM)
	}
	if a.Visible() {
		t.Error("Visible() = true; /OC presente tem que tornar a anotação invisível (Emenda 1)")
	}
}

// hidden-dup-ap.pdf (buildHiddenDupAP): Highlight com /F 4, sem /OC, /CA 1, e /AP cujo stream
// não tem operador. A Emenda 1 diz que AP vazio é invisível, mas AnnotInfo ainda não tem o
// campo para isso (entra com T037). Este teste afirma o estado atual e não a Emenda: quando
// T037 entrar, a asserção de Visible vira false.
func TestAnotacaoHiddenDupAPLacunaT037(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "hidden-dup-ap.pdf")
	a := unicaAnotacao(t, e, 1)
	if a.Flags != engine.FlagPrint || a.HasOC || a.CA != 1 {
		t.Errorf("Flags = %b, HasOC = %v, CA = %v; quer FlagPrint, sem OC, CA 1", a.Flags, a.HasOC, a.CA)
	}
	if !a.Visible() {
		t.Error("Visible() = false; o campo de AP ainda não existe, então hoje o esperado é true (lacuna até T037)")
	}
}

// basic.pdf página 1 não tem anotação: lista vazia e nil, não erro.
func TestAnotacoesPaginaSemAnotacao(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "basic.pdf")
	got, err := e.Annotations(1)
	if err != nil || len(got) != 0 {
		t.Fatalf("basic.pdf p1: %v, err = %v; quer vazio e nil", got, err)
	}
}

// Página fora do intervalo (0 e n+1) é ErrPageRange, como em Links e PageInfo.
func TestAnotacoesPaginaForaDoIntervalo(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "basic.pdf")
	for _, p := range []int{0, 4} {
		if _, err := e.Annotations(p); !errors.Is(err, domain.ErrPageRange) {
			t.Errorf("Annotations(%d) err = %v; quer ErrPageRange", p, err)
		}
	}
}

// buildPaginaComAnotacoes monta um PDF de uma página com n anotações /Square. WHY à mão: o
// gerador de fixtures é outro pacote, e um PDF de 10.001 anotações não deve morar no repo.
// Objetos fixos: 1 catálogo, 2 páginas, 3 página; anotações em 4..n+3. A xref precisa do
// offset de cada objeto em bytes, então cada obj() anota buf.Len() antes de escrever.
func buildPaginaComAnotacoes(n int) []byte {
	var buf bytes.Buffer
	total := n + 4
	offs := make([]int, total)
	obj := func(num int, body string) {
		offs[num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", num, body)
	}
	buf.WriteString("%PDF-1.7\n")
	refs := make([]string, n)
	for i := range refs {
		refs[i] = fmt.Sprintf("%d 0 R", i+4)
	}
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj(3, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Annots [%s] >>", strings.Join(refs, " ")))
	for i := 0; i < n; i++ {
		obj(i+4, "<< /Type /Annot /Subtype /Square /Rect [10 10 20 20] >>")
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", total)
	// Cada entrada tem 20 bytes exatos (10 + espaço + 5 + espaço + n + espaço + \n): a xref
	// fica certa só com essa largura fixa.
	for num := 1; num < total; num++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offs[num])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", total, xref)
	return buf.Bytes()
}

// AC6.12: mais de 10.000 anotações, a lista para em 10.000 com ErrAnnotsTruncated. O tempo
// da enumeração sai no log; o prazo por página (e.deadline) cobre o caso de estourar.
func TestAnotacoesTetoAC612(t *testing.T) {
	e := newEngine(t)
	if err := e.Open(context.Background(), bytes.NewReader(buildPaginaComAnotacoes(10001))); err != nil {
		t.Fatalf("Open: %v", err)
	}
	inicio := time.Now()
	got, err := e.Annotations(1)
	t.Logf("enumeração de 10.001 anotações: %s", time.Since(inicio))
	if len(got) != domain.MaxAnnotsListed {
		t.Errorf("len = %d; quer %d", len(got), domain.MaxAnnotsListed)
	}
	if !errors.Is(err, engine.ErrAnnotsTruncated) {
		t.Errorf("err = %v; quer ErrAnnotsTruncated", err)
	}
}

// Controle do teto: com 3 anotações, a lista sai inteira e sem aviso.
func TestAnotacoesControleSemTeto(t *testing.T) {
	e := newEngine(t)
	if err := e.Open(context.Background(), bytes.NewReader(buildPaginaComAnotacoes(3))); err != nil {
		t.Fatalf("Open: %v", err)
	}
	got, err := e.Annotations(1)
	if err != nil || len(got) != 3 {
		t.Fatalf("len = %d, err = %v; quer 3 e nil", len(got), err)
	}
	if got[0].Subtype != "Square" || got[2].AnnotsIndex != 2 {
		t.Errorf("subtipo %q, índice do último %d; quer Square e 2", got[0].Subtype, got[2].AnnotsIndex)
	}
}

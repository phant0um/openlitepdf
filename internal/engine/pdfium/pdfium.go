// Package pdfium é o adapter do motor real: PDFium compilado em WASM, rodado pelo
// wazero através do go-pdfium. Ele traduz tudo para os tipos de engine e domain, para
// que o resto do app não dependa do go-pdfium.
package pdfium

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"strings"
	"time"

	gopdfium "github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	pdferr "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/responses"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"

	"openlitepdf/internal/cache"
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// instanceTimeout é o tempo que GetInstance espera por um worker livre. O pool tem um
// worker só, então a espera só acontece se outra chamada ainda segura a instância.
const instanceTimeout = 30 * time.Second

// Options configura o adapter. CacheDir vazio desliga o cache de compilação do wazero.
type Options struct {
	// CacheDir guarda o cache de compilação do wazero. Sem ele, cada processo compila o
	// PDFium do zero e o init leva ~1,2 s; com ele o init cai para ~40 ms (spike A4).
	CacheDir string
	// OnRecover avisa quando o cache corrompido foi apagado e recompilado (AC7.3). Nil é silencioso.
	// WHY no Options e não no retorno: New devolve só o motor, e o doctor precisa do aviso sem mudar
	// a assinatura que o render usa.
	OnRecover func(cause error)
}

// Engine é o adapter. Uma instância = um documento aberto (contrato de engine.Engine).
type Engine struct {
	opt Options

	// instCtx é o contexto que o wazero vigia para a instância atual. WHY guardado aqui e
	// não o ctx do chamador: cada render ganha seu próprio prazo, e o prazo precisa
	// derrubar esta instância (o wazero só observa o ctx dado a ela). Quando instCtx
	// morre, ensure sabe que a instância caiu e sobe outra.
	instCtx    context.Context
	instCancel context.CancelFunc
	pool       gopdfium.Pool
	inst       gopdfium.Pdfium

	// doc é a referência do PDFium. Vazio = nenhum documento aberto.
	doc references.FPDF_DOCUMENT

	// data guarda o PDF inteiro em memória. WHY: o PDFium lê o documento de forma
	// preguiçosa; se o leitor do chamador fosse fechado cedo, a próxima página falharia
	// com "incorrect page" (AC4.14). Os bytes na memória desacoplam o documento do leitor.
	data []byte

	// pages é a contagem bruta de páginas do documento aberto, lida uma vez no openDoc.
	// WHY: o documento não muda enquanto está aberto, e cada PageInfo (e cada checagem de
	// limite de Annotations, Links, Search, Selection) chamava FPDF_GetPageCount no WASM,
	// ou seja, N páginas davam N chamadas extras. pagesOK diz se o valor é deste
	// documento; closeDoc, dropInstance e Close o zeram, para nunca servir contagem antiga.
	pages   int
	pagesOK bool

	// chamadasContagem conta as chamadas reais a FPDF_GetPageCount no WASM. Só os testes
	// leem: é o seam que prova que o cache evita o motor, sem mudar a API pública.
	chamadasContagem int
}

// New sobe o motor. O ctx vale para o runtime inteiro: cancelá-lo derruba a instância.
func New(ctx context.Context, opt Options) (*Engine, error) {
	e := &Engine{opt: opt}
	if err := e.reload(ctx); err != nil {
		return nil, err
	}
	return e, nil
}

// Open lê o PDF do leitor e abre o documento no motor. Confere o tamanho antes de ler
// e antes de tocar no motor: um arquivo acima do teto é recusado sem custo de WASM.
func (e *Engine) Open(ctx context.Context, r io.ReadSeeker) error {
	// Seek até o fim dá o tamanho sem ler. Voltamos ao início porque a leitura parte de 0.
	size, err := r.Seek(0, io.SeekEnd)
	if err != nil {
		return fmt.Errorf("medir arquivo: %w", err)
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("voltar ao início: %w", err)
	}
	if err := domain.CheckFileSize(size); err != nil {
		return err
	}

	// O Seek pode mentir num leitor hostil, por isso o tamanho declarado não basta:
	// readCapped corta a leitura em ReadCapBytes e a checagem abaixo cobre o resto.
	data, err := readCapped(r, domain.ReadCapBytes)
	if err != nil {
		return fmt.Errorf("ler arquivo: %w", err)
	}
	if int64(len(data)) > domain.MaxFileBytes {
		return domain.ErrFileTooLarge
	}

	if err := e.ensure(ctx); err != nil {
		return err
	}
	e.closeDoc()
	e.data = data
	return e.openDoc()
}

// PageCount devolve o número de páginas já validado contra os tetos de domain. Usa a
// contagem guardada no open; só volta ao motor se o cache estiver vazio (open não
// conseguiu contar). WHY o teto roda a cada chamada: é função pura e barata, e assim o
// ErrTooManyPages sai igual com ou sem cache.
func (e *Engine) PageCount() (int, error) {
	if e.doc == "" {
		return 0, engine.ErrNotOpen
	}
	// Um prazo de página estourado derruba a instância; ensure recria e reabre os bytes
	// em memória (e reabre o cache), então PageCount (e PageInfo, que passa por aqui) se
	// recupera sozinho.
	if err := e.ensure(context.Background()); err != nil {
		return 0, err
	}
	if !e.pagesOK {
		n, err := e.contaMotor()
		if err != nil {
			return 0, err
		}
		e.pages, e.pagesOK = n, true
	}
	if err := domain.CheckPageCount(e.pages); err != nil {
		return 0, err
	}
	return e.pages, nil
}

// contaMotor chama FPDF_GetPageCount no WASM, sob prazo. Único ponto que conta a chamada
// real ao motor. WHY o prazo: contar páginas também entra no PDFium; sem prazo, um PDF
// hostil travaria a UI nesta chamada sem nenhum limite.
func (e *Engine) contaMotor() (int, error) {
	var n int
	err := e.prazoCarga("contagem de páginas", func() error {
		e.chamadasContagem++
		res, err := e.inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: e.doc})
		if err != nil {
			return fmt.Errorf("contar páginas: %w", err)
		}
		n = res.PageCount
		return nil
	})
	return n, err
}

// PageInfo devolve o MediaBox e a rotação da página, já normalizados pelo PDFium.
func (e *Engine) PageInfo(page int) (engine.PageInfo, error) {
	// WHY PageCount e não o motor: a contagem já está guardada desde o open, então a
	// checagem de limite não custa chamada WASM.
	n, err := e.PageCount()
	if err != nil {
		return engine.PageInfo{}, err
	}
	// O contrato do Engine é 1-based (como o fake e o resto do app); o PDFium é 0-based.
	// A conversão fica só em pageRef, e o erro é o sentinela do domínio, para a CLI e a
	// UI classificarem igual ao fake.
	if page < 1 || page > n {
		return engine.PageInfo{}, fmt.Errorf("%w: página %d, documento tem %d", domain.ErrPageRange, page, n)
	}
	p := e.pageRef(page)
	// MediaBox e rotação numa só janela de prazo: as duas chamadas leem a mesma página e,
	// separadas, cada uma ganharia um prazo novo e o total poderia passar do limite.
	var info engine.PageInfo
	err = e.prazoCarga("leitura da página", func() error {
		box, err := e.inst.FPDFPage_GetMediaBox(&requests.FPDFPage_GetMediaBox{Page: p})
		if err != nil {
			return fmt.Errorf("MediaBox: %w", e.traduzCarga(err))
		}
		rot, err := e.inst.FPDFPage_GetRotation(&requests.FPDFPage_GetRotation{Page: p})
		if err != nil {
			return fmt.Errorf("rotação: %w", e.traduzCarga(err))
		}
		info = engine.PageInfo{
			MediaBox: domain.Rect{X0: float64(box.Left), Y0: float64(box.Bottom), X1: float64(box.Right), Y1: float64(box.Top)},
			Rotation: rotationDegrees(rot.PageRotation),
		}
		return nil
	})
	if err != nil {
		return engine.PageInfo{}, err
	}
	return info, nil
}

// prazoCarga roda fn sob o prazo de pageTimeout(), o mesmo de RenderPage. WHY: abrir o
// documento, contar páginas e ler MediaBox também entram no PDFium; sem prazo, um PDF
// hostil travaria a chamada. O estouro derruba a instância (instCancel) e vira
// ErrRenderTimeout, o mesmo erro do render: para o chamador a falha é a mesma.
func (e *Engine) prazoCarga(oque string, fn func() error) error {
	d := pageTimeout()
	estourou, err := rodaComPrazo(d, e.instCancel, fn)
	if estourou {
		return fmt.Errorf("%w: %s passou de %s", domain.ErrRenderTimeout, oque, d)
	}
	return err
}

// rodaComPrazo separa o cálculo do prazo do Engine para o teste unitário provar o
// mecanismo sem subir o motor. HOW: AfterFunc chama cancelInst quando o prazo vence; o
// estouro só conta se fn também falhou, porque um sucesso que chegou no fim do prazo
// não pode ser recusado. cancelInst nil vira no-op para o AfterFunc não entrar em pânico.
func rodaComPrazo(d time.Duration, cancelInst context.CancelFunc, fn func() error) (bool, error) {
	if cancelInst == nil {
		cancelInst = func() {}
	}
	rctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	stop := context.AfterFunc(rctx, cancelInst)
	err := fn()
	// stop antes de ler rctx.Err, pela mesma ordem do RenderPage: o Err reflete o que
	// aconteceu durante fn e não o cancel(), que roda logo abaixo pelo defer.
	stop()
	return err != nil && rctx.Err() != nil, err
}

// RenderPage renderiza a página 1-based em pixels exatos. Ordem das checagens: ctx,
// página, escala, teto de pixels, e só então o motor. WHY nessa ordem: tudo que recusa
// com erro barato roda antes do WASM, e o teto roda antes da alocação do bitmap.
func (e *Engine) RenderPage(ctx context.Context, page int, opt engine.RenderOptions) (*image.RGBA, error) {
	// WHY lista vazia vai direto: sem pedido de esconder o documento nem é tocado, e o caminho de
	// sempre continua exatamente o mesmo.
	if len(opt.Esconder) == 0 {
		return e.renderPagina(ctx, page, opt)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// WHY ensure antes de esconder: as flags são escritas no objeto da instância atual; sem
	// instância viva não há o que escrever.
	if err := e.ensure(ctx); err != nil {
		return nil, err
	}
	restaura, err := e.escondeAnotacoes(page, opt.Esconder)
	if err != nil {
		return nil, err
	}
	instAntes := e.instCtx
	img, err := comRestauro(restaura, func() (*image.RGBA, error) { return e.renderPagina(ctx, page, opt) })
	if err != nil {
		return nil, err
	}
	// WHY comparar a instância: se o prazo estourou no meio do render, o wazero derrubou a instância
	// e renderPagina subiu outra a partir dos bytes originais. Essa nova veio COM a marca, então a
	// imagem sairia errada sem aviso. Recusar é o único jeito honesto.
	if e.instCtx != instAntes {
		return nil, fmt.Errorf("renderizar página %d escondida: motor reiniciado no meio do render, a marca poderia voltar", page)
	}
	return img, nil
}

// renderPagina é o render de sempre, sem nada escondido. Separado para o RenderPage poder
// embrulhar o esconder em volta dele sem mudar uma linha deste caminho.
func (e *Engine) renderPagina(ctx context.Context, page int, opt engine.RenderOptions) (*image.RGBA, error) {
	// Chamador já cancelado: não sobe nem derruba instância por uma chamada que já perdeu.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := e.ensure(ctx); err != nil {
		return nil, err
	}
	info, err := e.PageInfo(page)
	if err != nil {
		return nil, err
	}
	// Impressão reduz para caber no teto (ADR 0008); tela recusa (AC2.4). Os dois caminhos
	// divergem só no cálculo do tamanho, e o teto de CheckRenderSize vale para os dois.
	var w, h int64
	if opt.Print {
		w, h, err = printPixelSize(info, opt.Scale)
	} else {
		w, h, err = pixelSize(info, opt.Scale)
	}
	if err != nil {
		return nil, err
	}
	// WHY antes do render: o teto protege a alocação do bitmap dentro do WASM e a cópia
	// no Go. Recusar aqui é o único ponto em que AC2.4 não custa memória nenhuma.
	if err := domain.CheckRenderSize(w, h); err != nil {
		return nil, err
	}

	// Flags do PDFium. FPDF_RENDER_FLAG_REVERSE_BYTE_ORDER não entra aqui porque o
	// go-pdfium já a liga quando a saída é *image.RGBA.
	flags := renderFlags(opt)

	// Prazo por render. WHY AfterFunc e não recriar a instância a cada render: recriar
	// piora o RSS (spike A16, ADR 0004). O prazo de cada chamada liga-se ao instCtx atual;
	// se estourar, o wazero derruba a instância e a próxima chamada passa por ensure.
	cancelInst := e.instCancel
	rctx, cancel := context.WithTimeout(ctx, pageTimeout())
	stop := context.AfterFunc(rctx, cancelInst)

	res, err := e.inst.RenderPageInPixels(&requests.RenderPageInPixels{
		Page:        e.pageRef(page),
		Width:       int(w),
		Height:      int(h),
		RenderFlags: flags,
	})
	// Ordem importa: stop antes de ler rctx.Err, para o Err refletir o que houve durante
	// o render e não o cancel que vem logo abaixo.
	stop()
	ctxErr := rctx.Err()
	cancel()

	if err != nil {
		if ctxErr != nil {
			return nil, pageCtxError(ctx, page)
		}
		return nil, fmt.Errorf("renderizar página %d: %w", page, e.traduzCarga(err))
	}
	if res == nil {
		return nil, fmt.Errorf("renderizar página %d: resposta vazia do motor", page)
	}
	// Cleanup libera o buffer do WASM. A cópia vem antes, porque depois do Cleanup os
	// pixels da resposta não são mais válidos.
	img, err := copyRendered(res, int(w), int(h))
	res.Cleanup()
	return img, err
}

// pixelSize converte o MediaBox e a escala em pixels. A rotação de 90 ou 270 troca
// largura e altura: o MediaBox é sem rotação, e a imagem sai na orientação da página.
func pixelSize(info engine.PageInfo, scale float64) (int64, int64, error) {
	// NaN, zero, negativo e infinito são recusados antes da conta. WHY: math.Ceil de NaN
	// ou Inf não dá um tamanho, e um tamanho sem sentido não pode chegar ao teto.
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return 0, 0, domain.ErrRenderSize
	}
	bw := math.Abs(info.MediaBox.X1 - info.MediaBox.X0)
	bh := math.Abs(info.MediaBox.Y1 - info.MediaBox.Y0)
	if info.Rotation == 90 || info.Rotation == 270 {
		bw, bh = bh, bw
	}
	w, err := ceilPixels(bw, scale)
	if err != nil {
		return 0, 0, err
	}
	h, err := ceilPixels(bh, scale)
	if err != nil {
		return 0, 0, err
	}
	return w, h, nil
}

// ceilPixels arredonda para cima. WHY o teto aqui: um MediaBox enorme com escala alta
// estoura o int antes de chegar a CheckRenderSize; recusar já com ErrPageTooLarge evita a conta.
func ceilPixels(pt, scale float64) (int64, error) {
	f := math.Ceil(pt * scale)
	if f > math.MaxInt32 {
		return 0, domain.ErrPageTooLarge
	}
	return int64(f), nil
}

// printPixelSize calcula o tamanho da impressão (ADR 0008). Diferente de pixelSize, não recusa
// página grande: reduz a proporção até caber em MaxRenderPixels, porque imprimir uma página
// gigante a menos resolução é melhor que não imprimir. WHY math.Ceil antes de FitPixels:
// FitPixels faz floor, então passar o valor já arredondado para cima deixa a página que
// cabe no teto com o mesmo tamanho de pixelSize (sem perder um pixel de borda).
// Não chama ceilPixels: ceilPixels recusa acima de MaxInt32 com ErrPageTooLarge, e no modo
// impressão essa recusa é justamente o que não se quer.
func printPixelSize(info engine.PageInfo, scale float64) (int64, int64, error) {
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return 0, 0, domain.ErrRenderSize
	}
	bw := math.Abs(info.MediaBox.X1 - info.MediaBox.X0)
	bh := math.Abs(info.MediaBox.Y1 - info.MediaBox.Y0)
	if info.Rotation == 90 || info.Rotation == 270 {
		bw, bh = bh, bw
	}
	// `!(bw > 0 && bh > 0)` também pega NaN, que comparações normais deixariam passar.
	if !(bw > 0 && bh > 0) {
		return 0, 0, domain.ErrRenderSize
	}
	fw := math.Ceil(bw * scale)
	fh := math.Ceil(bh * scale)
	// Infinito aqui (MediaBox enorme vezes escala) quebraria a raiz de FitPixels e daria NaN.
	if math.IsInf(fw, 0) || math.IsInf(fh, 0) || math.IsNaN(fw) || math.IsNaN(fh) {
		return 0, 0, domain.ErrRenderSize
	}
	// Mínimo de 1 px: um arredondamento para zero (página minúscula ou reduzida) não pode
	// sair como imagem sem pixel, que CheckRenderSize recusaria.
	w, h := domain.FitPixels(math.Max(fw, 1), math.Max(fh, 1))
	return max(w, 1), max(h, 1), nil
}

// renderFlags monta as flags do PDFium. Impressão sempre liga ANNOT: o ADR 0008 quer as
// anotações no papel, então não depende de opt.Annotations. A flag PRINTING fica só na
// impressão, porque ela muda o desenho (o motor pode pular o que é só de tela).
// Vive numa função pura para o teste provar as flags sem subir o motor.
func renderFlags(opt engine.RenderOptions) enums.FPDF_RENDER_FLAG {
	var flags enums.FPDF_RENDER_FLAG
	if opt.Annotations || opt.Print {
		flags |= enums.FPDF_RENDER_FLAG_ANNOT
	}
	if opt.Print {
		flags |= enums.FPDF_RENDER_FLAG_PRINTING
	}
	return flags
}

// copyRendered move os pixels para um *image.RGBA próprio do Go. WHY linha a linha:
// o stride da imagem do motor pode diferir de w*4, e copiar só o miolo de cada linha
// é o que deixa a imagem de saída certa em qualquer caso.
func copyRendered(res *responses.RenderPageInPixels, w, h int) (*image.RGBA, error) {
	src, ok := res.Result.RenderedImage.(*image.RGBA)
	if !ok || src.Rect.Dx() != w || src.Rect.Dy() != h {
		return nil, fmt.Errorf("imagem renderizada fora do formato esperado (%dx%d)", w, h)
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	row := w * 4
	for y := 0; y < h; y++ {
		copy(out.Pix[y*out.Stride:y*out.Stride+row], src.Pix[y*src.Stride:y*src.Stride+row])
	}
	return out, nil
}

// pageCtxError separa quem cancelou. Se o ctx do chamador já morreu, o erro é dele; se
// não morreu, quem estourou foi o prazo da página, e o erro vira ErrRenderTimeout.
func pageCtxError(ctx context.Context, page int) error {
	if cerr := ctx.Err(); cerr != nil {
		return cerr
	}
	return fmt.Errorf("%w: página %d passou de %s", domain.ErrRenderTimeout, page, pageTimeout())
}

// Close fecha documento, instância e pool. Idempotente: chamar de novo não faz nada.
func (e *Engine) Close() error {
	var errs []error
	if e.doc != "" && e.inst != nil {
		if _, err := e.inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: e.doc}); err != nil {
			errs = append(errs, err)
		}
	}
	e.doc = ""
	e.pagesOK = false
	e.data = nil
	if e.inst != nil {
		if err := e.inst.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if e.pool != nil {
		if err := e.pool.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	e.cancelInstCtx()
	e.inst, e.pool = nil, nil
	return errors.Join(errs...)
}

// reload derruba a instância atual e sobe outra com a mesma config. Se já há bytes em
// memória, reabre o documento. WHY: depois de um cancelamento de ctx o wazero fecha o
// módulo e nenhuma chamada volta a funcionar; a recarga é o único jeito de recuperar.
func (e *Engine) reload(ctx context.Context) error {
	e.dropInstance()
	if err := e.start(ctx); err != nil {
		return err
	}
	if e.data == nil {
		return nil
	}
	return e.openDoc()
}

// ensure sobe a instância só se ela não existe ou morreu (instCtx cancelado).
func (e *Engine) ensure(ctx context.Context) error {
	if e.inst != nil && e.instCtx.Err() == nil {
		return nil
	}
	return e.reload(ctx)
}

// start cria pool e instância. Com CacheDir, usa WithRecovery: cache corrompido derruba
// todo init até alguém apagar o diretório (spike A15), então o erro dispara a limpeza
// e uma nova tentativa, sem loop.
func (e *Engine) start(ctx context.Context) error {
	// O ctx do chamador só decide se vale começar: já cancelado, não constrói nada.
	// WHY a instância não herda esse ctx: na UI cada ação traz um ctx curto; se a
	// instância morresse com ele, todo render seguinte recriaria o runtime WASM, e o
	// spike A16 mediu que recriar piora RSS (~32%) e tempo (ADR 0004). A instância vive
	// até Close ou até um prazo de página estourar (AfterFunc em RenderPage).
	if err := ctx.Err(); err != nil {
		return err
	}
	var memoria error
	build := func(cacheDir string) error {
		// Ctx novo a cada tentativa: o WithRecovery pode chamar build de novo, e um ctx
		// cancelado numa tentativa derrubaria a seguinte.
		instCtx, instCancel := context.WithCancel(context.Background())
		pool, err := newPool(instCtx, cacheDir)
		if err != nil {
			instCancel()
			return recusaDoTeto(err, &memoria)
		}
		inst, err := pool.GetInstance(instanceTimeout)
		if err != nil {
			_ = pool.Close()
			instCancel()
			return recusaDoTeto(err, &memoria)
		}
		e.pool, e.inst, e.instCtx, e.instCancel = pool, inst, instCtx, instCancel
		return nil
	}
	// WHY a recusa do teto fica fora do WithRecovery: ela não é cache corrompido. Sem isso o
	// WithRecovery apagaria o cache, recompilaria e colaria a primeira falha na mensagem
	// final. O sentinela sai por memoria e o start o devolve no fim, limpo.
	var err error
	if e.opt.CacheDir == "" {
		err = build("")
	} else if err = cache.Ensure(e.opt.CacheDir); err == nil {
		err = cache.WithRecoveryNotify(e.opt.CacheDir, build, e.opt.OnRecover)
	}
	if err != nil {
		return err
	}
	return memoria
}

// dropInstance solta a instância sem fechar o documento: se ela já morreu, FPDF_CloseDocument
// falharia. Os erros são descartados de propósito, porque a instância não tem mais uso.
func (e *Engine) dropInstance() {
	e.doc = ""
	e.pagesOK = false
	if e.inst != nil {
		_ = e.inst.Close()
	}
	if e.pool != nil {
		_ = e.pool.Close()
	}
	e.cancelInstCtx()
	e.inst, e.pool = nil, nil
}

// cancelInstCtx libera o ctx da instância que acabou de sair. Depois de inst.Close, para
// o cancel não disputar com o fechamento normal do módulo.
func (e *Engine) cancelInstCtx() {
	if e.instCancel != nil {
		e.instCancel()
		e.instCancel = nil
	}
}

// closeDoc fecha só o documento anterior, sem tocar na instância.
func (e *Engine) closeDoc() {
	if e.doc != "" {
		_, _ = e.inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: e.doc})
		e.doc = ""
		e.pagesOK = false
	}
}

// openDoc abre a partir dos bytes em memória. WHY File e não FileReader: o FileReader
// depende do leitor original, e é exatamente o que AC4.14 proíbe.
func (e *Engine) openDoc() error {
	err := e.prazoCarga("abertura do documento", func() error {
		res, err := e.inst.OpenDocument(&requests.OpenDocument{File: &e.data})
		if err != nil {
			return fmt.Errorf("abrir documento: %w", e.traduzCarga(err))
		}
		e.doc = res.Document
		return nil
	})
	if err != nil {
		return err
	}
	// Guarda a contagem já no open, para PageInfo e as buscas lerem do Engine. WHY a falha
	// aqui não recusa o open: o cache fica vazio e PageCount conta de novo, com o erro de
	// sempre no lugar certo; abrir com erro novo seria mudar o contrato de Open.
	// WHY zerar antes de contar: se a contagem falhar aqui, o valor do documento anterior não
	// pode sobreviver; com pagesOK falso, PageCount volta ao motor e devolve o erro real.
	e.pagesOK = false
	if n, err := e.contaMotor(); err == nil {
		e.pages, e.pagesOK = n, true
	}
	return nil
}

// classificaCarga põe domain.ErrMalformed sobre os erros de formato que o PDFium devolve ao carregar
// documento ou página (ErrFormat, ErrPage, ErrSecurity). Sem isso o CLI cai no erro "internal":
// exit 1 sem causa, que o AC6.1 recusa. Os erros são embrulhados com %w duplo, então a causa
// original continua acessível por errors.Is.
// WHY uma função só: Open, PageInfo, render e as buscas recebem o mesmo erro do motor; cada
// ponto traduzindo por conta própria deixaria um deles de fora.
// WHY não mapear ErrPassword, ErrUnknown nem ErrFile: senha tem sentinela própria; ErrUnknown
// e ErrFile podem vir de falha nossa (leitura, memória), e rotulá-los de "malformado" esconderia o bug.
// Erros de contexto, timeout e memória ficam de fora pelo mesmo motivo: já têm sentinela.
// Trap do WASM (o PDFium abortou, por exemplo numa bomba de compressão que esgota o teto de
// memória) também vira ErrMalformed. WHY não ErrEngineMemory: o wazero recusa o grow sem
// avisar ninguém, e o trap não diz se a causa foi memória ou outro abort; o texto de
// ErrMalformed já cita bomba de compressão. Do trap fica só a primeira linha: as seguintes são
// o stack trace do WASM ("wasm stack trace: .$87(i32,i32)..."), que não diz nada ao usuário e
// quebraria a mensagem em várias linhas no stderr e no JSON.
// Função pura, separada do Engine, para o teste unitário cobrir os casos sem motor.
func classificaCarga(err error) error {
	if ehTrapWASM(err) {
		primeira, _, _ := strings.Cut(err.Error(), "\n")
		return fmt.Errorf("%w: %s", domain.ErrMalformed, primeira)
	}
	if errors.Is(err, pdferr.ErrFormat) || errors.Is(err, pdferr.ErrPage) || errors.Is(err, pdferr.ErrSecurity) {
		return fmt.Errorf("%w: %w", domain.ErrMalformed, err)
	}
	return err
}

// recusaDoTeto trata a recusa do wazero ao compilar o módulo quando a memória mínima do PDFium
// passa do teto (WithMemoryLimitPages). Essa recusa sai de newPool e GetInstance, nunca passava
// por classificaCarga, e sem tradução cai no CLI como "internal". Quando é a recusa, guarda o
// sentinela em memoria e devolve nil, para o build não ser tratado como cache corrompido.
// WHY só o sentinela, sem o texto do wazero: domain.Classify anexa ao catálogo o que sobra
// depois do sentinela, e "section memory: min 289 pages..." é detalhe interno para o usuário.
// WHY texto "over limit of": o wazero não expõe tipo de erro para essa recusa; é a frase fixa
// do erro, o mesmo recurso que ehTrapWASM usa.
func recusaDoTeto(err error, memoria *error) error {
	if err == nil || memoryPages() == 0 || !strings.Contains(err.Error(), "over limit of") {
		return err
	}
	*memoria = fmt.Errorf("%w", domain.ErrEngineMemory)
	return nil
}

// ehTrapWASM reconhece o trap do wazero ("wasm error: unreachable", "out of bounds" etc.).
// WHY por texto: o tipo do erro (wasmruntime.Error) mora num pacote internal do wazero, que
// não dá para importar; o prefixo "wasm error:" é o formato fixo desse tipo.
func ehTrapWASM(err error) bool {
	return err != nil && strings.Contains(err.Error(), "wasm error:")
}

// traduzCarga classifica o erro de uma chamada ao motor (ver classificaCarga) e, se foi trap,
// derruba a instância. WHY derrubar: o PDFium abortou no meio de uma operação, e o estado
// dele (heap, caches) não é confiável; cancelar instCtx faz o próximo ensure subir uma
// instância limpa e reabrir os bytes, o mesmo caminho do prazo de página (AC6.5).
func (e *Engine) traduzCarga(err error) error {
	if ehTrapWASM(err) && e.instCancel != nil {
		e.instCancel()
	}
	return classificaCarga(err)
}

// pageRef recebe a página 1-based do contrato e entrega o índice 0-based do PDFium.
func (e *Engine) pageRef(page int) requests.Page {
	return requests.Page{ByIndex: &requests.PageByIndex{Document: e.doc, Index: page - 1}}
}

func rotationDegrees(r enums.FPDF_PAGE_ROTATION) int {
	switch r {
	case enums.FPDF_PAGE_ROTATION_90_CW:
		return 90
	case enums.FPDF_PAGE_ROTATION_180_CW:
		return 180
	case enums.FPDF_PAGE_ROTATION_270_CW:
		return 270
	default:
		return 0
	}
}

// readCapped lê no máximo max bytes. WHY separado de Open: o teste precisa exercitar o
// corte com max pequeno, sem alocar 500 MiB de verdade.
func readCapped(r io.Reader, max int64) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, max))
}

// newPool monta o pool de um worker. Cada escolha tem um motivo:
//   - runtime com exception handling: o pdfium.wasm usa setjmp/longjmp (lowerado para EH),
//     e o default do go-pdfium já liga isso; trocar por nil perderia o recurso.
//   - FSConfig vazio e não-nil: nada montado no WASI. Com nil, o go-pdfium monta "/" e um
//     OpenDocument com caminho lê arquivos do host (AC6.3, spike A1).
//   - CloseOnContextDone: cancelar o ctx derruba o módulo em vez de deixar o render
//     rodando além do prazo (AC4.14, recarga e timeout de página).
//   - WithMemoryLimitPages só quando o teto é > 0: o teto de produção sempre é > 0.
//
// compilationWorkers é o número de threads que compilam o PDFium no primeiro uso (ver newPool).
const compilationWorkers = 4

func newPool(ctx context.Context, cacheDir string) (gopdfium.Pool, error) {
	rc := wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling)
	if cacheDir != "" {
		c, err := wazero.NewCompilationCacheWithDir(cacheDir)
		if err != nil {
			return nil, err
		}
		rc = rc.WithCompilationCache(c)
	}
	if pages := memoryPages(); pages > 0 {
		rc = rc.WithMemoryLimitPages(pages)
	}
	rc = rc.WithCloseOnContextDone(true)

	// Compilação paralela do PDFium (AC1.3, primeira abertura a frio < 1,5 s).
	// HOW: o go-pdfium passa este ctx para runtime.CompileModule, e o wazero lê dele o
	// número de workers. WHY: sem isso o wazevo compila as funções do módulo numa thread
	// só (~1,9 s no M5). Medido em T045: 4 workers dão ~0,62 s; 8 ou 15 ganham ~0,15 s a
	// mais, mas cada worker segura memória própria de compilação ao mesmo tempo e o pico de
	// RSS fica mais perto do teto de 600 MiB (AC1.4). O valor só afeta a compilação:
	// instâncias e chamadas posteriores ignoram a chave.
	ctx = experimental.WithCompilationWorkers(ctx, compilationWorkers)
	// Memória linear do WASM em reserva mmap, sem cópia a cada grow (ver linearmem.go).
	// HOW: o wazero lê o alocador deste ctx ao instanciar o módulo; o go-pdfium instancia
	// com o ctx do pool, que é este.
	ctx = experimental.WithMemoryAllocator(ctx, alocadorDoMotor())

	return webassembly.Init(webassembly.Config{
		Context:       ctx,
		MinIdle:       1,
		MaxIdle:       1,
		MaxTotal:      1,
		FSConfig:      fsConfig(),
		RuntimeConfig: rc,
	})
}

var _ engine.Engine = (*Engine)(nil)

// comRestauro roda o render e devolve as bandeiras de oculto ao estado de antes, aconteça o que
// acontecer. WHY defer (achado T407-6): sem ele, um panic no render pulava a restauração e a marca
// ficava escondida na instância; a impressão usa o mesmo motor e a marca sumiria do papel. O defer
// roda também durante o panic, que depois segue subindo normalmente. O erro do render e o da
// restauração saem juntos (errors.Join) para nenhum dos dois se perder.
func comRestauro(restaura func() error, render func() (*image.RGBA, error)) (img *image.RGBA, err error) {
	defer func() {
		if rst := restaura(); rst != nil {
			img, err = nil, errors.Join(err, rst)
		}
	}()
	return render()
}

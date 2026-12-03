package render

import (
	"context"
	"errors"
	"image"
	"sync/atomic"
	"testing"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/engine/fake"
	"openlitepdf/internal/pagecache"
)

// motorContado envolve o fake e conta quantas chamadas de render estão no ar ao mesmo tempo.
// WHY contador e não só ordem: um bug de concorrência nem sempre trava; às vezes só deixa
// dois renders se sobrepondo. O máximo passar de 1 é a prova direta de que a serialização falhou.
type motorContado struct {
	*fake.Fake
	emCurso atomic.Int32
	maximo  atomic.Int32
}

func (m *motorContado) RenderPage(ctx context.Context, pagina int, opt engine.RenderOptions) (*image.RGBA, error) {
	n := m.emCurso.Add(1)
	for {
		old := m.maximo.Load()
		if n <= old || m.maximo.CompareAndSwap(old, n) {
			break
		}
	}
	// Pausa curta para que, sem serialização, duas chamadas se sobreponham de fato.
	time.Sleep(2 * time.Millisecond)
	defer m.emCurso.Add(-1)
	return m.Fake.RenderPage(ctx, pagina, opt)
}

// novoFake monta n páginas carta pequenas, para o render não estourar o teto de pixels.
func novoFake(n int) *fake.Fake {
	f := &fake.Fake{Pages: make([]fake.FakePage, n)}
	for i := range f.Pages {
		f.Pages[i].Info = engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 60, Y1: 80}}
	}
	return f
}

// esperaTudo chama Imagem até todas as páginas estarem no cache, ou desiste com erro.
func esperaTudo(t *testing.T, r *Renderer, n int, escala float64) {
	t.Helper()
	prazo := time.Now().Add(5 * time.Second)
	for time.Now().Before(prazo) {
		todas := true
		for p := 1; p <= n; p++ {
			if _, ok := r.Imagem(p, escala); !ok {
				todas = false
			}
		}
		if todas {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("páginas não ficaram prontas no prazo")
}

// TestRendersNaoSobrepoem pede muitas páginas de uma vez, como a rolagem faz, e exige que o
// motor nunca tenha duas chamadas no ar.
func TestRendersNaoSobrepoem(t *testing.T) {
	motor := &motorContado{Fake: novoFake(30)}
	cache := pagecache.New[*image.RGBA](pagecache.DefaultBudget)
	r := Novo(cache, func() {})
	defer r.Fecha()
	if err := r.Abre(func() (engine.Engine, error) { return motor, motor.Open(context.Background(), nil) }); err != nil {
		t.Fatalf("definir motor: %v", err)
	}
	esperaTudo(t, r, 30, 1.0)
	if got := motor.maximo.Load(); got != 1 {
		t.Fatalf("chamadas simultâneas ao motor: %d, esperado 1", got)
	}
}

// TestCacheRespeitaOrcamentoSobRajada põe o orçamento em três páginas e pede dez. O total
// do cache nunca pode passar do orçamento, mesmo com a UI pedindo tudo de uma vez.
func TestCacheRespeitaOrcamentoSobRajada(t *testing.T) {
	const paginas = 10
	const escala = 1.0
	// Uma página de 60x80 em RGBA ocupa 60*80*4 bytes; o orçamento cabe três.
	tamanho := int64(60 * 80 * 4)
	orcamento := 3 * tamanho
	cache := pagecache.New[*image.RGBA](orcamento)
	r := Novo(cache, func() {})
	defer r.Fecha()
	if err := r.Abre(func() (engine.Engine, error) { f := novoFake(paginas); return f, f.Open(context.Background(), nil) }); err != nil {
		t.Fatalf("definir motor: %v", err)
	}
	// Não dá para esperar todas no cache: o orçamento só cabe três. Basta a fila andar: a
	// rajada de pedidos roda por um tempo, e depois o cache é que é julgado.
	for i := 0; i < 300; i++ {
		for p := 1; p <= paginas; p++ {
			r.Imagem(p, escala)
		}
		time.Sleep(time.Millisecond)
	}
	if got := cache.Bytes(); got > orcamento {
		t.Fatalf("cache com %d bytes, acima do orçamento %d", got, orcamento)
	}
	if got := cache.Len(); got > 3 {
		t.Fatalf("cache com %d páginas, esperado no máximo 3", got)
	}
}

// motorFechavel conta as chamadas de Close. WHY contar: o vazamento era um motor que nunca
// fecha; a prova é o contador, não a ausência de erro.
type motorFechavel struct {
	*fake.Fake
	fechos atomic.Int32
}

func (m *motorFechavel) Close() error {
	m.fechos.Add(1)
	return m.Fake.Close()
}

func TestReabrirFechaMotorAnteriorUmaVez(t *testing.T) {
	cache := pagecache.New[*image.RGBA](pagecache.DefaultBudget)
	r := Novo(cache, func() {})
	defer r.Fecha()
	a := &motorFechavel{Fake: novoFake(2)}
	b := &motorFechavel{Fake: novoFake(2)}
	if err := r.Abre(func() (engine.Engine, error) { return a, a.Open(context.Background(), nil) }); err != nil {
		t.Fatalf("abrir a: %v", err)
	}
	if err := r.Abre(func() (engine.Engine, error) { return b, b.Open(context.Background(), nil) }); err != nil {
		t.Fatalf("abrir b: %v", err)
	}
	if got := a.fechos.Load(); got != 1 {
		t.Fatalf("motor anterior fechado %d vezes, esperado 1", got)
	}
	if got := b.fechos.Load(); got != 0 {
		t.Fatalf("motor novo fechado %d vezes, esperado 0", got)
	}
}

// contaFalha conta as chamadas de render que chegam ao motor, para provar que uma página com erro
// não volta à fila a cada quadro. WHY atômico: o render roda na goroutine dona e o teste lê de fora.
type contaFalha struct {
	*fake.Fake
	n atomic.Int32
}

func (c *contaFalha) RenderPage(ctx context.Context, pagina int, opt engine.RenderOptions) (*image.RGBA, error) {
	c.n.Add(1)
	return c.Fake.RenderPage(ctx, pagina, opt)
}

// Item 4 (carregando eterno): erro real do motor marca a página como falha e ela não é pedida de
// novo. Sem a marca, a janela não teria como tirar o indicador e Imagem refaria o pedido a cada quadro.
func TestRenderFalhaMarcaESemRepedir(t *testing.T) {
	f := novoFake(1)
	f.RenderErr = errors.New("falha injetada")
	motor := &contaFalha{Fake: f}
	r := Novo(pagecache.New[*image.RGBA](pagecache.DefaultBudget), func() {})
	defer r.Fecha()
	if err := r.Abre(func() (engine.Engine, error) { return motor, motor.Open(context.Background(), nil) }); err != nil {
		t.Fatalf("definir motor: %v", err)
	}
	r.Imagem(1, 1.0)
	prazo := time.Now().Add(5 * time.Second)
	for !r.Falhou(1, 1.0) {
		if time.Now().After(prazo) {
			t.Fatal("render com erro não foi marcado como falha")
		}
		time.Sleep(time.Millisecond)
	}
	for i := 0; i < 5; i++ {
		if _, ok := r.Imagem(1, 1.0); ok {
			t.Fatal("página com falha virou imagem")
		}
	}
	time.Sleep(50 * time.Millisecond)
	if n := motor.n.Load(); n != 1 {
		t.Fatalf("RenderPage chamado %d vezes; quer 1 (falha não pode virar retry a cada quadro)", n)
	}
}

package render

import (
	"context"
	"image"
	"sync"
	"testing"
	"time"

	"openlitepdf/internal/engine"
	"openlitepdf/internal/engine/fake"
	"openlitepdf/internal/pagecache"
)

// motorRegistra guarda a ordem das páginas que chegaram ao motor. A página 1 pode ser segurada por
// uma trava, para o teste montar a fila antes de ela terminar. WHY registrar a ordem: os testes
// de vizinha provam que o render rodou (ou não rodou) pelo motor, não pela ausência no cache.
type motorRegistra struct {
	*fake.Fake
	mu    sync.Mutex
	ordem []int
	trava chan struct{} // se não nil, a página 1 espera este canal ou o cancelamento
}

func (m *motorRegistra) RenderPage(ctx context.Context, pagina int, opt engine.RenderOptions) (*image.RGBA, error) {
	m.mu.Lock()
	m.ordem = append(m.ordem, pagina)
	m.mu.Unlock()
	if pagina == 1 && m.trava != nil {
		select {
		case <-m.trava:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(travaMaxima):
		}
	}
	return m.Fake.RenderPage(ctx, pagina, opt)
}

// ordemRenders devolve uma cópia da ordem registrada até agora.
func (m *motorRegistra) ordemRenders() []int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]int(nil), m.ordem...)
}

// temRender diz se a página chegou ao motor em algum momento.
func (m *motorRegistra) temRender(pagina int) bool {
	for _, p := range m.ordemRenders() {
		if p == pagina {
			return true
		}
	}
	return false
}

// abreCom devolve a função de Abre que entrega o motor dado, no formato que os testes já usam.
func abreCom(m *motorRegistra) func() (engine.Engine, error) {
	return func() (engine.Engine, error) { return m, m.Open(context.Background(), nil) }
}

// esperaOcioso espera a goroutine dona esvaziar as três filas e soltar o trabalho em andamento.
// WHY esperar tudo e não só a vizinha: se o teste lesse o cache antes do laço acabar, uma vizinha
// ainda na fila faria a prova passar sem ter rodado nada.
func esperaOcioso(t *testing.T, r *Renderer) {
	t.Helper()
	prazo := time.Now().Add(5 * time.Second)
	for time.Now().Before(prazo) {
		r.mu.Lock()
		ocioso := r.rodando == nil && len(r.fila) == 0 && len(r.vizinhas) == 0
		r.mu.Unlock()
		if ocioso {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("renderer não ficou ocioso no prazo")
}

// TestVizinhaNaoExpulsaVisivelDoCache põe orçamento de uma página só. Com a visível no cache, a
// vizinha só entra se despejar a visível, e isso é exatamente o que AC12.3 proíbe: a página na
// tela tem de continuar no cache depois que o render da vizinha termina.
func TestVizinhaNaoExpulsaVisivelDoCache(t *testing.T) {
	// Uma página de 60x80 em RGBA ocupa 19200 bytes; o orçamento cabe só uma.
	tamanho := int64(60 * 80 * 4)
	cache := pagecache.New[*image.RGBA](tamanho)
	r := Novo(cache, func() {})
	defer r.Fecha()
	m := &motorRegistra{Fake: novoFake(3)}
	if err := r.Abre(abreCom(m)); err != nil {
		t.Fatalf("abrir: %v", err)
	}

	esperaImagem(t, r, 1)
	r.Mantem(map[Chave]bool{{Page: 1, ScaleMilli: 1000}: true})
	r.PreparaVizinha(2, 1.0)
	esperaOcioso(t, r)

	// Sem isto, a prova seria vazia: a vizinha precisa ter rodado no motor para testar o despejo.
	if !m.temRender(2) {
		t.Fatal("setup: a vizinha 2 nunca chegou ao motor, o teste não prova nada")
	}
	if _, ok := cache.Get(Chave{Page: 1, ScaleMilli: 1000}); !ok {
		t.Error("a visível saiu do cache: a vizinha expulsou a página na tela")
	}
	if _, ok := cache.Get(Chave{Page: 2, ScaleMilli: 1000}); ok {
		t.Error("a vizinha entrou no cache por cima da visível")
	}
}

// TestVizinhaEntraQuandoHaEspacoSemTocarVisivel é o contraponto: com orçamento para as duas, a
// vizinha tem de entrar. Sem isto, recusar sempre também passaria no teste de cima.
func TestVizinhaEntraQuandoHaEspacoSemTocarVisivel(t *testing.T) {
	tamanho := int64(60 * 80 * 4)
	cache := pagecache.New[*image.RGBA](2 * tamanho)
	r := Novo(cache, func() {})
	defer r.Fecha()
	m := &motorRegistra{Fake: novoFake(3)}
	if err := r.Abre(abreCom(m)); err != nil {
		t.Fatalf("abrir: %v", err)
	}

	esperaImagem(t, r, 1)
	r.Mantem(map[Chave]bool{{Page: 1, ScaleMilli: 1000}: true})
	r.PreparaVizinha(2, 1.0)
	esperaOcioso(t, r)

	if _, ok := cache.Get(Chave{Page: 2, ScaleMilli: 1000}); !ok {
		t.Error("com espaço livre a vizinha deveria estar no cache")
	}
}

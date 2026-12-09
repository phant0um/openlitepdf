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

// travaMaxima limita a espera de uma página em trava quando nada a solta nem cancela.
const travaMaxima = 3 * time.Second

// motorLento registra a ordem das chamadas de render e segura as páginas que estão em trava até o
// teste soltá-las, ou até o contexto ser cancelado. WHY trava por página: o teste decide quando o
// motor responde, então a ordem é determinística e não depende de sleep.
type motorLento struct {
	*fake.Fake
	mu     sync.Mutex
	ordem  []int
	entrou chan int // página que chegou ao motor; buffer grande para o motor nunca bloquear aqui
	trava  map[int]chan struct{}
	// canceladas marca as páginas que saíram da trava pelo ctx, e não pelo sinal do teste. WHY
	// registrar aqui e não ler ctx.Err depois: roda chama cancela ao fim de todo render, então depois
	// do fim o ctx está sempre cancelado e a leitura não provaria nada.
	canceladas map[int]bool
}

func (m *motorLento) RenderPage(ctx context.Context, pagina int, opt engine.RenderOptions) (*image.RGBA, error) {
	m.mu.Lock()
	m.ordem = append(m.ordem, pagina)
	m.mu.Unlock()
	m.entrou <- pagina
	if g, ok := m.trava[pagina]; ok {
		// WHY esperar g OU ctx: o render longo sai no cancelamento, como o motor real sai quando
		// o pedido é cancelado. Sem o ctx, a vizinha cancelada travaria o teste para sempre.
		// WHY o prazo: se o cancelamento não chegar (mutante que remove a preempção), a página ficaria
		// no motor para sempre e o Fecha do teste travaria. O prazo só limita o caminho de falha; o
		// teste reprova pelo canceladas, não pelo tempo.
		select {
		case <-g:
		case <-ctx.Done():
			m.mu.Lock()
			m.canceladas[pagina] = true
			m.mu.Unlock()
			return nil, ctx.Err()
		case <-time.After(travaMaxima):
		}
	}
	// WHY checar ctx depois da trava: uma visível que foi cancelada por engano tem de falhar aqui,
	// e o teste pega isso pelo Falhou.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return m.Fake.RenderPage(ctx, pagina, opt)
}

// ordemRenders devolve uma cópia da ordem registrada até agora.
func (m *motorLento) ordemRenders() []int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]int(nil), m.ordem...)
}

// foiCancelada diz se a página saiu da trava pelo cancelamento do contexto.
func (m *motorLento) foiCancelada(pagina int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.canceladas[pagina]
}

// novoLento monta o renderer com um motor de n páginas e as travas dadas.
func novoLento(t *testing.T, n int, trava map[int]chan struct{}) (*Renderer, *motorLento, chan struct{}) {
	t.Helper()
	m := &motorLento{
		Fake:       novoFake(n),
		entrou:     make(chan int, 64),
		trava:      trava,
		canceladas: map[int]bool{},
	}
	// avisa é chamado a cada página terminada; o canal é só o sinal de "o dono acabou um item".
	// WHY buffer e envio não bloqueante: o dono não pode travar esperando o teste ler.
	fim := make(chan struct{}, 64)
	r := Novo(pagecache.New[*image.RGBA](pagecache.DefaultBudget), func() {
		select {
		case fim <- struct{}{}:
		default:
		}
	})
	t.Cleanup(r.Fecha)
	if err := r.Abre(func() (engine.Engine, error) { return m, m.Open(context.Background(), nil) }); err != nil {
		t.Fatalf("definir motor: %v", err)
	}
	return r, m, fim
}

// esperaEntrada espera a página chegar ao motor ou falha no prazo.
func esperaEntrada(t *testing.T, m *motorLento, pagina int) {
	t.Helper()
	prazo := time.After(5 * time.Second)
	for {
		select {
		case p := <-m.entrou:
			if p == pagina {
				return
			}
		case <-prazo:
			t.Fatalf("página %d não chegou ao motor", pagina)
		}
	}
}

// esperaImagem pede a página até ela entrar no cache, ou falha no prazo.
func esperaImagem(t *testing.T, r *Renderer, pagina int) {
	t.Helper()
	prazo := time.Now().Add(5 * time.Second)
	for {
		if _, ok := r.Imagem(pagina, 1.0); ok {
			return
		}
		if time.Now().After(prazo) {
			t.Fatalf("página %d não ficou pronta no prazo", pagina)
		}
		time.Sleep(time.Millisecond)
	}
}

// TestVisivelFuraFilaDeVizinhas: com o motor ocupado numa visível, entram duas vizinhas e depois
// outra visível. A visível nova tem de rodar antes das vizinhas, mesmo tendo chegado depois.
// WHY a visível 1 na trava: é ela que mantém o laço ocupado enquanto a fila se forma, então a
// ordem que o motor vê depois é só a da prioridade.
func TestVisivelFuraFilaDeVizinhas(t *testing.T) {
	solta := make(chan struct{})
	r, m, fim := novoLento(t, 7, map[int]chan struct{}{1: solta})

	r.Imagem(1, 1.0)
	esperaEntrada(t, m, 1)

	r.PreparaVizinha(5, 1.0)
	r.PreparaVizinha(6, 1.0)
	r.Imagem(7, 1.0)

	close(solta)
	// WHY esperar o aviso de fim e não pedir Imagem: pedir de novo a vizinha 5 a promoveria a visível
	// e mudaria a ordem que o teste quer medir. O aviso chega uma vez por render terminado.
	for i := 0; i < 4; i++ {
		select {
		case <-fim:
		case <-time.After(5 * time.Second):
			t.Fatalf("renders não terminaram no prazo (feitos: %d de 4)", i)
		}
	}

	want := []int{1, 7, 5, 6}
	got := m.ordemRenders()
	if len(got) != len(want) {
		t.Fatalf("ordem do motor %v; quer %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ordem do motor %v; quer %v (visível 7 deve sair antes das vizinhas)", got, want)
		}
	}
}

// TestVisivelCancelaVizinhaEmAndamento: a vizinha 9 está no motor e não termina sozinha. Quando a
// visível 1 é pedida, a vizinha tem o contexto cancelado, a visível sai, e a vizinha não vira falha
// (AC12.2). WHY o motor da 9 só sai pelo ctx: sem o cancelamento o teste trava e falha no prazo.
func TestVisivelCancelaVizinhaEmAndamento(t *testing.T) {
	r, m, _ := novoLento(t, 9, map[int]chan struct{}{9: make(chan struct{})})

	r.PreparaVizinha(9, 1.0)
	esperaEntrada(t, m, 9)

	r.Imagem(1, 1.0)
	esperaImagem(t, r, 1)

	// WHY conferir o ctx: a vizinha tem de ter sido cancelada pela visível, não por outra razão.
	if !m.foiCancelada(9) {
		t.Fatal("vizinha 9 não foi cancelada pela visível 1")
	}
	// WHY esperar o fim da vizinha antes de olhar Falhou: a marca é gravada pelo dono, depois do render.
	// Sem a espera a leitura poderia ocorrer antes do erro e dar falso verde.
	prazo := time.Now().Add(5 * time.Second)
	for {
		r.mu.Lock()
		ainda := r.emVoo[Chave{Page: 9, ScaleMilli: 1000}] != nil
		r.mu.Unlock()
		if !ainda {
			break
		}
		if time.Now().After(prazo) {
			t.Fatal("vizinha cancelada não terminou")
		}
		time.Sleep(time.Millisecond)
	}
	if r.Falhou(9, 1.0) {
		t.Fatal("vizinha cancelada pela visível foi marcada como falha; quer não-falha (AC12.2)")
	}
}

// TestVizinhaNaoCancelaVisivel: a visível 1 está no motor e segura até o teste soltar. Uma vizinha
// entra na fila enquanto isso. Ao soltar, a visível tem de terminar com contexto vivo e sem falha:
// vizinha nunca cancela visível (AC12.2).
func TestVizinhaNaoCancelaVisivel(t *testing.T) {
	solta := make(chan struct{})
	r, m, _ := novoLento(t, 5, map[int]chan struct{}{1: solta})

	r.Imagem(1, 1.0)
	esperaEntrada(t, m, 1)

	r.PreparaVizinha(5, 1.0)
	// WHY sem sleep aqui: a vizinha só entraria no motor depois da visível, então não há o que
	// esperar para provar que ela não cancelou nada. A prova é o ctx da visível no fim.
	close(solta)
	esperaImagem(t, r, 1)

	if m.foiCancelada(1) {
		t.Fatal("visível 1 foi cancelada por vizinha; quer ctx vivo (AC12.2)")
	}
	if r.Falhou(1, 1.0) {
		t.Fatal("visível 1 marcada como falha; vizinha não pode afetar a visível")
	}
}

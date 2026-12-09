package render

import (
	"context"
	"fmt"
	"image"
	"sync"
	"testing"
	"time"

	"openlitepdf/internal/engine"
	"openlitepdf/internal/engine/fake"
	"openlitepdf/internal/pagecache"
)

// motorEventos registra, em ordem, quando cada render entra no motor e quando a vizinha é cancelada.
// A primeira chamada de cada página é tratada como vizinha (espera o cancelamento); a segunda, como
// visível (segura até o teste soltar, sem olhar o ctx). WHY registrar a ordem: o teste prova a
// sequência pelos eventos, não por tempo.
type motorEventos struct {
	*fake.Fake
	mu       sync.Mutex
	eventos  []string
	chamadas map[int]int
	entrou   chan struct{} // buffer grande: o motor nunca bloqueia no aviso
	solta    chan struct{} // o teste fecha para liberar a visível
}

func (m *motorEventos) RenderPage(ctx context.Context, pagina int, opt engine.RenderOptions) (*image.RGBA, error) {
	m.mu.Lock()
	m.chamadas[pagina]++
	k := m.chamadas[pagina]
	m.eventos = append(m.eventos, fmt.Sprintf("ini:%d:%d", pagina, k))
	m.mu.Unlock()
	m.entrou <- struct{}{}
	if k == 1 {
		<-ctx.Done()
		m.mu.Lock()
		m.eventos = append(m.eventos, fmt.Sprintf("cancel:%d", pagina))
		m.mu.Unlock()
		return nil, ctx.Err()
	}
	// WHY sem ctx aqui: a visível não pode ser cancelada por nada; o teste decide quando ela sai.
	<-m.solta
	return m.Fake.RenderPage(ctx, pagina, opt)
}

func (m *motorEventos) listaEventos() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.eventos...)
}

func esperaSinal(t *testing.T, ch chan struct{}, msg string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal(msg)
	}
}

// TestVisivelSubstituiVizinhaSemSegundoRender: vizinha da página 3 está no motor. Imagem(3) visível
// a substitui: a vizinha termina cancelada antes de a visível começar, e um novo Imagem(3) enquanto
// a visível roda não pode enfileirar um segundo render. WHY a checagem da fila: a visível já saiu da
// fila, então fila e vizinhas vazias provam que nada foi enfileirado. Um apagamento indevido do emVoo
// pela vizinha cancelada faria o segundo Imagem enfileirar, e isso reprova.
func TestVisivelSubstituiVizinhaSemSegundoRender(t *testing.T) {
	m := &motorEventos{Fake: novoFake(5), chamadas: map[int]int{}, entrou: make(chan struct{}, 8), solta: make(chan struct{})}
	fim := make(chan struct{}, 8)
	r := Novo(pagecache.New[*image.RGBA](pagecache.DefaultBudget), func() {
		select {
		case fim <- struct{}{}:
		default:
		}
	})
	defer r.Fecha()
	// WHY soltar no defer: se o teste falhar com a visível presa, o Fecha (registrado antes, roda depois)
	// esperaria o laço para sempre. Este defer roda antes do Fecha e libera a visível.
	var soltou sync.Once
	soltar := func() { soltou.Do(func() { close(m.solta) }) }
	defer soltar()
	if err := r.Abre(func() (engine.Engine, error) { return m, m.Open(context.Background(), nil) }); err != nil {
		t.Fatalf("definir motor: %v", err)
	}
	chave := Chave{Page: 3, ScaleMilli: 1000}

	r.PreparaVizinha(3, 1.0)
	esperaSinal(t, m.entrou, "vizinha 3 não chegou ao motor")

	r.Imagem(3, 1.0) // substitui a vizinha em voo
	// fim chega quando a vizinha termina (roda avisa), antes de a visível começar.
	esperaSinal(t, fim, "vizinha cancelada não terminou")
	esperaSinal(t, m.entrou, "visível 3 não chegou ao motor")

	// Visível em voo: não pode haver nada na fila nem segundo render de 3.
	if _, ok := r.Imagem(3, 1.0); ok {
		t.Fatal("página 3 veio do cache antes de renderizar")
	}
	r.mu.Lock()
	filaVisiveis, filaVizinhas := len(r.fila), len(r.vizinhas)
	atual := r.emVoo[chave]
	r.mu.Unlock()
	if filaVisiveis != 0 || filaVizinhas != 0 {
		t.Fatalf("Imagem(3) enfileirou segundo render com a visível em voo: fila=%d vizinhas=%d", filaVisiveis, filaVizinhas)
	}
	if atual == nil || atual.vizinha {
		t.Fatal("emVoo da página 3 deveria ser a visível em voo")
	}

	soltar()
	esperaSinal(t, fim, "visível 3 não terminou")

	want := []string{"ini:3:1", "cancel:3", "ini:3:2"}
	got := m.listaEventos()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("ordem de eventos %v; quer %v (vizinha cancelada antes da visível)", got, want)
	}
	if r.Falhou(3, 1.0) {
		t.Fatal("página 3 marcada como falha; a vizinha cancelada não é falha (AC12.2)")
	}
}

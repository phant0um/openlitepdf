package render

import (
	"image"
	"testing"
	"time"

	"openlitepdf/internal/pagecache"
)

// TestAbreDescartaVizinhasDoDocumentoAnterior prova que uma vizinha pedida para o documento antigo
// nunca roda no motor novo. Sem isto, a página 2 do documento anterior seria rasterizada do novo
// e gravada no cache como se fosse dele (ver o comentário de descarta).
//
// Montagem: a visível 1 do documento antigo fica presa numa trava, então a vizinha 2 entra na fila
// de vizinhas sem rodar. O Abre do documento novo entra na fila de visíveis; quando a trava solta,
// o laço roda o Abre antes de qualquer vizinha.
func TestAbreDescartaVizinhasDoDocumentoAnterior(t *testing.T) {
	cache := pagecache.New[*image.RGBA](pagecache.DefaultBudget)
	r := Novo(cache, func() {})
	defer r.Fecha()

	antigo := &motorRegistra{Fake: novoFake(3), trava: make(chan struct{})}
	if err := r.Abre(abreCom(antigo)); err != nil {
		t.Fatalf("abrir antigo: %v", err)
	}
	r.Imagem(1, 1.0)
	esperaRegistro(t, antigo, 1)

	r.PreparaVizinha(2, 1.0)
	r.mu.Lock()
	naFila := len(r.vizinhas)
	r.mu.Unlock()
	if naFila != 1 {
		t.Fatalf("setup: vizinha deveria estar na fila (len=%d)", naFila)
	}

	novo := &motorRegistra{Fake: novoFake(3)}
	feito := make(chan error, 1)
	go func() { feito <- r.Abre(abreCom(novo)) }()
	esperaFilaVisivel(t, r, 1)
	close(antigo.trava)
	if err := <-feito; err != nil {
		t.Fatalf("abrir novo: %v", err)
	}
	esperaOcioso(t, r)

	if novo.temRender(2) {
		t.Error("a vizinha do documento anterior rodou no motor novo")
	}
	if antigo.temRender(2) {
		t.Error("a vizinha rodou no documento antigo depois da troca")
	}
}

// esperaRegistro espera a página chegar ao motor registrado, com prazo. Isto garante que a visível
// já está em render antes de a vizinha ser pedida.
func esperaRegistro(t *testing.T, m *motorRegistra, pagina int) {
	t.Helper()
	prazo := time.Now().Add(5 * time.Second)
	for time.Now().Before(prazo) {
		if m.temRender(pagina) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("página %d nunca chegou ao motor", pagina)
}

// esperaFilaVisivel espera o Abre entrar na fila de visíveis. WHY ler a fila e não dormir: o
// teste precisa que o Abre esteja na fila antes de soltar a trava, senão o laço o roda depois da
// vizinha e a prova não exercita o descarte.
func esperaFilaVisivel(t *testing.T, r *Renderer, n int) {
	t.Helper()
	prazo := time.Now().Add(5 * time.Second)
	for time.Now().Before(prazo) {
		r.mu.Lock()
		tam := len(r.fila)
		r.mu.Unlock()
		if tam >= n {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("a fila de visíveis não chegou a %d", n)
}

package render

import (
	"context"
	"image"
	"sync"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/engine/fake"
	"openlitepdf/internal/pagecache"
)

// motorEsconde guarda a lista Esconder de cada render, para o teste ver o que o motor recebeu.
type motorEsconde struct {
	*fake.Fake
	mu     sync.Mutex
	vistas [][]domain.KeyFields
}

func (m *motorEsconde) RenderPage(ctx context.Context, pagina int, opt engine.RenderOptions) (*image.RGBA, error) {
	m.mu.Lock()
	m.vistas = append(m.vistas, opt.Esconder)
	m.mu.Unlock()
	return m.Fake.RenderPage(ctx, pagina, opt)
}

func (m *motorEsconde) ultima() []domain.KeyFields {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.vistas[len(m.vistas)-1]
}

func (m *motorEsconde) total() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.vistas)
}

// AC19.3: mudar a lista de exclusões pendentes refaz o render com a lista nova. Sem limpar o cache,
// a imagem velha (com a marca pintada) continuaria na tela até o save.
func TestEscondeRefazRenderComListaNova(t *testing.T) {
	m := &motorEsconde{Fake: novoFake(1)}
	r := Novo(pagecache.New[*image.RGBA](1<<30), func() {})
	t.Cleanup(r.Fecha)
	if err := r.Abre(func() (engine.Engine, error) { return m, m.Open(context.Background(), nil) }); err != nil {
		t.Fatal(err)
	}
	esperaTudo(t, r, 1, 1)
	if len(m.ultima()) != 0 {
		t.Fatalf("render inicial recebeu %d chaves para esconder; quer 0", len(m.ultima()))
	}

	chave := domain.KeyFields{Page: 1, Subtype: "Highlight", Coords: []float64{1, 2, 3, 2, 1, 1, 3, 1}}
	r.Esconde([]domain.KeyFields{chave})
	if _, ok := r.Imagem(1, 1); ok {
		t.Fatal("imagem antiga continuou no cache depois de a lista de exclusões mudar")
	}
	esperaTudo(t, r, 1, 1)
	if got := m.ultima(); len(got) != 1 || !domain.SameFields(got[0], chave) {
		t.Fatalf("render novo recebeu %v; quer a chave escondida", got)
	}

	// A mesma lista de novo (a janela chama a cada quadro) não pode refazer o render.
	antes := m.total()
	r.Esconde([]domain.KeyFields{chave})
	esperaTudo(t, r, 1, 1)
	if m.total() != antes {
		t.Errorf("Esconde com a mesma lista refez o render (%d -> %d chamadas)", antes, m.total())
	}
}

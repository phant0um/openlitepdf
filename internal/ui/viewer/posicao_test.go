package viewer

import (
	"math"
	"testing"

	"openlitepdf/internal/domain"
)

// Os testes de posição usam três páginas carta (792 pt). O teto de rolagem depende da altura da
// viewport, por isso a viewport é fixa em 200 dp: assim cada teste pode dizer onde a rolagem cai.
func modeloDeTresPaginas(t *testing.T) *Modelo {
	t.Helper()
	m := Novo(docuPaginas(3))
	m.DefineViewport(200)
	return m
}

// TestPosicaoRoundTrip prova o que o AC9.7(a) pede do núcleo: ler a posição do modelo e aplicá-la
// num modelo novo devolve a mesma Página, rolagem e zoom. WHY num modelo novo: o teste não pode
// passar porque o modelo original já estava onde a posição pede.
func TestPosicaoRoundTrip(t *testing.T) {
	orig := modeloDeTresPaginas(t)
	orig.DefineZoom(1.5)
	orig.Rola(orig.Topo(2) + 37) // 37 dp dentro da página 2, já no zoom 1.5
	want := orig.Posicao()

	novo := modeloDeTresPaginas(t)
	novo.AplicaPosicao(want)
	got := novo.Posicao()

	if got.Page != want.Page {
		t.Fatalf("página: got %d, quer %d", got.Page, want.Page)
	}
	if !aprox(got.ScrollY, want.ScrollY) {
		t.Fatalf("rolagem: got %v, quer %v", got.ScrollY, want.ScrollY)
	}
	if !aprox(got.Zoom, want.Zoom) {
		t.Fatalf("zoom: got %v, quer %v", got.Zoom, want.Zoom)
	}
}

// TestPosicaoEmPontosNaoDepende do zoom: ScrollY é em pt do PDF, então a mesma posição lida com
// outro zoom aponta para o mesmo ponto do documento. WHY: se ScrollY fosse em dp, Cmd+= mudaria
// onde a leitura parece estar; com pt o ponto do documento é o mesmo.
func TestPosicaoEmPontosNaoDepende(t *testing.T) {
	m := modeloDeTresPaginas(t)
	m.AplicaPosicao(domain.Position{Page: 2, ScrollY: 30, Zoom: 2})
	if got := m.Posicao().ScrollY; !aprox(got, 30) {
		t.Fatalf("ScrollY no zoom 2: got %v, quer 30 pt", got)
	}
	// Mesma posição em outro zoom: a página 2 continua no mesmo ponto do documento, 30 pt abaixo do topo.
	m.AplicaPosicao(domain.Position{Page: 2, ScrollY: 30, Zoom: 0.5})
	if got := m.Posicao().ScrollY; !aprox(got, 30) {
		t.Fatalf("ScrollY no zoom 0.5: got %v, quer 30 pt (mesmo ponto do documento)", got)
	}
}

// TestAplicaPosicaoPaginaForaDoIntervalo prova que página guardada além do fim (arquivo trocado
// por fora, por exemplo) cai na última página, e não quebra o Modelo nem rola para o nada.
func TestAplicaPosicaoPaginaForaDoIntervalo(t *testing.T) {
	m := modeloDeTresPaginas(t)
	m.AplicaPosicao(domain.Position{Page: 99, ScrollY: 0, Zoom: 1})
	if got := m.Posicao().Page; got != 3 {
		t.Fatalf("página 99 num doc de 3: got %d, quer 3", got)
	}
}

// TestAplicaPosicaoRolagemAlemDoFimEhLimitada prova que a rolagem guardada respeita o fim do
// documento, mesmo quando a Posição vem de um zoom diferente.
func TestAplicaPosicaoRolagemAlemDoFimEhLimitada(t *testing.T) {
	m := modeloDeTresPaginas(t)
	m.AplicaPosicao(domain.Position{Page: 3, ScrollY: 100000, Zoom: 1})
	if m.Rolagem() > m.documento-m.viewport+1e-9 {
		t.Fatalf("rolagem %v passou do fim do documento %v", m.Rolagem(), m.documento-m.viewport)
	}
}

// TestLimitesDeZoomDoDominioSaoOsDaTela trava a divergência que existia: o domínio aceitava zoom
// de 0.1 a 8, mas a tela só ia de 0.25 a 4. Uma posição guardada com 0.1 voltava como 0.25 e a
// volta da pilha não restaurava o que foi salvo. Com os limites iguais, o round trip nas bordas
// do domínio é exato.
func TestLimitesDeZoomDoDominioSaoOsDaTela(t *testing.T) {
	// Fixa o valor decidido (25% a 400%), e não só a igualdade com o domínio: as duas constantes
	// compartilham a fonte, então comparar uma com a outra nunca reprovaria uma troca do número.
	if MinZoom != 0.25 || MaxZoom != 4.0 {
		t.Fatalf("zoom da tela [%v, %v]; a decisão é [0.25, 4.0]", MinZoom, MaxZoom)
	}
	for _, z := range []float64{domain.MinZoom, domain.MaxZoom} {
		m := modeloDeTresPaginas(t)
		m.AplicaPosicao(domain.Position{Page: 1, ScrollY: 0, Zoom: z})
		if got := m.Posicao().Zoom; !aprox(got, z) {
			t.Fatalf("zoom de borda %v voltou como %v", z, got)
		}
	}
}

// TestPosicaoLidaDoSemDocumento: sem páginas a leitura devolve posição inválida, para que a pilha
// nunca empilhe lixo vindo de uma janela sem documento.
func TestPosicaoLidaDoSemDocumento(t *testing.T) {
	var m Modelo
	if m.Posicao().Valid() {
		t.Fatal("modelo vazio devolveu posição válida")
	}
}

func aprox(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

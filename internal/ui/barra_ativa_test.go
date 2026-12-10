package ui

import (
	"image/color"
	"math"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/ui/edicao"
)

// TestBotaoAtivoSoNaFerramentaEmUso prova a regra do destaque: só o botão da ferramenta em uso fica
// ativo, e ação que não escolhe ferramenta nunca fica. Negativo plantado: trocar a comparação por
// "ok" deixa Sublinhar ativo com Destacar em uso, e o teste reprova.
func TestBotaoAtivoSoNaFerramentaEmUso(t *testing.T) {
	casos := []struct {
		a    domain.Action
		f    edicao.Ferramenta
		quer bool
	}{
		{domain.ActHighlight, edicao.FerramentaHighlight, true},
		{domain.ActUnderline, edicao.FerramentaHighlight, false},
		{domain.ActUnderline, edicao.FerramentaUnderline, true},
		{domain.ActNote, edicao.FerramentaNota, true},
		{domain.ActCancelSelection, edicao.FerramentaSelecao, true},
		{domain.ActCancelSelection, edicao.FerramentaNota, false},
		// WHY zoom: ação fora da tabela de ferramentas nunca acende, qualquer que seja a ferramenta.
		{domain.ActZoomIn, edicao.FerramentaHighlight, false},
		// WHY zero: sem documento não há ferramenta, e nenhum botão pode parecer escolhido.
		{domain.ActCancelSelection, 0, false},
	}
	for _, c := range casos {
		if got := botaoAtivo(c.a, c.f); got != c.quer {
			t.Errorf("botaoAtivo(%v, %v) = %v, quer %v", c.a, c.f, got, c.quer)
		}
	}
}

// TestFerramentaAtivaSegueEdicao prova que o retrato atômico da barra acompanha a troca de
// ferramenta pelo caminho real (aplicaEdicao seguido de sincronizaEditadoLocked, como aplicaAcao).
// Negativo plantado: tirar o Store de e.ferramenta em sincronizaAcoesLocked deixa o retrato em zero.
func TestFerramentaAtivaSegueEdicao(t *testing.T) {
	media := domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}
	e := &estado{anota: &anotacao{ed: edicao.NovoEditor(), infos: []engine.PageInfo{{MediaBox: media}}}}
	e.sincronizaAcoesLocked()
	if f := e.estadoAcoesAtomico().ferramenta; f != edicao.FerramentaSelecao {
		t.Fatalf("ferramenta inicial = %v, quer Seleção", f)
	}
	for _, passo := range []struct {
		a    domain.Action
		quer edicao.Ferramenta
	}{
		{domain.ActHighlight, edicao.FerramentaHighlight},
		{domain.ActUnderline, edicao.FerramentaUnderline},
		{domain.ActNote, edicao.FerramentaNota},
		{domain.ActCancelSelection, edicao.FerramentaSelecao},
	} {
		if !e.anota.aplicaEdicao(passo.a) {
			t.Fatalf("aplicaEdicao(%v) recusou", passo.a)
		}
		e.sincronizaEditadoLocked()
		if f := e.estadoAcoesAtomico().ferramenta; f != passo.quer {
			t.Fatalf("depois de %v, ferramenta = %v, quer %v", passo.a, f, passo.quer)
		}
	}
	// Sem documento o retrato volta a zero: nenhum botão destacado.
	e.anota = nil
	e.sincronizaAcoesLocked()
	if f := e.estadoAcoesAtomico().ferramenta; f != 0 {
		t.Fatalf("sem documento, ferramenta = %v, quer 0", f)
	}
}

// TestCorFundoBotaoAtivoDifere prova que o botão ativo tem fundo diferente do inativo. Negativo
// plantado: devolver o cinza também no ramo ativo reprova.
func TestCorFundoBotaoAtivoDifere(t *testing.T) {
	bg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	fg := color.NRGBA{A: 255}
	destaque := color.NRGBA{R: 0x3f, G: 0x51, B: 0xb5, A: 255}
	if corFundoBotao(bg, fg, destaque, true) == corFundoBotao(bg, fg, destaque, false) {
		t.Fatal("fundo do botão ativo igual ao do inativo: o destaque não aparece")
	}
}

// TestPincaMultiplicaZoom prova que cada passo da pinça multiplica o zoom por (1 + variação) e que
// valores inválidos do sistema são ignorados. Negativo plantado: somar a variação em vez de
// multiplicar dá zoom 1.1 a partir de 2.0 e reprova.
func TestPincaMultiplicaZoom(t *testing.T) {
	e := estadoComDocumento(t)
	e.modelo.DefineZoom(2.0)
	if !e.aplicaPincaLocked(0.1) {
		t.Fatal("pinça válida recusada")
	}
	if z := e.modelo.Zoom(); math.Abs(z-2.2) > 1e-9 {
		t.Fatalf("zoom = %v depois de pinça 0.1 a partir de 2.0, quer 2.2", z)
	}
	if !e.aplicaPincaLocked(-0.5) {
		t.Fatal("pinça de afastar recusada")
	}
	if z := e.modelo.Zoom(); math.Abs(z-1.1) > 1e-9 {
		t.Fatalf("zoom = %v depois de pinça -0.5, quer 1.1", z)
	}
	// WHY cada inválido: -1 zeraria o zoom, -2 trocaria o sinal, NaN e infinito estragariam a conta.
	for _, v := range []float64{0, -1, -2, math.NaN(), math.Inf(1)} {
		if e.aplicaPincaLocked(v) {
			t.Errorf("variação %v aceita, quer recusa", v)
		}
	}
	if z := e.modelo.Zoom(); math.Abs(z-1.1) > 1e-9 {
		t.Fatalf("zoom mudou com variação inválida: %v", z)
	}
	// Sem documento não há zoom para mudar.
	if (&estado{}).aplicaPincaLocked(0.1) {
		t.Fatal("pinça sem documento aceita")
	}
}

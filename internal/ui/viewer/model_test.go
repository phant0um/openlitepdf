package viewer

import (
	"math"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// carta é uma página 612x792 pt, o tamanho de referência do spike.
func carta() engine.PageInfo {
	return engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}}
}

// docuPaginas monta n páginas iguais em carta, sem rotação.
func docuPaginas(n int) []engine.PageInfo {
	out := make([]engine.PageInfo, n)
	for i := range out {
		out[i] = carta()
	}
	return out
}

func TestZoomRespeitaLimites(t *testing.T) {
	m := Novo(docuPaginas(3))
	m.DefineViewport(600)
	for i := 0; i < 60; i++ {
		m.ZoomMais()
	}
	if got := m.Zoom(); got != MaxZoom {
		t.Fatalf("zoom acima do teto: %v, esperado %v", got, MaxZoom)
	}
	for i := 0; i < 60; i++ {
		m.ZoomMenos()
	}
	if got := m.Zoom(); got != MinZoom {
		t.Fatalf("zoom abaixo do piso: %v, esperado %v", got, MinZoom)
	}
}

func TestZoomNaNCaiNoMinimo(t *testing.T) {
	if got := clampZoom(math.NaN()); got != MinZoom {
		t.Fatalf("NaN virou %v, esperado o piso %v", got, MinZoom)
	}
}

func TestZoomRealVoltaParaUm(t *testing.T) {
	m := Novo(docuPaginas(2))
	m.ZoomMais()
	m.ZoomMais()
	m.ZoomReal()
	if got := m.Zoom(); got != 1.0 {
		t.Fatalf("zoom real = %v, esperado 1", got)
	}
}

// TestAcoesDoKeymap liga as teclas do keymap do domínio às ações da tela. A tabela segue o
// AC8.2: Cmd+= e Cmd+-, mais o alias Cmd+Shift+= que o teclado US produz no lugar de Cmd++.
func TestAcoesDoKeymap(t *testing.T) {
	km, err := domain.NewKeymap(domain.DefaultKeymap())
	if err != nil {
		t.Fatalf("keymap padrão inválido: %v", err)
	}
	casos := []struct {
		nome  string
		tecla domain.Key
		want  domain.Action
	}{
		{"zoom mais", domain.Key{Mods: domain.ModCmd, Name: "="}, domain.ActZoomIn},
		{"zoom mais pelo alias", domain.Key{Mods: domain.ModCmd | domain.ModShift, Name: "="}, domain.ActZoomIn},
		{"zoom menos", domain.Key{Mods: domain.ModCmd, Name: "-"}, domain.ActZoomOut},
		{"zoom real", domain.Key{Mods: domain.ModCmd, Name: "0"}, domain.ActZoomActual},
		{"página seguinte", domain.Key{Name: "Right"}, domain.ActNextPage},
		{"página anterior", domain.Key{Name: "Left"}, domain.ActPrevPage},
		{"início", domain.Key{Name: "Home"}, domain.ActHome},
		{"fim", domain.Key{Name: "End"}, domain.ActEnd},
		{"rolar acima", domain.Key{Name: "Up"}, domain.ActScrollUp},
		{"rolar abaixo", domain.Key{Name: "Down"}, domain.ActScrollDown},
	}
	for _, c := range casos {
		got, ok := km.Resolve(c.tecla, domain.FocusDocument)
		if !ok || got != c.want {
			t.Errorf("%s: Resolve = (%v, %v), esperado %v", c.nome, got, ok, c.want)
		}
	}
}

// TestAplicaCobreAsAcoesDaTela garante que toda ação de navegação do keymap é tratada pela
// tela, e que ação de outra área (salvar) volta false para a janela decidir.
func TestAplicaCobreAsAcoesDaTela(t *testing.T) {
	m := Novo(docuPaginas(5))
	m.DefineViewport(400)
	for _, a := range []domain.Action{
		domain.ActZoomIn, domain.ActZoomOut, domain.ActZoomActual,
		domain.ActNextPage, domain.ActPrevPage, domain.ActHome, domain.ActEnd,
		domain.ActScrollUp, domain.ActScrollDown,
	} {
		if !m.Aplica(a) {
			t.Errorf("Aplica recusou a ação %v, que é da tela", a)
		}
	}
	if m.Aplica(domain.ActSave) {
		t.Errorf("Aplica aceitou ActSave, que não é da tela")
	}
}

func TestVisiveisParaDadaRolagem(t *testing.T) {
	// Páginas de 792 dp com espaço de 16 dp: a página 2 começa em 808.
	m := Novo(docuPaginas(10))
	m.DefineViewport(900)
	if got := m.Visiveis(); !igual(got, []int{1, 2}) {
		t.Fatalf("no topo, visíveis = %v, esperado [1 2]", got)
	}
	m.Rola(800) // topo da tela em 800: a página 1 ainda cruza (termina em 792? não: 792 < 800)
	if got := m.Visiveis(); !igual(got, []int{2, 3}) {
		t.Fatalf("rolagem 800, visíveis = %v, esperado [2 3]", got)
	}
}

func TestVisiveisSemDocumento(t *testing.T) {
	m := Novo(nil)
	m.DefineViewport(500)
	if got := m.Visiveis(); got != nil {
		t.Fatalf("sem documento, visíveis = %v, esperado nil", got)
	}
}

func TestRotacaoTrocaLarguraEAltura(t *testing.T) {
	pi := engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}, Rotation: 90}
	m := Novo([]engine.PageInfo{pi})
	if m.Largura(1) != 792 || m.Altura(1) != 612 {
		t.Fatalf("rotação 90: %vx%v, esperado 792x612", m.Largura(1), m.Altura(1))
	}
}

func TestRolagemNaoPassaDoFim(t *testing.T) {
	m := Novo(docuPaginas(3))
	m.DefineViewport(500)
	m.Fim()
	fim := m.Rolagem()
	m.Rola(100000)
	if m.Rolagem() != fim {
		t.Fatalf("rolagem passou do fim: %v, esperado %v", m.Rolagem(), fim)
	}
	m.Rola(-100000)
	if m.Rolagem() != 0 {
		t.Fatalf("rolagem abaixo do topo: %v", m.Rolagem())
	}
}

func TestDocumentoMenorQueTelaNaoRola(t *testing.T) {
	m := Novo(docuPaginas(1))
	m.DefineViewport(5000)
	m.Rola(300)
	if m.Rolagem() != 0 {
		t.Fatalf("documento menor que a tela rolou %v", m.Rolagem())
	}
}

func TestIndicadorNMaisTotal(t *testing.T) {
	m := Novo(docuPaginas(300))
	m.DefineViewport(700)
	if got := m.Indicador(); got != "1 / 300" {
		t.Fatalf("indicador inicial = %q, esperado \"1 / 300\"", got)
	}
	m.PaginaSeguinte()
	if got := m.Indicador(); got != "2 / 300" {
		t.Fatalf("após página seguinte = %q, esperado \"2 / 300\"", got)
	}
	m.Fim()
	if got := m.Indicador(); got != "300 / 300" {
		t.Fatalf("no fim = %q, esperado \"300 / 300\"", got)
	}
}

func TestIndicadorVazioSemDocumento(t *testing.T) {
	if got := Novo(nil).Indicador(); got != "" {
		t.Fatalf("indicador sem documento = %q, esperado vazio", got)
	}
}

func TestPaginaSeguinteNaUltimaNaoFazNada(t *testing.T) {
	m := Novo(docuPaginas(2))
	m.DefineViewport(400)
	m.PaginaSeguinte()
	antes := m.Rolagem()
	m.PaginaSeguinte()
	if m.Rolagem() != antes {
		t.Fatalf("página seguinte na última mexeu na rolagem")
	}
}

func TestEscalaRenderRespeitaTetoDePixels(t *testing.T) {
	// Pôster de 14400 pt: no zoom máximo e com 2 pixels por dp a área estouraria 64 MP.
	grande := engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 14400, Y1: 14400}}
	m := Novo([]engine.PageInfo{grande})
	m.DefineZoom(MaxZoom)
	s := m.EscalaRender(1, 2)
	w, h := 14400*s, 14400*s
	if w*h > float64(domain.MaxRenderPixels)*1.000001 {
		t.Fatalf("escala %v deixa %v pixels, acima do teto %d", s, w*h, domain.MaxRenderPixels)
	}
}

func igual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/ui/busca"
)

// TestColunaBuscaLargura cobre AC21.5 pela função que o layout usa: escondido, o painel de busca mede
// zero e a Página fica com a largura; visível, mede a largura fixa dos painéis. Negativo plantado:
// devolver Dimensions vazio também com o painel visível reprova o segundo caso.
func TestColunaBuscaLargura(t *testing.T) {
	e := &estado{th: material.NewTheme()}
	e.campoBusca.SingleLine = true
	var r input.Router
	gtx := layout.Context{Ops: new(op.Ops), Source: r.Source(), Constraints: layout.Constraints{Max: image.Pt(1000, 600)}}
	if d := e.colunaBusca(gtx, false, r.Source()); d.Size.X != 0 {
		t.Fatalf("painel de busca escondido mede %d px; quer 0", d.Size.X)
	}
	gtx = layout.Context{Ops: new(op.Ops), Source: r.Source(), Constraints: layout.Constraints{Max: image.Pt(1000, 600)}}
	want := gtx.Dp(unit.Dp(painelLarguraDp))
	if d := e.colunaBusca(gtx, true, r.Source()); d.Size.X != want {
		t.Fatalf("painel de busca visível mede %d px; quer %d", d.Size.X, want)
	}
}

// TestEntradasDaListaOrdem prova a ordem de desenho: cabeçalho da Página, linhas dela, e o aviso do
// teto no fim (AC22.1, AC22.5). Negativo plantado: esquecer o cabeçalho reprova a primeira entrada.
func TestEntradasDaListaOrdem(t *testing.T) {
	l := busca.Lista{
		Grupos: []busca.Grupo{
			{Pagina: 2, Total: 2, Linhas: []busca.Linha{{Indice: 0}, {Indice: 1, Atual: true}}},
			{Pagina: 5, Total: 1, Linhas: []busca.Linha{{Indice: 2}}},
		},
		Fora: 7,
	}
	ents := entradasDaLista(l)
	tipos := []tipoEntrada{entradaCabecalho, entradaLinha, entradaLinha, entradaCabecalho, entradaLinha, entradaFora}
	if len(ents) != len(tipos) {
		t.Fatalf("%d entradas, quer %d", len(ents), len(tipos))
	}
	for k, tp := range tipos {
		if ents[k].tipo != tp {
			t.Fatalf("entrada %d tipo %d, quer %d", k, ents[k].tipo, tp)
		}
	}
	if ents[0].pagina != 2 || ents[0].total != 2 || ents[3].pagina != 5 || ents[5].fora != 7 {
		t.Fatalf("entradas = %+v", ents)
	}
	if k := posicaoDaAtual(ents); k != 2 {
		t.Fatalf("posicaoDaAtual = %d, quer 2", k)
	}
	if k := posicaoDaAtual(entradasDaLista(busca.Lista{})); k != -1 {
		t.Fatalf("posicaoDaAtual sem lista = %d, quer -1", k)
	}
}

// TestPrecisaRolar: a lista só rola quando a atual está fora da parte visível (AC22.4). Negativo
// plantado: rolar sempre reprova o caso "dentro".
func TestPrecisaRolar(t *testing.T) {
	casos := []struct {
		nome               string
		k, primeira, visiv int
		quer               bool
	}{
		{"dentro", 5, 3, 10, false},
		{"primeira visível", 3, 3, 10, false},
		{"acima", 2, 3, 10, true},
		{"abaixo", 13, 3, 10, true},
		{"sem atual", -1, 3, 10, false},
	}
	for _, c := range casos {
		if got := precisaRolar(c.k, c.primeira, c.visiv); got != c.quer {
			t.Errorf("%s: precisaRolar(%d, %d, %d) = %v, quer %v", c.nome, c.k, c.primeira, c.visiv, got, c.quer)
		}
	}
}

// TestEncurtaAntes: o Antes longo mostra só o fim, com reticências, contando runas (AC22.2).
// Negativo plantado: cortar por bytes parte o "ç" e reprova o terceiro caso.
func TestEncurtaAntes(t *testing.T) {
	casos := []struct {
		s    string
		n    int
		quer string
	}{
		{"curto ", 16, "curto "},
		{"um texto bem comprido antes ", 6, "…antes "},
		{"ação ção", 3, "…ção"},
	}
	for _, c := range casos {
		if got := encurtaAntes(c.s, c.n); got != c.quer {
			t.Errorf("encurtaAntes(%q, %d) = %q, quer %q", c.s, c.n, got, c.quer)
		}
	}
}

// TestMarcasSoComRealce prova que a Página só pinta as ocorrências com o realce aceso: depois de Esc no
// campo a lista fica e a Página volta limpa (AC21.2). Negativo plantado: copiar as ocorrências sem
// olhar o realce reprova o primeiro bloco.
func TestMarcasSoComRealce(t *testing.T) {
	e := &estado{}
	e.busca.Define("t", []busca.Ocorrencia{{Pagina: 1}, {Pagina: 2}})
	if m := e.marcasLocked(); len(m.ocorrencias) != 0 {
		t.Fatalf("realce apagado pinta %d ocorrências; quer 0", len(m.ocorrencias))
	}
	e.buscaRealce = true
	if m := e.marcasLocked(); len(m.ocorrencias) != 2 || m.atual != 0 {
		t.Fatalf("realce aceso: %d ocorrências, atual %d; quer 2 e 0", len(m.ocorrencias), m.atual)
	}
}

// TestFocoComPainelDeBusca prova a regra de foco com o painel aberto, pelo roteador real do Gio:
// Cmd+F põe o foco no campo, o campo focado fica com ele nos quadros seguintes, e sem painel a
// janela recupera o foco (AC21.1). Negativo plantado: tirar o caso "campo já focado" de
// aplicaFocoJanela devolve o foco à janela no segundo quadro e reprova.
func TestFocoComPainelDeBusca(t *testing.T) {
	e := &estado{th: material.NewTheme()}
	e.campoBusca.SingleLine = true
	var r input.Router
	// quadro repete a ordem do layout: tag da janela, foco, filtro da janela e o campo desenhado.
	quadro := func(painel, pede bool) {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Source: r.Source(), Constraints: layout.Exact(image.Pt(280, 40))}
		event.Op(&ops, &e.raiz)
		e.aplicaFocoJanela(gtx.Source, painel, pede)
		// WHY o filtro da janela: sem ele o Gio tira o foco da raiz a cada quadro (teclado_foco_test.go).
		for {
			if _, ok := gtx.Event(key.FocusFilter{Target: &e.raiz}); !ok {
				break
			}
		}
		if painel {
			material.Editor(e.th, &e.campoBusca, "").Layout(gtx)
		}
		r.Frame(&ops)
	}
	quadro(true, true)
	if !r.Source().Focused(&e.campoBusca) {
		t.Fatal("Cmd+F com o painel: o campo não recebeu o foco")
	}
	quadro(true, false)
	quadro(true, false)
	if !r.Source().Focused(&e.campoBusca) {
		t.Fatal("o campo perdeu o foco no quadro seguinte, sem ninguém pedir")
	}
	quadro(false, false)
	if r.Source().Focused(&e.campoBusca) || !r.Source().Focused(&e.raiz) {
		t.Fatal("painel fechado: o foco não voltou à janela")
	}
}

// TestCmdFFecha cobre a regra do Cmd+F com o painel (AC21.1): só fecha com o painel aberto e o campo
// focado. Negativo plantado: fechar sempre que o painel está aberto reprova o caso do foco na Página.
func TestCmdFFecha(t *testing.T) {
	casos := []struct{ aberto, focado, quer bool }{
		{false, false, false},
		{true, false, false},
		{true, true, true},
	}
	for _, c := range casos {
		if got := cmdFFecha(c.aberto, c.focado); got != c.quer {
			t.Errorf("cmdFFecha(%v, %v) = %v, quer %v", c.aberto, c.focado, got, c.quer)
		}
	}
}

// TestPonteiroDescontaPainelBusca reproduz o marca-texto deslocado: com o painel de busca aberto, a
// Página começa à direita dele, então o clique precisa perder a largura do painel. Negativo plantado:
// pontoNaArea sem o desconto devolve x = 400 e reprova.
func TestPonteiroDescontaPainelBusca(t *testing.T) {
	gtx := layout.Context{Constraints: layout.Constraints{Max: image.Pt(1000, 600)}}
	esq := float32(larguraColunaBusca(gtx, true))
	if esq != float32(gtx.Dp(unit.Dp(painelLarguraDp))) {
		t.Fatalf("largura do painel visível = %v", esq)
	}
	if got := pontoNaArea(f32.Pt(400+esq, 90), 40, esq); got != f32.Pt(400, 50) {
		t.Fatalf("pontoNaArea com painel = %v; quer (400, 50)", got)
	}
	if larguraColunaBusca(gtx, false) != 0 {
		t.Fatal("painel escondido ocupa largura")
	}
}

// TestCliqueNaPaginaTiraFocoDoCampo reproduz o Backspace que não apagava a Anotação: com o painel de
// busca aberto e o campo focado, clicar na Página precisa devolver o foco à janela, senão a tecla vai
// para o campo. Clique dentro do painel de busca não tira o foco. Roteador real do Gio, com o ponteiro
// enfileirado. Negativo plantado: sem o FocusCmd no Press, o foco fica no campo e o teste reprova.
func TestCliqueNaPaginaTiraFocoDoCampo(t *testing.T) {
	e := &estado{th: material.NewTheme()}
	e.campoBusca.SingleLine = true
	var r input.Router
	const esq = 280
	quadro := func(pede bool) {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Source: r.Source(), Constraints: layout.Exact(image.Pt(1000, 600))}
		event.Op(&ops, &e.raiz)
		e.aplicaFocoJanela(gtx.Source, true, pede)
		for {
			if _, ok := gtx.Event(key.FocusFilter{Target: &e.raiz}); !ok {
				break
			}
		}
		// WHY a área do ponteiro na janela inteira: é como o layout registra e.pagina.
		area := clip.Rect(image.Rect(0, 0, 1000, 600)).Push(&ops)
		event.Op(&ops, &e.pagina)
		area.Pop()
		e.tratarPonteiro(gtx.Source, 1, 0, esq)
		material.Editor(e.th, &e.campoBusca, "").Layout(layout.Context{Ops: &ops, Source: gtx.Source, Constraints: layout.Exact(image.Pt(esq, 40))})
		r.Frame(&ops)
	}
	clica := func(x float32) {
		r.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, 300)},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(x, 300)},
		)
		quadro(false)
		quadro(false)
	}
	quadro(true)
	quadro(false)
	if !r.Source().Focused(&e.campoBusca) {
		t.Fatal("o campo não recebeu o foco")
	}
	clica(esq - 100)
	if !r.Source().Focused(&e.campoBusca) {
		t.Fatal("clique no painel de busca tirou o foco do campo")
	}
	clica(esq + 300)
	if r.Source().Focused(&e.campoBusca) || !r.Source().Focused(&e.raiz) {
		t.Fatal("clique na Página: o foco ficou no campo; Backspace apagaria a busca")
	}
}

// TestAlternaPainelBusca (AC23.2): o atalho, o menu e o botão da barra usam a mesma decisão. Painel
// aberto fecha; fechado abre. Negativo plantado: devolver sempre false nunca fecha e reprova.
func TestAlternaPainelBusca(t *testing.T) {
	if !buscaAlternaFecha(true) {
		t.Fatal("painel aberto: alternar devia fechar")
	}
	if buscaAlternaFecha(false) {
		t.Fatal("painel fechado: alternar devia abrir")
	}
}

// TestToggleSearchPanelPedeDocumento: sem documento não há o que buscar, então o botão e o item de
// menu ficam apagados, como o Buscar. Com documento ficam ativos.
func TestToggleSearchPanelPedeDocumento(t *testing.T) {
	if acaoHabilitadaEm(domain.ActToggleSearchPanel, estadoAcoes{}) {
		t.Fatal("painel de busca ativo sem documento")
	}
	if !acaoHabilitadaEm(domain.ActToggleSearchPanel, estadoAcoes{temDocumento: true}) {
		t.Fatal("painel de busca apagado com documento")
	}
}

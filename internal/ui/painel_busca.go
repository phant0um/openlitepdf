package ui

import (
	"fmt"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/ui/busca"
)

// Painel de busca (spec 005): coluna à esquerda com o topo da busca e a lista de resultados. Este
// arquivo só desenha e lê cliques; a montagem da lista é busca.MontaLista, que o teste cobre sem Gio.

// antesVisivel é quantos caracteres do texto antes do termo a linha mostra. WHY menos que os 40 do
// motor: a linha tem 280 dp; com o Antes inteiro, o termo ficaria no fim da linha ou fora dela.
const antesVisivel = 16

// colunaBusca desenha o painel de busca, ou nada quando ele está escondido. Mesmo contrato de
// colunaPainel: Dimensions vazio deixa a largura para a Página (AC21.5).
func (e *estado) colunaBusca(gtx layout.Context, visivel bool, src input.Source) layout.Dimensions {
	if !visivel {
		return layout.Dimensions{}
	}
	w := larguraColunaBusca(gtx, true)
	gtx.Constraints.Min.X = w
	gtx.Constraints.Max.X = w
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return e.topoBusca(gtx, src)
		}),
		layout.Flexed(1, e.listaBusca),
	)
}

// larguraColunaBusca é a largura, em px, que o painel de busca ocupa à esquerda da Página: zero
// escondido, 280 dp (ou a janela, se menor) visível. WHY uma função só: o layout usa este valor para
// desenhar e o ponteiro usa o mesmo para descontar o painel do clique. Com duas contas separadas, uma
// mudança em uma delas deslocaria a marcação em relação ao texto.
func larguraColunaBusca(gtx layout.Context, visivel bool) int {
	if !visivel {
		return 0
	}
	return min(gtx.Dp(unit.Dp(painelLarguraDp)), gtx.Constraints.Max.X)
}

// tipoEntrada diz o que uma entrada da lista desenha.
type tipoEntrada int

const (
	entradaCabecalho tipoEntrada = iota + 1
	entradaLinha
	entradaFora
)

// entradaBusca é uma linha da widget.List do painel: cabeçalho de Página, ocorrência ou o aviso do
// teto. WHY uma lista plana: widget.List rola uma sequência só; grupos aninhados não rolariam juntos.
type entradaBusca struct {
	tipo   tipoEntrada
	pagina int
	total  int
	linha  busca.Linha
	fora   int
}

// entradasDaLista achata os grupos na ordem de desenho: o cabeçalho de cada Página, as linhas dela e,
// no fim, o aviso de quantas ficaram fora (AC22.1, AC22.5).
func entradasDaLista(l busca.Lista) []entradaBusca {
	var out []entradaBusca
	for _, g := range l.Grupos {
		out = append(out, entradaBusca{tipo: entradaCabecalho, pagina: g.Pagina, total: g.Total})
		for _, ln := range g.Linhas {
			out = append(out, entradaBusca{tipo: entradaLinha, linha: ln})
		}
	}
	if l.Fora > 0 {
		out = append(out, entradaBusca{tipo: entradaFora, fora: l.Fora})
	}
	return out
}

// posicaoDaAtual devolve a posição da ocorrência atual na lista plana, ou -1 se ela não está na lista
// (sem busca, ou cortada pelo teto).
func posicaoDaAtual(ents []entradaBusca) int {
	for k, en := range ents {
		if en.tipo == entradaLinha && en.linha.Atual {
			return k
		}
	}
	return -1
}

// precisaRolar diz se a linha k está fora da parte visível da lista, que começa em primeira e mostra
// visiveis entradas. WHY só fora da vista: se a linha já aparece, rolar mexeria a lista à toa (a mesma
// regra da AC15.4 para a Página).
func precisaRolar(k, primeira, visiveis int) bool {
	return k >= 0 && (k < primeira || k >= primeira+visiveis)
}

// encurtaAntes mostra só o fim do texto antes do termo, com reticências quando corta. HOW: conta em
// runas, não em bytes, para não partir um caractere acentuado no meio.
func encurtaAntes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	rs := []rune(s)
	return "…" + string(rs[len(rs)-n:])
}

// listaBusca desenha a lista de resultados. Os cliques são lidos antes do desenho, pelo mesmo motivo
// do painel de Anotações: no Gio 0.10, Clickable.Layout descarta o clique que ninguém leu.
func (e *estado) listaBusca(gtx layout.Context) layout.Dimensions {
	e.mu.Lock()
	snap := e.busca
	e.mu.Unlock()
	ents := entradasDaLista(busca.MontaLista(snap.Todas(), snap.Indice(), domain.MaxSearchListed))
	for len(e.buscaBotoes) < len(ents) {
		e.buscaBotoes = append(e.buscaBotoes, widget.Clickable{})
	}
	for k, en := range ents {
		if en.tipo == entradaLinha && e.buscaBotoes[k].Clicked(gtx) {
			e.escolheOcorrencia(en.linha.Indice)
		}
	}
	e.buscaLista.Axis = layout.Vertical
	// AC22.4: a lista acompanha a atual quando ela muda por Cmd+G, Enter ou clique. WHY só na mudança:
	// a cada quadro, a lista voltaria para a atual e a pessoa não conseguiria rolar para ver as outras.
	if a := snap.Indice(); a != e.buscaUltimaAtual {
		e.buscaUltimaAtual = a
		pos := e.buscaLista.Position
		if k := posicaoDaAtual(ents); precisaRolar(k, pos.First, pos.Count) {
			e.buscaLista.ScrollTo(k)
		}
	}
	if len(ents) == 0 {
		if snap.Termo() == "" {
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}
		return layout.UniformInset(unit.Dp(8)).Layout(gtx, material.Body2(e.th, Texto("busca_vazia")).Layout)
	}
	return material.List(e.th, &e.buscaLista).Layout(gtx, len(ents), func(gtx layout.Context, k int) layout.Dimensions {
		en := ents[k]
		switch en.tipo {
		case entradaCabecalho:
			cab := fmt.Sprintf("%s %d (%d)", Texto("painel_pagina"), en.pagina, en.total)
			return layout.Inset{Top: unit.Dp(8), Left: unit.Dp(8), Bottom: unit.Dp(2)}.Layout(gtx, material.Label(e.th, unit.Sp(12), cab).Layout)
		case entradaFora:
			aviso := fmt.Sprintf("+%d %s", en.fora, Texto("busca_fora"))
			return layout.UniformInset(unit.Dp(8)).Layout(gtx, material.Caption(e.th, aviso).Layout)
		}
		return e.linhaBusca(gtx, en.linha, &e.buscaBotoes[k])
	})
}

// linhaBusca desenha uma ocorrência numa linha só: o fim do texto antes, o termo em negrito e o texto
// depois, cortado com reticências (AC22.2). A linha da atual leva o fundo da linha marcada do painel
// de Anotações. HOW do fundo: grava o conteúdo, mede, pinta o fundo e só então põe o conteúdo por cima.
func (e *estado) linhaBusca(gtx layout.Context, ln busca.Linha, b *widget.Clickable) layout.Dimensions {
	rec := op.Record(gtx.Ops)
	dims := b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(3), Bottom: unit.Dp(3), Left: unit.Dp(12), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			antes := material.Body2(e.th, encurtaAntes(ln.Antes, antesVisivel))
			antes.MaxLines = 1
			termo := material.Body2(e.th, ln.Termo)
			termo.Font.Weight = font.Bold
			termo.MaxLines = 1
			depois := material.Body2(e.th, ln.Depois)
			depois.MaxLines = 1
			depois.Truncator = "…"
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(antes.Layout),
				layout.Rigid(termo.Layout),
				layout.Flexed(1, depois.Layout),
			)
		})
	})
	conteudo := rec.Stop()
	if ln.Atual {
		paint.FillShape(gtx.Ops, misturaCor(e.th.Bg, e.th.Fg, 0.15), clip.Rect{Max: dims.Size}.Op())
	}
	conteudo.Add(gtx.Ops)
	return dims
}

package ui

import (
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/ui/macbridge"
)

// contaRender devolve um render fake que conta quantas vezes o motor foi chamado. WHY contar e não
// só devolver um raster: a prova do cache é o número de renders, não o conteúdo do desenho.
func contaRender(bytesPorPagina int) (macbridge.Desenho, *int) {
	n := 0
	return func(pagina int) (macbridge.Raster, bool) {
		n++
		return macbridge.Raster{W: 1, H: bytesPorPagina / 4, RGBA: make([]byte, bytesPorPagina)}, true
	}, &n
}

// AC8.7 (cache): a prévia chama drawRect várias vezes para a mesma página; duas pedidas da mesma
// página geram um único render. Mutante: sem cache, o segundo pedido volta ao motor e o teste reprova.
func TestCacheRasterMesmaPaginaRendeUmaVez(t *testing.T) {
	render, n := contaRender(64)
	c := novoCacheRaster(1<<20, domain.PrintScale, func() bool { return true }, render)
	c.Desenho(1)
	c.Desenho(1)
	if *n != 1 {
		t.Fatalf("duas chamadas à mesma página: renders = %d; quer 1", *n)
	}
	c.Desenho(2)
	if *n != 2 {
		t.Fatalf("página nova: renders = %d; quer 2", *n)
	}
}

// AC8.7 (cache): ao terminar a operação o cache tem de estar vazio. A operação é executaImpressao; o
// fake do painel chama a página duas vezes dentro da operação e guarda o desenho. Depois do retorno,
// chamar o desenho de novo tem de voltar ao motor, o que só acontece se o cache foi esvaziado. Mutante:
// tirar o defer c.Esvazia() faz o pedido pós-operação sair do cache e o teste reprova.
func TestExecutaImpressaoEsvaziaAoTerminar(t *testing.T) {
	render, n := contaRender(64)
	var desenhoDaOperacao macbridge.Desenho
	e := &estado{geracao: 1, impressora: func(_ string, _ []macbridge.Tamanho, d macbridge.Desenho) error {
		desenhoDaOperacao = d
		d(1)
		d(1)
		return nil
	}}
	if err := e.executaImpressao("t", []macbridge.Tamanho{{W: 595, H: 842}}, 1, render); err != nil {
		t.Fatalf("executaImpressao: err = %v", err)
	}
	if *n != 1 {
		t.Fatalf("dentro da operação: renders = %d; quer 1", *n)
	}
	desenhoDaOperacao(1)
	if *n != 2 {
		t.Fatalf("depois da operação: renders = %d; quer 2 (cache esvaziado)", *n)
	}
}

// AC8.7 (cache): Esvazia zera itens e bytes; a conta de bytes volta a zero para a próxima operação não
// herdar memória de conta.
func TestCacheRasterEsvaziaZeraContagem(t *testing.T) {
	render, _ := contaRender(64)
	c := novoCacheRaster(1<<20, domain.PrintScale, func() bool { return true }, render)
	c.Desenho(1)
	c.Desenho(2)
	if itens, bytes := c.Tamanho(); itens != 2 || bytes != 128 {
		t.Fatalf("antes de esvaziar: itens=%d bytes=%d; quer 2 e 128", itens, bytes)
	}
	c.Esvazia()
	if itens, bytes := c.Tamanho(); itens != 0 || bytes != 0 {
		t.Fatalf("depois de esvaziar: itens=%d bytes=%d; quer 0 e 0", itens, bytes)
	}
}

// AC8.7 (cache): o orçamento em bytes despeja o menos usado. Com orçamento de 128 bytes e páginas de 64,
// a terceira página expulsa a mais antiga; ela volta ao motor, e as recentes continuam no cache.
func TestCacheRasterDespejaMenosUsadoAoPassarOOrcamento(t *testing.T) {
	render, n := contaRender(64)
	c := novoCacheRaster(128, domain.PrintScale, func() bool { return true }, render)
	c.Desenho(1)
	c.Desenho(2)
	c.Desenho(1) // página 1 vira a mais recente; a 2 passa a ser a candidata a despejo
	c.Desenho(3) // estoura o orçamento: despeja a 2
	if itens, bytes := c.Tamanho(); itens != 2 || bytes > 128 {
		t.Fatalf("depois do despejo: itens=%d bytes=%d; quer 2 e até 128", itens, bytes)
	}
	antes := *n
	c.Desenho(1)
	if *n != antes {
		t.Fatalf("página 1 (recente) saiu do cache: renders %d -> %d", antes, *n)
	}
	c.Desenho(2)
	if *n != antes+1 {
		t.Fatalf("página 2 (despejada) não voltou ao motor: renders %d -> %d", antes, *n)
	}
}

// AC8.7 (cache): raster maior que o orçamento inteiro não entra no cache. Guardá-lo só trocaria a
// memória de tudo por um item que nunca caberia junto com o resto.
func TestCacheRasterNaoGuardaRasterMaiorQueOOrcamento(t *testing.T) {
	render, n := contaRender(256)
	c := novoCacheRaster(128, domain.PrintScale, func() bool { return true }, render)
	c.Desenho(1)
	c.Desenho(1)
	if *n != 2 {
		t.Fatalf("raster acima do orçamento: renders = %d; quer 2 (sem cache)", *n)
	}
	if itens, _ := c.Tamanho(); itens != 0 {
		t.Fatalf("itens = %d; quer 0", itens)
	}
}

// AC8.7 (cache): documento trocado no meio do painel (geração mudou) não serve raster do cache nem
// chama o motor. Sem essa checagem antes da busca, um raster da geração velha sairia para o papel.
func TestCacheRasterDocumentoTrocadoNaoServeCache(t *testing.T) {
	render, n := contaRender(64)
	vivo := true
	c := novoCacheRaster(1<<20, domain.PrintScale, func() bool { return vivo }, render)
	c.Desenho(1)
	vivo = false
	if _, ok := c.Desenho(1); ok {
		t.Fatal("documento trocado: Desenho devolveu raster do cache; quer falso")
	}
	if *n != 1 {
		t.Fatalf("renders = %d; quer 1 (nenhum render novo após a troca)", *n)
	}
}

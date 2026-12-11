package ui

import (
	"container/list"
	"context"
	"errors"
	"image"
	"log"
	"math"
	"path/filepath"
	"sync"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/ui/edicao"
	"openlitepdf/internal/ui/macbridge"
)

// Impressão (AC8.7, ADR 0008). A decisão e o fluxo ficam aqui em Go puro, com portas injetadas, para
// o teste provar a ordem (salvar antes de mandar página ao painel) sem AppKit nem motor.

// decisaoImprime é o que Cmd+P faz antes de qualquer página sair. Começa em 1 pelo mesmo motivo de
// decisaoCopia: o zero value não pode parecer uma decisão.
type decisaoImprime int

const (
	// imprimeDireto: nada pendente, o arquivo já é o que está na tela; o painel abre na hora.
	imprimeDireto decisaoImprime = iota + 1
	// perguntaSalvar: há alteração não salva; antes do painel, a pessoa escolhe salvar ou cancelar.
	perguntaSalvar
)

// decidePrint é a decisão pura de Cmd+P. Com alteração pendente, a impressão não pode sair do arquivo
// gravado sem que a pessoa saiba, então pergunta antes de qualquer página ir ao painel (AC8.7b).
// WHY só a flag e não o documento: a regra não depende do conteúdo, e quem chama já sabe se há
// pendência (Editado) sob a trava.
func decidePrint(pendentes bool) decisaoImprime {
	if pendentes {
		return perguntaSalvar
	}
	return imprimeDireto
}

// Impressora é a porta para o painel nativo. No macOS é macbridge.Imprime; a janela a guarda no
// estado, para o teste poder trocar por um fake sem AppKit. WHY função e não interface: a porta tem
// um único método e nenhum estado próprio; uma função basta e o fake fica numa linha.
type Impressora func(titulo string, paginas []macbridge.Tamanho, desenha macbridge.Desenho) error

// errNaoImprimiu marca os caminhos em que o usuário ou um passo anterior já deu o aviso (Cancelar,
// falha de save). Quem chama não mostra mais nada por cima disso.
var errNaoImprimiu = errors.New("impressão não iniciada")

// portasImprime são as chamadas que o fluxo faz, injetadas: a pergunta, o save e o envio ao painel.
// WHY portas: o teste (AC8.7b) troca cada uma por um fake que grava a ordem, e prova que nenhuma
// página chega ao painel antes do save.
type portasImprime struct {
	// Pergunta devolve 0 para "Salvar e imprimir"; qualquer outro valor é cancelar.
	Pergunta func() int
	// Salva grava as pendências, recarrega o motor e diz se o arquivo ficou igual à tela.
	Salva func() bool
	// Imprime manda o job ao painel nativo.
	Imprime func() error
}

// fluxoImprime aplica a decisão. Imprime só roda quando não há pendência, ou quando o save deu certo.
// Cancelar e falha de save devolvem errNaoImprimiu: nada foi impresso e nada precisa de aviso novo.
func fluxoImprime(pendentes bool, p portasImprime) error {
	if decidePrint(pendentes) == imprimeDireto {
		return p.Imprime()
	}
	if p.Pergunta() != 0 {
		return errNaoImprimiu
	}
	if !p.Salva() {
		return errNaoImprimiu
	}
	return p.Imprime()
}

// tamanhosDasPaginas converte o MediaBox de cada página em pontos, com a rotação aplicada. WHY aqui e
// não no macbridge: a regra de rotação é do PDF, e o macbridge só recebe números prontos (espelha
// printPixelSize do motor).
func tamanhosDasPaginas(infos []engine.PageInfo) []macbridge.Tamanho {
	out := make([]macbridge.Tamanho, 0, len(infos))
	for _, info := range infos {
		w := math.Abs(info.MediaBox.X1 - info.MediaBox.X0)
		h := math.Abs(info.MediaBox.Y1 - info.MediaBox.Y0)
		if info.Rotation == 90 || info.Rotation == 270 {
			w, h = h, w
		}
		out = append(out, macbridge.Tamanho{W: w, H: h})
	}
	return out
}

// perguntaSalvarImprime mostra a pergunta de Cmd+P. Roda fora de e.mu: Pergunta faz dispatch_sync
// para a main thread, pelo mesmo motivo de perguntaTroca.
func perguntaSalvarImprime() int {
	return macbridge.Pergunta(Texto("imprime_pergunta"), Texto("botao_salvar_imprimir"), Texto("troca_cancelar"))
}

// tentaImprimir é Cmd+P e o item de menu. Roda numa goroutine. HOW: e.mu só lê a pendência; o fluxo,
// o save e o painel rodam fora da trava. imprimindo impede dois Cmd+P sobre o mesmo documento.
func (e *estado) tentaImprimir() {
	if !e.imprimindo.CompareAndSwap(false, true) {
		return
	}
	defer e.imprimindo.Store(false)
	e.mu.Lock()
	a := e.anota
	pendentes := a != nil && a.ed.Editado()
	e.mu.Unlock()
	if a == nil {
		return
	}
	err := fluxoImprime(pendentes, portasImprime{
		Pergunta: perguntaSalvarImprime,
		Salva:    e.salvaParaImprimir,
		Imprime:  e.imprimeSalvo,
	})
	if err == nil || errors.Is(err, errNaoImprimiu) {
		return
	}
	log.Printf("imprimir: %v", err)
	macbridge.Pergunta(Texto("imprime_falhou"), Texto("imprime_falhou_botao"))
}

// salvaParaImprimir grava antes de imprimir: o papel tem de bater com o arquivo (ADR 0008). Devolve
// falso se o save não deixou o documento limpo (falha, ou duplicata cancelada que deixa a anotação
// pendente), se o motor não recarregou, ou se um Cmd+S já está correndo. WHY o salvando: dois saves
// simultâneos disputariam o mesmo arquivo; quem perde não imprime.
func (e *estado) salvaParaImprimir() bool {
	if !e.salvando.CompareAndSwap(false, true) {
		return false
	}
	defer e.salvando.Store(false)
	e.mu.Lock()
	a := e.anota
	e.mu.Unlock()
	if a == nil {
		return false
	}
	ok, err := e.gravaPendentes(a)
	e.w.Invalidate()
	if err != nil {
		log.Printf("salvar para imprimir: %v", err)
		macbridge.Pergunta(textoErro(err), Texto("salvar_falhou_botao"))
		return false
	}
	if !ok {
		return false
	}
	// WHY recarrega aqui e não em goroutine: o painel de impressão rasteriza pelo motor. Se o motor
	// ainda tivesse os bytes de antes do save, as anotações gravadas sumiriam do papel.
	if err := e.recarregaMotor(); err != nil {
		log.Printf("recarregar para imprimir: %v", err)
		macbridge.Pergunta(Texto("imprime_falhou"), Texto("imprime_falhou_botao"))
		return false
	}
	go e.atualizaPainel()
	return true
}

// imprimeSalvo monta as páginas e entrega o job à porta de impressão. A geração é lida depois do
// save (que a pode ter mudado com o recarregamento), e cada página confere se o documento ainda é o
// mesmo antes de renderizar: um documento trocado no meio do painel não vira páginas do outro.
func (e *estado) imprimeSalvo() error {
	e.mu.Lock()
	a := e.anota
	gen := e.geracao
	var paginas []macbridge.Tamanho
	if a != nil {
		paginas = tamanhosDasPaginas(a.infos)
	}
	e.mu.Unlock()
	if a == nil {
		return errNaoImprimiu
	}
	return e.executaImpressao(filepath.Base(a.grav.Caminho), paginas, gen, e.renderPaginaImpressao)
}

// renderPagina é o rasterizador de uma página para impressão. Existe como tipo para o teste trocar o
// motor por um fake e contar as chamadas; em produção é e.renderPaginaImpressao.
type renderPagina = macbridge.Desenho

// executaImpressao roda uma operação de impressão inteira. WHY o cache nasce aqui e morre aqui: a
// prévia do painel chama drawRect a cada rolagem, e cada chamada voltaria ao motor para rasterizar a
// mesma página. O cache vive só enquanto o painel está aberto (Imprime é síncrono) e o defer o
// esvazia na saída, então nenhum raster de 64 MP sobrevive à impressão.
func (e *estado) executaImpressao(titulo string, paginas []macbridge.Tamanho, gen uint64, render renderPagina) error {
	atual := func() bool {
		e.mu.Lock()
		defer e.mu.Unlock()
		return e.geracao == gen
	}
	c := novoCacheRaster(orcamentoCacheImpressao, domain.PrintScale, atual, render)
	defer c.Esvazia()
	return e.impressora(titulo, paginas, c.Desenho)
}

// renderPaginaImpressao rasteriza uma página com as flags de impressão (ADR 0008): anotações no papel
// e escala de PrintDPI, que o motor reduz para caber no teto de 64 MP. Roda na main thread e manda o
// render pela fila do motor; o prazo de 5 s por página é o do próprio RenderPage. Não toma e.mu: a
// checagem de geração fica no cache, que roda antes.
func (e *estado) renderPaginaImpressao(pagina int) (macbridge.Raster, bool) {
	var img *image.RGBA
	err := e.rend.Faz(func(eng engine.Engine) error {
		var err error
		img, err = eng.RenderPage(context.Background(), pagina, engine.RenderOptions{
			Scale:       domain.PrintScale,
			Annotations: true,
			Print:       true,
		})
		return err
	})
	if err != nil {
		log.Printf("imprimir página %d: %v", pagina, err)
		return macbridge.Raster{}, false
	}
	return macbridge.Raster{W: img.Bounds().Dx(), H: img.Bounds().Dy(), RGBA: img.Pix}, true
}

// orcamentoCacheImpressao limita a memória dos rasters da operação. 256 MiB é o tamanho de uma página
// de 64 MP em RGBA (teto de PrintDPI): cabe uma página grande inteira, ou várias pequenas. WHY orçamento
// em bytes e não número de páginas: uma página A0 e uma A4 não custam o mesmo, e o teto de 64 MP é o
// que o Go já aplica ao render.
const orcamentoCacheImpressao int64 = 256 << 20

// chaveRaster identifica um raster do cache: a página e a escala com que foi rasterizada. WHY a escala
// na chave: um raster numa escala não serve para outra, e a chave deixa isso explícito em vez de
// depender de a escala nunca mudar dentro da operação.
type chaveRaster struct {
	pagina int
	escala float64
}

// entradaRaster é o valor guardado na lista LRU: a chave volta junto para o despejo saber o que apagar.
type entradaRaster struct {
	chave  chaveRaster
	raster macbridge.Raster
}

// cacheRaster guarda os rasters já prontos de uma operação de impressão e despeja o menos usado
// quando passa do orçamento (LRU). WHY LRU e não só a última página: a prévia rola entre páginas, e
// com uma única posição cada volta de rolagem re-renderizaria a página anterior; o LRU segura a
// janela de páginas recentes que a rolagem percorre, e o orçamento limita o pico.
// WHY o mutex próprio e não e.mu: o cache é lido na main thread durante o painel, e segurar e.mu
// enquanto o render espera a fila do motor é o deadlock que trava_test.go proíbe.
type cacheRaster struct {
	mu        sync.Mutex
	orcamento int64
	usado     int64
	escala    float64
	// atual diz se o documento ainda é o da operação. Roda antes da busca, para que um raster de
	// geração antiga não saia do cache depois de o documento ter sido trocado no meio do painel.
	atual  func() bool
	render renderPagina
	ordem  *list.List
	itens  map[chaveRaster]*list.Element
}

// novoCacheRaster cria um cache vazio. Orçamento zero ou negativo desliga o cache na prática: nada
// cabe, e cada chamada re-renderiza (o mutante do teste usa isso para provar que o cache faz falta).
func novoCacheRaster(orcamento int64, escala float64, atual func() bool, render renderPagina) *cacheRaster {
	return &cacheRaster{
		orcamento: orcamento,
		escala:    escala,
		atual:     atual,
		render:    render,
		ordem:     list.New(),
		itens:     make(map[chaveRaster]*list.Element),
	}
}

// Desenho é a função que a ponte chama por página. Acertar o cache não toca o motor; errar chama o
// render sem segurar o mutex, porque o render espera a fila do motor e a main thread não pode ficar
// presa com a trava do cache.
func (c *cacheRaster) Desenho(pagina int) (macbridge.Raster, bool) {
	if !c.atual() {
		return macbridge.Raster{}, false
	}
	k := chaveRaster{pagina: pagina, escala: c.escala}
	c.mu.Lock()
	if el, ok := c.itens[k]; ok {
		c.ordem.MoveToFront(el)
		r := el.Value.(*entradaRaster).raster
		c.mu.Unlock()
		return r, true
	}
	c.mu.Unlock()

	r, ok := c.render(pagina)
	if !ok {
		return r, false
	}
	c.guarda(k, r)
	return r, true
}

// guarda põe o raster no cache, despejando os mais antigos até caber. Raster maior que o orçamento
// inteiro não entra: despejar tudo para guardar um item que nunca caberia junto só trocaria memória
// por nada. WHY o despejo antes do insert: o pico nunca passa do orçamento mais um raster.
func (c *cacheRaster) guarda(k chaveRaster, r macbridge.Raster) {
	n := int64(len(r.RGBA))
	if n > c.orcamento {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.itens[k]; ok {
		return
	}
	for c.usado+n > c.orcamento {
		ultimo := c.ordem.Back()
		if ultimo == nil {
			break
		}
		e := c.ordem.Remove(ultimo).(*entradaRaster)
		delete(c.itens, e.chave)
		c.usado -= int64(len(e.raster.RGBA))
	}
	c.itens[k] = c.ordem.PushFront(&entradaRaster{chave: k, raster: r})
	c.usado += n
}

// Esvazia solta todos os rasters. É o fim da operação: o painel já devolveu e a memória dos rasters
// (dezenas de MB por página grande) tem de voltar antes da próxima impressão, não ao fim do app.
func (c *cacheRaster) Esvazia() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ordem.Init()
	c.itens = make(map[chaveRaster]*list.Element)
	c.usado = 0
}

// Tamanho diz quantos rasters e bytes o cache guarda agora. Usado pelo teste para provar que a
// operação esvaziou o cache e que o orçamento não foi ultrapassado.
func (c *cacheRaster) Tamanho() (itens int, bytes int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.itens), c.usado
}

// estadoAcoes é o que a regra de habilitação precisa saber do estado da janela. Quatro flags
// bastam: a regra não depende do conteúdo do documento, só de haver um, de haver Seleção e de haver
// algo para desfazer ou refazer.
type estadoAcoes struct {
	temDocumento bool
	temSelecao   bool
	podeDesfazer bool
	podeRefazer  bool
	// temAnotSel diz se há uma Anotação escolhida com Selecionar (AC19.3): só ela pode ser excluída.
	temAnotSel bool
	// ferramenta é a ferramenta ativa do editor; zero quando não há documento. Só a barra usa: decide
	// qual botão de ferramenta aparece destacado (botaoAtivo).
	ferramenta edicao.Ferramenta
}

// acaoHabilitadaEm decide se o item de menu e o botão da barra ficam ativos (AC13.3). Mesma regra
// para os dois, para que um botão nunca esteja ativo onde o menu não está. Ação sem efeito possível
// fica desabilitada e não dispara nada.
// WHY Abrir, Salvar e Fechar sempre ativos: são as ações que fazem sentido sem documento; o teste
// commitado TestAcaoHabilitadaImprimirPedeDocumento exige isso.
// WHY Nota só pede documento, não Seleção: a nota é colocada no ponto clicado (pedeNota recebe um
// Point, não quads), então não depende de texto selecionado.
// WHY Destacar e Sublinhar só pedem documento: H e U trocam a ferramenta de arrasto (concluiArrasto
// marca pelo gesto), e não marcam a Seleção. Exigir Seleção apagaria o botão justamente quando a
// pessoa quer escolher a ferramenta antes de arrastar. Só Copiar como citação lê a Seleção.
// As demais ações não mudam com o estado: ficam ativas, como hoje.
func acaoHabilitadaEm(a domain.Action, s estadoAcoes) bool {
	switch a {
	// WHY ActTogglePanel sempre ativo: o painel é layout e não depende de documento. Sem documento a
	// coluna só mostra o convite vazio, e esconder ou mostrar não estraga nada.
	case domain.ActOpen, domain.ActSave, domain.ActClose, domain.ActTogglePanel:
		return true
	case domain.ActUndo:
		return s.temDocumento && s.podeDesfazer
	case domain.ActRedo:
		return s.temDocumento && s.podeRefazer
	case domain.ActCopyCitation:
		return s.temDocumento && s.temSelecao
	case domain.ActDeleteAnnot:
		return s.temDocumento && s.temAnotSel
	case domain.ActPrevPage, domain.ActNextPage, domain.ActZoomOut, domain.ActZoomIn,
		domain.ActHighlight, domain.ActUnderline, domain.ActNote, domain.ActFind, domain.ActToggleSearchPanel, domain.ActExportAnnots, domain.ActPrint,
		domain.ActNextMatch, domain.ActPrevMatch:
		return s.temDocumento
	}
	return true
}

// acaoHabilitada é a regra antiga, de antes da Seleção e da pilha (AC8.7). A janela não a usa mais:
// callbacksMac chama acaoHabilitadaEm. Fica só porque menu_habilitado_test.go a chama e o arquivo é
// commitado (o hook guard-test-edit impede editá-lo). Não copiar para código novo.
// WHY só Imprimir: as outras ações sem documento já são no-op silencioso ou abrem algo (Abrir), e
// apagar o menu inteiro esconderia atalhos que a pessoa usa para descobrir o app.
func acaoHabilitada(a domain.Action, temDocumento bool) bool {
	if a == domain.ActPrint || a == domain.ActExportAnnots {
		return temDocumento
	}
	return true
}

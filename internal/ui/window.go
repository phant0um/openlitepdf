// Package ui é a janela Gio. Toda regra de tela (zoom, rolagem, páginas visíveis) está no
// pacote viewer; aqui fica só o que depende de Gio: eventos, desenho e o diálogo de abrir.
package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"log"
	"math"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/explorer"

	"openlitepdf/internal/cli"
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/pagecache"
	"openlitepdf/internal/readstate"
	"openlitepdf/internal/ui/busca"
	"openlitepdf/internal/ui/edicao"
	"openlitepdf/internal/ui/macbridge"
	"openlitepdf/internal/ui/render"
	"openlitepdf/internal/ui/viewer"
)

// ppdPadrao é quantos pixels cabem em um dp. O Gio informa o valor real pelo contexto a
// cada frame; a constante só existe para o caso em que a medida ainda não chegou.
const ppdPadrao = 2.0

// estado guarda o que a janela mostra. A goroutine do Gio lê e desenha; o diálogo e a
// abertura rodam em outras goroutines e mexem no modelo, por isso o mutex.
type estado struct {
	w    *app.Window
	th   *material.Theme
	exp  *explorer.Explorer
	km   domain.Keymap
	raiz int // tag do foco: só teclado chega aqui; ponteiro e rolagem têm tag própria (pagina)
	// pagina é a tag dos ponteiros da Página (clique, arrasto, rolagem). Registrada com clip abaixo da
	// barra, em layout: sem o clip, um clique num botão da barra começaria uma Seleção na Página.
	pagina int
	// barra é a faixa de botões do topo (AC13.1). Só o laço de quadros a toca, pelo motivo dos Clickable.
	barra barraEstado
	// disparaTeste substitui aplicaAcao nos testes de clique (ver dispara). Nil em produção.
	disparaTeste func(domain.Action)
	// painelVisivel diz se a coluna de anotações aparece (AC18.1). Atômico porque o botão, o menu e o
	// laço de quadros o leem de goroutines diferentes. Começa true (ver run): o zero value seria false.
	painelVisivel atomic.Bool
	// corRealce é a cor escolhida para o realce, como domain.CorDestaque; zero é "ainda não escolheu",
	// e corEscolhida trata como o padrão (AC17.3). Atômico: o clique escreve no laço de quadros e a
	// criação da pendente lê numa goroutine.
	corRealce atomic.Int32

	rend *render.Renderer

	mu     sync.Mutex
	modelo *viewer.Modelo // nil enquanto não há documento
	erro   string         // causa e próximo passo do último erro de abertura; vazio se não há erro
	view   uintptr        // NSView do Gio no macOS; zero fora do macOS ou antes da primeira ViewEvent

	// anota é a edição do documento aberto (pendências e gravador); nil antes da abertura.
	anota *anotacao
	// salvando fica true enquanto um Cmd+S roda (ver salvaPendentes). Atômico porque é lido fora
	// de e.mu: a goroutine do save solta a trava enquanto o alerta espera o usuário.
	salvando atomic.Bool
	// fechando fica true enquanto uma tentativa de fechar espera a resposta da pergunta (ver
	// tentaFechar). Impede que dois cliques no vermelho empilhem dois alertas.
	fechando atomic.Bool
	// arrasto é o gesto em curso; nil quando o botão não está pressionado sobre uma página.
	arrasto *arrasto
	// larguraDp é a largura da área de leitura, em dp. Serve para centralizar a página no clique.
	larguraDp float64
	// selPagina e selecao são o texto que o último arrasto de Seleção pegou: a página e os quads em pt.
	// Ficam até o próximo gesto ou a abertura de outro PDF; o desenho os pinta sobre a página.
	selPagina int
	selecao   []domain.Quad
	// anotSel é a Anotação escolhida com a ferramenta Selecionar (AC19.2). Sob e.mu; nil sem seleção.
	anotSel *selAnota
	// selVista é a mesma seleção, lida pelo laço de quadros (painel) sem e.mu. Escrita junto com anotSel.
	selVista atomic.Pointer[selAnota]
	// copiaPendente é o texto que um Cmd+C já leu do motor e espera o próximo quadro para ir ao
	// clipboard (ver leCopia). Sob e.mu; o layout o zera ao emitir o comando.
	copiaPendente string
	// painel são as linhas do painel de anotações (AC9.4), na ordem do domínio. Relidas em goroutine
	// após abrir e após cada save; lidas sob e.mu. Vazio enquanto não há documento.
	painel []domain.PanelRow
	// geracao sobe a cada abertura e a cada recarregamento do motor. Uma leitura do painel só entra
	// se a geração ainda for a mesma de quando começou (deveAplicarPainel).
	geracao uint64
	// painelLista e painelBotoes são o estado de rolagem e de clique da coluna. Só o laço de quadros
	// os toca; painelBotoes tem um Clickable por linha, na mesma ordem de e.painel.
	painelLista  widget.List
	painelBotoes []widget.Clickable
	// painelCitacoes tem um botão "Copiar como citação" por linha, na mesma ordem de e.painel.
	painelCitacoes []widget.Clickable
	// busca é o termo e as ocorrências da busca corrente (AC3.x). Lido e escrito sob e.mu; o desenho
	// copia o valor sob a trava e pinta sem ela.
	busca busca.Estado
	// buscaAberta diz se o painel de busca está na tela (AC21.1); pedeFocoBusca pede o foco do teclado
	// para o campo no próximo quadro (ver aplicaFocoJanela). Ambos sob e.mu.
	buscaAberta   bool
	pedeFocoBusca bool
	// campoFocado diz se o campo de busca tem o teclado. Gravado a cada quadro, sob e.mu. WHY separado de
	// buscaAberta: com o painel, a busca fica na tela com o foco na Página, e aí H, U, N e Cmd+C são do
	// Documento. Só o campo focado toma o teclado.
	campoFocado bool
	// buscaRealce diz se as ocorrências aparecem pintadas na Página. Sob e.mu. Esc no campo apaga o
	// realce e deixa a lista (AC21.2); buscar, navegar ou clicar numa linha acende de novo.
	buscaRealce bool
	// buscaLista e buscaBotoes são a rolagem e os cliques da lista de resultados (AC22.3). Só o laço de
	// quadros os toca, como painelLista. buscaUltimaAtual guarda a atual do quadro anterior, para a
	// lista só rolar sozinha quando a atual muda (AC22.4) e não brigar com a rolagem da pessoa.
	buscaLista       widget.List
	buscaBotoes      []widget.Clickable
	buscaUltimaAtual int
	// campoBusca é o campo de texto do topo. Só o laço de quadros o toca (Update e Layout), pelo mesmo
	// motivo de painelLista: widget.Editor não é seguro fora da goroutine do Gio.
	campoBusca widget.Editor
	// botoesBusca são Anterior e Próxima ao lado do campo (AC15.1); só o laço de quadros os toca.
	botoesBusca botoesBusca
	// nav é a pilha de voltar e avançar (Cmd+[ e Cmd+]). Sob e.mu; zerada ao abrir outro Documento,
	// porque uma posição de outro arquivo não pode ser restaurada no atual.
	nav domain.NavStack
	// leitura guarda a posição de leitura por documento (AC9.7). Nil se o caminho de estado não
	// resolveu; a janela então abre na Página 1 e não grava. Imutável depois de run.
	leitura *readstate.Store
	// imprimindo impede dois Cmd+P sobre o mesmo documento enquanto o primeiro ainda pergunta ou salva.
	imprimindo atomic.Bool
	// temDocumento fica true quando o primeiro documento abre. Atômico porque o menu pergunta da
	// main thread do AppKit (Callbacks.Habilitada), que não pode esperar e.mu.
	temDocumento atomic.Bool
	// temSelecao, podeDesfazer e podeRefazer alimentam a regra de habilitação (acaoHabilitadaEm).
	// Escritos por sincronizaAcoesLocked, sob e.mu, sempre que a Seleção ou a pilha mudam. Lidos
	// pelo AppKit fora de e.mu, pelo mesmo motivo de temDocumento.
	temSelecao   atomic.Bool
	temAnotSel   atomic.Bool
	podeDesfazer atomic.Bool
	podeRefazer  atomic.Bool
	// ferramenta guarda a ferramenta ativa do editor (edicao.Ferramenta) para a barra destacar o botão
	// dela. WHY atômico: a barra lê o estado das ações uma vez por quadro, fora de e.mu, e esta flag
	// entra no mesmo retrato. Zero = sem documento, nenhum botão destacado.
	ferramenta atomic.Int32
	// impressora entrega o job ao painel nativo (AC8.7). Fixa em run; o teste troca por um fake.
	impressora Impressora
	// escuro e reduzMovimento guardam a aparência do sistema (AC9.2, AC9.6). Escritos pela goroutine
	// observaAparencia e lidos no quadro; atômicos porque essa goroutine não pega e.mu.
	escuro         atomic.Bool
	reduzMovimento atomic.Bool
	// carregando é o instante em que cada página pendente foi pedida pela primeira vez. Só o laço de
	// quadros toca (desenhaPaginas), então não precisa de e.mu. Entrada some quando a página chega.
	carregando map[render.Chave]time.Time
}

// Main abre a janela e devolve quando o app termina. Bloqueia na thread principal, que o
// macOS exige para a janela; o laço de eventos roda numa goroutine.
func Main() int {
	go func() {
		if err := run(); err != nil {
			log.Printf("janela: %v", err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	// WHY Events e não Main: o Gio entrega o "Abrir com" como URLEvent por este iterador global
	// (app/app.go:162-169, os_macos.m:431-435). Main não tem yield, então o evento seria
	// descartado em silêncio. Events substitui Main e também roda osMain; nunca retorna.
	app.Events(eventosGlobais)
	return 0
}

// eventosGlobais recebe os eventos que não são de janela. Hoje só o "Abrir com" do Finder
// (URLEvent com file://). Roda na thread do AppKit: devolve rápido, a abertura fica na fila.
func eventosGlobais(evt event.Event) bool {
	if u, ok := evt.(app.URLEvent); ok && u.URL != nil && u.URL.Scheme == "file" {
		macbridge.RecebeArquivo(u.URL.Path)
	}
	return true
}

func run() error {
	w := new(app.Window)
	w.Option(app.Title("OpenLitePDF"), app.Size(unit.Dp(1000), unit.Dp(800)))
	km, err := domain.NewKeymap(domain.DefaultKeymap())
	if err != nil {
		return err
	}
	e := &estado{w: w, th: material.NewTheme(), exp: explorer.NewExplorer(w), km: km, leitura: abreLeituraDoDisco(), impressora: macbridge.Imprime, carregando: map[render.Chave]time.Time{}, barra: novaBarra()}
	// WHY goroutine aqui e não no layout: a leitura do sistema pode levar um instante; no quadro
	// ela atrasaria a tela, e a trava do laço de quadros não pode esperar o sistema.
	// WHY Store(true) aqui e não no literal: atomic.Bool tem zero value false, e o painel sumiria
	// na primeira abertura. AC18.3 pede que o painel apareça ao abrir.
	e.painelVisivel.Store(true)
	go e.observaAparencia()
	// WHY SingleLine e Submit: a busca é uma linha só, e Enter tem de virar SubmitEvent para disparar
	// a busca em vez de quebrar linha dentro do campo.
	e.campoBusca.SingleLine = true
	e.campoBusca.Submit = true
	// WHY o aviso é Invalidate: o render acontece fora do frame; sem pedir novo frame a
	// página pronta só apareceria no próximo movimento do mouse.
	e.rend = render.Novo(pagecache.New[*image.RGBA](pagecache.DefaultBudget), w.Invalidate)

	var ops op.Ops
	for {
		evt := w.Event()
		// WHY ListenEvents: o diálogo do explorer casa a resposta do picker olhando cada
		// evento da janela; sem repassar todos, a escolha do arquivo nunca chega.
		e.exp.ListenEvents(evt)
		e.trataViewEvent(evt)
		switch ev := evt.(type) {
		case app.DestroyEvent:
			e.rend.Fecha()
			return ev.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, ev)
			e.layout(gtx, ev.Source)
			ev.Frame(gtx.Ops)
		}
	}
}

// layout desenha um frame. A ordem importa: a viewport vai antes da rolagem, para o limite
// de rolagem já saber a altura real da janela.
func (e *estado) layout(gtx layout.Context, src input.Source) layout.Dimensions {
	ppd := float64(gtx.Dp(unit.Dp(1)))
	if ppd <= 0 {
		ppd = ppdPadrao
	}
	// FOCO: sem a tag registrada e pedida como foco, Cmd+ e setas não chegam à janela. A tag da janela
	// fica sem clip e cobre o teclado; ponteiro tem tag própria, abaixo (e.pagina).
	event.Op(gtx.Ops, &e.raiz)

	// WHY a paleta sai do cache atômico e não de uma leitura do sistema: o quadro não pode bloquear
	// no sistema. O fundo é pintado antes de tudo, e o tema do Gio recebe as mesmas cores para o
	// texto dos rótulos e botões ficarem legíveis nos dois modos.
	pal := paletaPara(e.escuro.Load())
	paint.Fill(gtx.Ops, pal.Fundo)
	e.th.Palette = material.Palette{Fg: pal.Texto, Bg: pal.Painel, ContrastBg: pal.Texto, ContrastFg: pal.Painel}

	e.mu.Lock()
	// WHY ler o estado da busca antes da trava principal: o foco é decidido já, neste quadro, e o
	// pedido de foco é consumido aqui para não se repetir a cada quadro.
	campoAberto := e.buscaAberta
	pedeFoco := e.pedeFocoBusca
	e.pedeFocoBusca = false
	m := e.modelo
	erro := e.erro
	// WHY copiar sob a trava: o desenho roda sem ela, e um arrasto ou um Cmd+S pode trocar a
	// seleção no meio do quadro. e.painel é trocado inteiro a cada leitura, nunca alterado no lugar,
	// então guardar o slice aqui basta.
	marcas := e.marcasLocked()
	linhas := e.painel
	// WHY o texto pendente sai aqui e não em leCopia: o clipboard do Gio só recebe o comando
	// dentro do quadro, e src.Execute não pode correr com a trava presa.
	copia := e.copiaPendente
	e.copiaPendente = ""
	e.mu.Unlock()
	if copia != "" {
		src.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(copia))})
	}
	e.aplicaFocoJanela(src, campoAberto, pedeFoco)
	// WHY depois de aplicaFocoJanela: o foco pedido neste quadro já vale na leitura. Gravado sob e.mu
	// porque Cmd+C e Cmd+Shift+C chegam pelo menu, fora do quadro, e leem este valor.
	campoFocado := campoAberto && src.Focused(&e.campoBusca)
	e.mu.Lock()
	e.campoFocado = campoFocado
	e.mu.Unlock()

	// WHY a faixa é medida antes da Página: a altura dela desconta o viewport, o clique e a rolagem.
	// Medir depois obrigaria a Página a desenhar com a altura errada. A faixa vai gravada numa macro e
	// só entra no quadro no Flex, abaixo; o desenho é o mesmo, só muda a hora em que sai.
	macro := op.Record(gtx.Ops)
	dimsBarra := e.barraLayout(gtx, m)
	faixa := macro.Stop()
	alturaBarra := dimsBarra.Size.Y

	// WHY clip só nesta tag: os ponteiros da Página valem abaixo da faixa. A tag da janela (e.raiz) é
	// só para teclado. O clip é removido logo depois; se ficasse aberto, a faixa também sairia dele e
	// os próprios botões deixariam de receber clique.
	recortePagina := clip.Rect(image.Rect(0, alturaBarra, gtx.Constraints.Max.X, gtx.Constraints.Max.Y)).Push(gtx.Ops)
	event.Op(gtx.Ops, &e.pagina)
	recortePagina.Pop()

	if m != nil {
		// WHY altura da área da Página e não da janela: com a faixa no topo, a Página ocupa a janela
		// menos a faixa. Com a altura da janela, a última Página ficaria escondida embaixo da faixa.
		m.DefineViewport(float64(gtx.Constraints.Max.Y-alturaBarra) / ppd)
		// WHY Foco pelo campo: com o campo aberto, H/U/N viram texto; se o foco voltar à janela por
		// engano, o keymap ainda recusa as teclas de documento (AC9.3).
		e.tratarTeclas(src, busca.Foco(campoFocado))
		e.tratarRolagem(src, ppd)
		// WHY a largura do painel de busca: o ponteiro vem em coordenadas da janela, mas a Página começa à
		// direita do painel. Sem o desconto, a marcação saía deslocada 280 dp para a direita.
		e.tratarPonteiro(src, ppd, float32(alturaBarra), float32(larguraColunaBusca(gtx, campoAberto)))
	}

	// WHY Flex vertical: a faixa fica no topo e a Página ocupa o resto. A faixa aparece também sem
	// Documento, para Abrir, Salvar e Fechar continuarem visíveis.
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			faixa.Add(gtx.Ops)
			return dimsBarra
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if m == nil {
				return e.telaSemDocumento(gtx, erro)
			}
			return e.desenhaAreaPagina(gtx, m, ppd, marcas, campoAberto, src, linhas)
		}),
	)
}

// desenhaAreaPagina é a área abaixo da faixa: o painel de busca à esquerda, a Página no meio e o
// painel de anotações à direita. WHY Flex: os painéis são colunas de largura fixa e a Página ocupa o
// resto (AC21.5). A largura que o clique usa para centralizar é a da coluna da Página, não a da janela.
// buscaVisivel é o painel de busca; vem do quadro, lido sob e.mu junto com o resto.
func (e *estado) desenhaAreaPagina(gtx layout.Context, m *viewer.Modelo, ppd float64, marcas marcasTela, buscaVisivel bool, src input.Source, linhas []domain.PanelRow) layout.Dimensions {
	// WHY lido uma vez por quadro: o botão pode trocar o valor a qualquer momento, e o quadro inteiro
	// precisa usar o mesmo valor para o Flex e para o painel não desenharem com visões diferentes.
	visivel := e.painelVisivel.Load()
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		// WHY a busca é o primeiro filho: o Flex põe os filhos da esquerda para a direita (AC21.1).
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return e.colunaBusca(gtx, buscaVisivel, src)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			e.mu.Lock()
			e.larguraDp = float64(gtx.Constraints.Max.X) / ppd
			e.mu.Unlock()
			return recortaArea(gtx, func(gtx layout.Context) layout.Dimensions {
				return e.desenhaPaginas(gtx, m, ppd, marcas)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return e.colunaPainel(gtx, visivel, linhas)
		}),
	)
}

// recortaArea desenha w com um recorte do tamanho da área. WHY: a Página rolada começa acima da área
// (y negativo), e sem recorte ela era pintada por cima da barra de ferramentas, cobrindo os botões
// (achado no teste da T404). HOW: o clip.Rect vale para tudo o que w desenha, inclusive as áreas de
// clique, então o que passa da borda nem aparece nem recebe clique.
func recortaArea(gtx layout.Context, w layout.Widget) layout.Dimensions {
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	return w(gtx)
}

// colunaPainel desenha a coluna do painel, ou nada quando ele está escondido. WHY Dimensions vazio e
// não desenhar com largura zero: o Flexed da Página recebe o espaço que sobra, e com o painel
// escondido esse espaço é a janela inteira (AC18.2). Método próprio para o teste medir a coluna
// que o layout de fato usa.
func (e *estado) colunaPainel(gtx layout.Context, visivel bool, linhas []domain.PanelRow) layout.Dimensions {
	if !visivel {
		return layout.Dimensions{}
	}
	return e.desenhaPainel(gtx, linhas)
}

// desenhaPaginas põe cada página visível na posição que o modelo calculou. Páginas sem
// imagem no cache recebem um retângulo cinza; o render chega depois e invalida a janela.
func (e *estado) desenhaPaginas(gtx layout.Context, m *viewer.Modelo, ppd float64, marcas marcasTela) layout.Dimensions {
	pal := paletaPara(e.escuro.Load())
	visiveis := m.Visiveis()
	vivas := make(map[render.Chave]bool, len(visiveis))
	for _, n := range visiveis {
		vivas[render.Chave{Page: n, ScaleMilli: int(m.EscalaRender(n, ppd) * 1000)}] = true
	}
	// WHY antes de Imagem: se a lista de exclusões mudou, o cache velho ainda tem a marca pintada, e
	// Esconde o limpa para a Imagem abaixo já pedir o render novo neste quadro.
	e.rend.Esconde(marcas.esconder)
	// Cancela renders de páginas que saíram da tela, para o motor não gastar tempo com elas.
	e.rend.Mantem(vivas)

	for _, n := range visiveis {
		escala := m.EscalaRender(n, ppd)
		wPx := gtx.Dp(unit.Dp(m.Largura(n)))
		hPx := gtx.Dp(unit.Dp(m.Altura(n)))
		x := (gtx.Constraints.Max.X - wPx) / 2
		if x < 0 {
			x = 0
		}
		y := gtx.Dp(unit.Dp(m.Deslocamento(n)))

		off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		pagina := clip.Rect(image.Rect(0, 0, wPx, hPx)).Push(gtx.Ops)
		chave := render.Chave{Page: n, ScaleMilli: int(escala * 1000)}
		img, ok := e.rend.Imagem(n, escala)
		// WHY Falhou só sem imagem: página pronta nunca falha, e consultar antes seria trabalho à toa.
		falhou := !ok && e.rend.Falhou(n, escala)
		atualizaCarregando(e.carregando, chave, ok, falhou)
		// WHY a espera só com render pendente: página pronta ou com falha não tem o que esperar, e
		// gravar início para elas deixaria a chave no mapa.
		mostra := !ok && !falhou && e.esperaCarregando(gtx, chave)
		switch estadoPagina(ok, falhou, mostra) {
		case estadoImagem:
			// IMAGEM: PaintOp preenche o clip com a imagem; a página ocupa o clip inteiro.
			// WHY sem tinta: a imagem é o pixel do PDF e não muda com o tema (AC9.6).
			paint.NewImageOp(img).Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
		case estadoCarregando:
			// WHY pintar o fundo antes do indicador: o PaintOp usa a última cor definida. Se o
			// indicador viesse antes, a página inteira sairia na cor do indicador.
			paint.ColorOp{Color: pal.Pagina}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			e.desenhaCarregando(gtx, wPx, hPx, pal)
		case estadoFalhou:
			// WHY aviso e não indicador: a falha não volta, e um spinner diria que a página ainda chega.
			paint.ColorOp{Color: pal.Pagina}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			e.desenhaAvisoFalha(gtx, wPx, hPx, pal)
		default:
			paint.ColorOp{Color: pal.Pagina}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
		}
		// WHY depois da imagem: seleção e marcas ficam por cima do render, sem entrar no cache.
		for _, f := range edicao.FormasDaPagina(marcas.infos, n, marcas.pendentes, marcas.selPagina, marcas.selecao, m.Zoom()) {
			// WHY realce à parte: ele multiplica o pixel da página (texto continua preto); as outras
			// formas (seleção, sublinhado) são camadas por cima e não mudam.
			if f.Estilo == edicao.EstiloRealce {
				var pix *image.RGBA
				if ok {
					pix = img
				}
				pintaRealce(gtx, pix, wPx, f)
				continue
			}
			preencheForma(gtx, f)
		}
		// WHY depois da seleção: o realce da busca fica por cima do texto, mas a seleção que o usuário
		// acabou de fazer continua visível dentro dele.
		for _, f := range formasBuscaDaPagina(marcas, n, m.Zoom()) {
			preencheForma(gtx, f)
		}
		// WHY contorno por cima de tudo: a Anotação escolhida tem de se achar na página mesmo sob o
		// realce dela (AC19.2). Só a página da seleção desenha.
		if marcas.sel != nil && marcas.sel.pagina == n && n <= len(marcas.infos) {
			for _, q := range marcas.sel.quads {
				preencheContorno(gtx, edicao.RetanguloTela(marcas.infos[n-1], q, m.Zoom()))
			}
		}
		pagina.Pop()
		off.Pop()
	}
	// AC12.1: agenda as vizinhas da última visível. WHY depois do laço: as visíveis já entraram na
	// fila de prioridade, e a vizinha só roda quando ela esvazia, então a ordem aqui é só cosmética.
	// WHY a última e não a primeira: a rolagem costuma seguir para baixo, e a página seguinte é a
	// que falta primeiro. PreparaVizinha deduplica, então repetir a cada quadro não gasta render.
	if len(visiveis) > 0 {
		for _, v := range render.Vizinhas(visiveis[len(visiveis)-1], m.Total()) {
			e.rend.PreparaVizinha(v, m.EscalaRender(v, ppd))
		}
	}
	// Páginas que saíram da tela perdem o início gravado: se voltarem, a espera recomeça do zero.
	for k := range e.carregando {
		if !vivas[k] {
			delete(e.carregando, k)
		}
	}
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

// esperaCarregando diz se o indicador já deve aparecer para a página pendente (AC9.2). Antes do
// limiar pede um quadro exatamente no instante do limiar, para o indicador aparecer mesmo sem
// nenhum evento do usuário.
// WHY gravar o início no primeiro quadro em que a página falta: é a única medida que o laço tem do
// tempo de render; o motor não expõe o instante em que o pedido começou.
func (e *estado) esperaCarregando(gtx layout.Context, chave render.Chave) bool {
	inicio, ja := e.carregando[chave]
	if !ja {
		inicio = gtx.Now
		e.carregando[chave] = inicio
	}
	if !deveMostrarCarregando(inicio, gtx.Now, true) {
		gtx.Execute(op.InvalidateCmd{At: instanteDoLimiar(inicio)})
		return false
	}
	return true
}

// desenhaCarregando desenha a caixa do indicador no centro da página. Só é chamada depois de
// esperaCarregando dizer que o limiar passou.
func (e *estado) desenhaCarregando(gtx layout.Context, wPx, hPx int, pal paleta) {
	const lado = 24
	x := (wPx - lado) / 2
	y := (hPx - lado) / 2
	recorte := clip.Rect(image.Rect(x, y, x+lado, y+lado)).Push(gtx.Ops)
	paint.ColorOp{Color: pal.Carregando}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	recorte.Pop()
}

// tratarTeclas traduz cada tecla pelo keymap do domínio e aplica a ação. Ação de abrir
// vai para o diálogo; o resto é da tela. A tecla que o keymap não conhece segue sem efeito.
func (e *estado) tratarTeclas(src input.Source, foco domain.Focus) {
	for {
		// WHY o FocusFilter: o Gio só mantém o foco numa tag que se declara focável. Sem ele, o
		// roteador tira o foco da janela a cada quadro, o filtro abaixo nunca casa e toda tecla sem
		// Cmd some (Backspace, setas, H, U, Esc). O FocusEvent que ele traz é ignorado pelo laço.
		//
		// WHY Optional com todos os modificadores: o Gio só entrega a tecla se cada modificador apertado
		// estiver em Required ou Optional. Sem isto, Cmd+Up, Cmd+Down e qualquer atalho com Cmd que não
		// está no menu nativo nunca chegavam; quem decide se a combinação vale é o keymap, não o filtro.
		// Atalho que está no menu não dispara duas vezes: o AppKit consome o keyEquivalent antes de a
		// tecla chegar à view do Gio.
		ev, ok := src.Event(key.FocusFilter{Target: &e.raiz}, key.Filter{Focus: &e.raiz, Optional: todosMods})
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		act, ok := e.km.Resolve(domain.Key{Mods: modsDe(ke.Modifiers), Name: nomeDoDominio(ke.Name)}, foco)
		if !ok {
			continue
		}
		// WHY dispara: em produção é o próprio aplicaAcao; no teste do roteador ele anota a ação.
		e.dispara(act)
	}
}

// aplicaAcao é o ponto único das ações: teclado e menu nativo passam por aqui, então Cmd+O
// abre o diálogo igual em qualquer caminho. Ação ainda sem implementação na tela (salvar,
// imprimir, buscar) cai no Aplica, que a ignora, e a janela só repinta.
// dispara leva a ação ao aplicaAcao. WHY um campo de troca: o teste do clique da barra (e do menu)
// precisa saber qual ação saiu sem abrir diálogo nem mexer no modelo; em produção o campo é nil e a
// ação vai direto ao aplicaAcao.
func (e *estado) dispara(act domain.Action) {
	if e.disparaTeste != nil {
		e.disparaTeste(act)
		return
	}
	e.aplicaAcao(act)
}

func (e *estado) aplicaAcao(act domain.Action) {
	if act == domain.ActOpen {
		go e.abrirPeloDialogo()
		return
	}
	if act == domain.ActSave {
		go e.salvaPendentes()
		return
	}
	// WHY Cmd+W cai no mesmo caminho do botão vermelho: fechar com pendência pergunta nos dois casos,
	// e o alerta roda numa goroutine para não travar o laço de quadros.
	if act == domain.ActClose {
		go e.tentaFechar()
		return
	}
	// WHY a busca vem antes da edição: Cmd+F, Cmd+G, Cmd+Shift+G e Esc com a busca na tela são de
	// navegação; a seleção só recebe o Esc quando a busca não está aberta.
	if act == domain.ActFind {
		e.mu.Lock()
		fecha := cmdFFecha(e.buscaAberta, e.campoFocado)
		e.mu.Unlock()
		if fecha {
			e.fechaBusca()
		} else {
			e.abreBusca()
		}
		return
	}
	if act == domain.ActNextMatch || act == domain.ActPrevMatch {
		e.navegaBusca(act == domain.ActNextMatch)
		return
	}
	// WHY antes da busca: Escape é "Selecionar" (AC19.1), e a seleção de Anotação sai com ele mesmo
	// quando a busca está aberta.
	if act == domain.ActCancelSelection {
		e.limpaSelecaoAnotacao()
	}
	// WHY antes da edição: Delete é da Anotação escolhida, e o editor recusa a exclusão enquanto grava.
	if act == domain.ActDeleteAnnot {
		e.excluiAnotacaoSelecionada()
		return
	}
	// WHY Esc na Página apaga o realce e segue: com o painel, a busca fica na tela (AC21.2), então o
	// Esc não fecha mais nada e também volta à ferramenta Selecionar, como sem busca.
	if act == domain.ActCancelSelection {
		e.apagaRealceBusca()
	}
	// WHY go: Cmd+P pode esperar a pergunta de salvar e o save; o laço de quadros não espera nada disso.
	// Antes da edição porque imprimir não é anotação e não mexe na pilha de desfazer.
	if act == domain.ActPrint {
		go e.tentaImprimir()
		return
	}
	// WHY antes da edição: Cmd+[ e Cmd+] são de navegação e não passam pelo editor de anotações.
	if act == domain.ActBack || act == domain.ActForward {
		e.mu.Lock()
		e.voltaOuAvancaLocked(act == domain.ActBack)
		e.mu.Unlock()
		e.w.Invalidate()
		return
	}
	// WHY antes da edição: Cmd+C é da Seleção do Documento. Com o campo de busca na tela, o
	// keymap já não resolve ActCopy (DocumentOnly) e o widget.Editor copia o próprio texto.
	if act == domain.ActCopy {
		e.copiaSelecao()
		return
	}
	// WHY mesmo caminho do Cmd+C: a citação lê a Seleção no motor, então também sai do laço de teclas
	// e não segura e.mu enquanto espera a fila do render (AC10.6).
	if act == domain.ActCopyCitation {
		e.copiaCitacaoSelecao()
		return
	}
	// WHY go: o diálogo de salvar é modal e espera a pessoa escolher; o laço de quadros não pode esperar
	// isso, e o fluxo sai de e.mu antes de pedir o caminho (AC11.7).
	if act == domain.ActExportAnnots {
		go e.exportaAnotacoes()
		return
	}
	// WHY antes da edição e sem e.mu: mostrar o painel é só layout. O valor é atômico, então alternar não
	// precisa da trava que o modelo usa (trava_test.go). Invalidate acorda o quadro para a mudança aparecer.
	// WHY o mesmo caminho do botão (AC23.2): atalho, menu e barra chegam aqui por dispara, então os três
	// alternam igual. Fechar limpa a busca (fechaBusca); abrir põe o foco no campo (abreBusca).
	if act == domain.ActToggleSearchPanel {
		e.mu.Lock()
		fecha := buscaAlternaFecha(e.buscaAberta)
		e.mu.Unlock()
		if fecha {
			e.fechaBusca()
		} else {
			e.abreBusca()
		}
		return
	}
	if act == domain.ActTogglePanel {
		alternaPainel(&e.painelVisivel)
		e.w.Invalidate()
		return
	}
	e.mu.Lock()
	// WHY a edição vem antes da tela: H, U, N, Escape, Cmd+Z e Cmd+Shift+Z são de edição quando há
	// documento; o zoom e a rolagem continuam com o modelo.
	if e.anota != nil && e.anota.aplicaEdicao(act) {
		e.sincronizaEditadoLocked()
	} else if e.modelo != nil {
		e.modelo.Aplica(act)
	}
	e.mu.Unlock()
	// WHY relê o painel após Desfaz e Refaz: uma exclusão desfeita (AC19.4) volta à lista, e uma refeita
	// sai dela. Fora da trava, porque atualizaPainel a pega por conta própria.
	if act == domain.ActUndo || act == domain.ActRedo {
		go e.atualizaPainel()
	}
	e.w.Invalidate()
}

// callbacksMac liga a ponte do macOS à janela. O drop entra pela mesma abertura do Cmd+O
// (abreCaminho), numa goroutine: o AppKit não pode esperar o motor abrir o PDF.
func (e *estado) callbacksMac() macbridge.Callbacks {
	return macbridge.Callbacks{
		OnOpenFile: func(caminho string) { go e.abreCaminho(caminho) },
		// WHY go: o AppKit chama o item de menu (e o atalho que ele tem, como Cmd+-) na main thread.
		// aplicaAcao termina com e.w.Invalidate, que na main thread entra no laço de eventos do Gio e
		// espera o mutex da janela, que o quadro em andamento segura: o app travava. Numa goroutine,
		// o Invalidate só acorda o laço, como no caminho do teclado.
		OnAction: func(a domain.Action) { go e.dispara(a) },
		// WHY go, pelo mesmo motivo de OnAction. A ordem entre goroutines não importa: cada passo multiplica
		// o zoom, e a multiplicação dá o mesmo resultado em qualquer ordem (a não ser no limite do zoom).
		OnPinca: func(v float64) { go e.aplicaPinca(v) },
		// WHY go: o clique do botão chega na main thread do AppKit, que não pode esperar a pergunta.
		OnFechar: func() { go e.tentaFechar() },
		OnSair:   func() { go e.tentaSair() },
		Habilitada: func(a domain.Action) bool {
			return acaoHabilitadaEm(a, e.estadoAcoesAtomico())
		},
	}
}

// estadoAcoesAtomico lê as quatro flags sem e.mu. WHY sem trava: o Habilitada roda na main thread do
// AppKit, que não pode esperar a trava (ver trava_test.go). As flags podem estar um passo atrás da
// última mudança; o efeito é um botão aceso por um quadro a mais, nunca um clique que age sem estado.
func (e *estado) estadoAcoesAtomico() estadoAcoes {
	return estadoAcoes{
		temDocumento: e.temDocumento.Load(),
		temSelecao:   e.temSelecao.Load(),
		temAnotSel:   e.temAnotSel.Load(),
		podeDesfazer: e.podeDesfazer.Load(),
		podeRefazer:  e.podeRefazer.Load(),
		ferramenta:   edicao.Ferramenta(e.ferramenta.Load()),
	}
}

// sincronizaAcoesLocked grava as flags de habilitação a partir do estado real. Chamada com e.mu
// travado, em todo ponto que muda a Seleção (selecao) ou a pilha de anotações (o editor). WHY uma
// função só e não quatro Stores espalhados: esquecer um deles deixa o botão mentindo, e este é o
// único ponto que o teste de atômicos precisa cobrir.
// WHY chamar o editor aqui: PodeDesfazer e PodeRefazer só leem a pilha, não bloqueiam; a regra de
// trava do trava_test.go não se aplica a leituras em memória.
func (e *estado) sincronizaAcoesLocked() {
	e.temSelecao.Store(len(e.selecao) > 0)
	e.temAnotSel.Store(e.anotSel != nil)
	if e.anota == nil {
		e.podeDesfazer.Store(false)
		e.podeRefazer.Store(false)
		e.ferramenta.Store(0)
		return
	}
	// WHY aqui: trocar de ferramenta passa por aplicaEdicao, que termina em sincronizaEditadoLocked e
	// portanto nesta função. Um ponto só de escrita, como as outras flags.
	e.ferramenta.Store(int32(e.anota.ed.Ferramenta()))
	e.podeDesfazer.Store(e.anota.ed.PodeDesfazer())
	e.podeRefazer.Store(e.anota.ed.PodeRefazer())
}

// trataViewEvent guarda o handle da NSView quando o Gio a entrega. WHY aqui e não no layout:
// a ViewEvent chega uma vez por mudança de janela, e a marca de não salvo precisa da view
// desde o primeiro momento, antes de qualquer frame.
func (e *estado) trataViewEvent(evt event.Event) {
	vv, ok := evt.(app.ViewEvent)
	if !ok {
		return
	}
	if v := macbridge.TrataViewEvent(vv, e.callbacksMac()); v != 0 {
		e.mu.Lock()
		e.view = v
		e.mu.Unlock()
	}
}

// defineEditado repassa o estado de não salvo à janela do macOS. Sem view (fora do macOS),
// não faz nada. Quem chama é o caminho de edição, que a T052 traz.
func (e *estado) defineEditado(editado bool) {
	e.mu.Lock()
	v := e.view
	e.mu.Unlock()
	macbridge.SetEdited(v, editado)
}

// tratarRolagem converte a roda e o trackpad em deslocamento de dp. O filtro aceita
// qualquer valor de rolagem vertical; sem a faixa explícita o Gio descarta o evento.
func (e *estado) tratarRolagem(src input.Source, ppd float64) {
	faixa := pointer.ScrollRange{Min: -1 << 30, Max: 1 << 30}
	for {
		// WHY Target da Página e não da janela: a rolagem sobre a faixa não pode rolar a Página (AC13.6).
		ev, ok := src.Event(pointer.Filter{Target: &e.pagina, Kinds: pointer.Scroll, ScrollY: faixa})
		if !ok {
			return
		}
		pe, ok := ev.(pointer.Event)
		if !ok || pe.Kind != pointer.Scroll {
			continue
		}
		e.mu.Lock()
		if e.modelo != nil {
			e.modelo.Rola(float64(pe.Scroll.Y) / ppd)
		}
		e.mu.Unlock()
		e.w.Invalidate()
	}
}

// telaSemDocumento mostra o convite do catálogo, ou o erro da última tentativa de abrir.
func (e *estado) telaSemDocumento(gtx layout.Context, erro string) layout.Dimensions {
	texto := Texto("tela_vazia")
	if erro != "" {
		texto = erro
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return material.Body1(e.th, texto).Layout(gtx)
	})
}

// abrirPeloDialogo pede o arquivo ao picker nativo e entrega o caminho à abertura. Cancelar
// o diálogo devolve erro do picker; não há nada a mostrar nesse caso, então só sai.
func (e *estado) abrirPeloDialogo() {
	rc, err := e.exp.ChooseFile("pdf")
	if err != nil {
		return
	}
	defer func() { _ = rc.Close() }()
	f, ok := rc.(*os.File)
	if !ok {
		e.defineErro(fmt.Errorf("o diálogo não devolveu um arquivo do disco"))
		return
	}
	e.abreCaminho(f.Name())
}

// abreCaminho abre o PDF no motor de produção e monta o modelo. Tudo que toca o motor roda
// dentro de Faz, no dono, para a abertura não correr em paralelo com um render.
func (e *estado) abreCaminho(caminho string) {
	// WHY antes do motor: a pergunta é da pessoa, e se ela cancela não vale abrir o outro PDF.
	if !e.confirmaTroca() {
		return
	}
	// WHY antes do motor: o documento que sai ainda está aberto aqui, então a posição dele é a atual.
	e.guardaPosicao()
	// WHY fora do Abre: a leitura do disco não pode rodar dentro do dono do motor nem com e.mu preso.
	pos, temPos := e.lePosicaoDoDocumento(caminho)
	err := e.rend.Abre(func() (engine.Engine, error) {
		eng, err := cli.OpenDocument(context.Background(), caminho)
		if err != nil {
			return nil, err
		}
		infos, err := lePaginas(eng)
		if err != nil {
			_ = eng.Close()
			return nil, err
		}
		// WHY antes da trava: montaAnotacao lê o arquivo (SHA) e não toca o motor; se falhar, o
		// documento não abre, para o usuário não editar um PDF sem poder gravar.
		a, err := montaAnotacao(caminho, infos)
		if err != nil {
			_ = eng.Close()
			return nil, err
		}
		e.mu.Lock()
		e.modelo = viewer.Novo(infos)
		e.temDocumento.Store(true)
		// WHY antes de liberar a trava: a posição guardada entra junto com o modelo novo, para o
		// primeiro quadro já mostrar a página certa e não a Página 1 seguida de um pulo.
		if temPos {
			e.modelo.AplicaPosicao(pos)
		}
		e.nav = domain.NavStack{}
		e.anota = a
		e.erro = ""
		e.selecao = nil
		e.sincronizaAcoesLocked()
		// WHY sobe aqui e não fora: a geração é da abertura que trocou o documento; a leitura do
		// painel de antes da troca não pode entrar depois dela.
		e.geracao++
		e.mu.Unlock()
		return eng, nil
	})
	if err != nil {
		e.defineErro(err)
	}
	// WHY false aqui: um documento recém-aberto não tem nada não salvo; zera a marca de uma
	// janela que já tinha outro PDF. Sem essa chamada o caminho de SetEdited nunca rodaria.
	if err == nil {
		e.defineEditado(false)
		// WHY go: o painel relê o arquivo pelo motor, que é lento; o laço de quadros não pode esperar.
		go e.atualizaPainel()
	}
	e.w.Invalidate()
}

// lePaginas lê o PageInfo de todas as páginas. Roda dentro de Abre, no dono do motor.
func lePaginas(eng engine.Engine) ([]engine.PageInfo, error) {
	n, err := eng.PageCount()
	if err != nil {
		return nil, err
	}
	infos := make([]engine.PageInfo, n)
	for i := 1; i <= n; i++ {
		if infos[i-1], err = eng.PageInfo(i); err != nil {
			return nil, err
		}
	}
	return infos, nil
}

func (e *estado) defineErro(err error) {
	e.mu.Lock()
	e.erro = textoErro(err)
	e.mu.Unlock()
	e.w.Invalidate()
}

// textoErro monta o texto de erro com causa e próximo passo. Erro sem causa ou sem próximo
// passo cai nos textos padrão do catálogo, para a pessoa nunca ver uma falha sem saída.
func textoErro(err error) string {
	var ue domain.UserError
	if errors.As(err, &ue) && ue.Cause != "" && ue.Next != "" {
		// WHY sanitizar aqui: a causa leva caminho de arquivo, e um nome com U+202E ou quebra
		// de linha mudaria a ordem visual ou criaria linhas extras no NSAlert (F-17). Cada
		// parte passa pelo SingleLine antes de juntar, para o espaço do meio não se perder.
		return limitaErro(domain.Sanitize(ue.Cause, domain.SingleLine) + " " + domain.Sanitize(ue.Next, domain.SingleLine))
	}
	return limitaErro(Texto("erro_causa_padrao") + " " + Texto("erro_proximo_passo"))
}

// limiteTextoErro é o teto de runes da mensagem de erro. WHY teto: caminho de arquivo longo
// empurra o próximo passo para fora da janela do alerta; 300 cabe no NSAlert sem cortar a
// frase de ação.
const limiteTextoErro = 300

// limitaErro corta a mensagem em limiteTextoErro runes, terminando em reticências. WHY
// runes e não bytes: cortar no meio de um caractere UTF-8 deixaria byte inválido na tela.
func limitaErro(s string) string {
	rs := []rune(s)
	if len(rs) <= limiteTextoErro {
		return s
	}
	return string(rs[:limiteTextoErro-1]) + "…"
}

// Texto devolve o texto do catálogo para o ID. ID desconhecido devolve o próprio ID: é
// visível na tela, então um erro de catálogo aparece em vez de sumir.
func Texto(id string) string {
	for _, u := range domain.UITexts {
		if u.ID == id {
			return u.Text
		}
	}
	return id
}

// modsDe converte os modificadores do Gio para o bitmask do domínio. Só os quatro que o
// keymap usa; o resto do Gio não tem significado no app.
// nomesDoGio liga o nome-símbolo que o Gio dá às teclas especiais ao nome de palavra que o keymap do
// domínio usa. WHY traduzir aqui e não trocar os nomes do domínio: o domínio não conhece o Gio, e o
// menu nativo (macbridge) também lê "Right", "Escape" etc. para montar o keyEquivalent. Sem esta
// tabela, setas, Home, End, PageUp, PageDown e Escape chegavam como "→", "⇱", "⎋" e o keymap não
// achava ação nenhuma.
// todosMods são os modificadores que o filtro da janela deixa passar (ver tratarTeclas).
const todosMods = key.ModCtrl | key.ModCommand | key.ModShift | key.ModAlt | key.ModSuper

var nomesDoGio = map[key.Name]string{
	key.NameLeftArrow:  "Left",
	key.NameRightArrow: "Right",
	key.NameUpArrow:    "Up",
	key.NameDownArrow:  "Down",
	key.NameHome:       "Home",
	key.NameEnd:        "End",
	key.NamePageUp:     "PageUp",
	key.NamePageDown:   "PageDown",
	key.NameEscape:     "Escape",
}

// nomeDoDominio devolve o nome que o keymap entende. Tecla fora da tabela (letra, "⌫", "⌦") passa
// como veio: o keymap já usa o nome do Gio para elas.
func nomeDoDominio(n key.Name) string {
	if d, ok := nomesDoGio[n]; ok {
		return d
	}
	return string(n)
}

func modsDe(m key.Modifiers) domain.Mod {
	var out domain.Mod
	if m.Contain(key.ModCommand) {
		out |= domain.ModCmd
	}
	if m.Contain(key.ModShift) {
		out |= domain.ModShift
	}
	if m.Contain(key.ModCtrl) {
		out |= domain.ModCtrl
	}
	if m.Contain(key.ModAlt) {
		out |= domain.ModAlt
	}
	return out
}

// corDaForma dá a cor de cada estilo. Realce e seleção são translúcidos para o texto aparecer por
// baixo; o sublinhado é sólido, porque uma linha de 1.5 dp translúcida some sobre a página.
func corDaForma(s edicao.Estilo) color.NRGBA {
	switch s {
	case edicao.EstiloRealce:
		return color.NRGBA{R: 0xff, G: 0xe0, B: 0x3d, A: 0x80}
	case edicao.EstiloSublinhado:
		return color.NRGBA{R: 0x1f, G: 0x5f, B: 0xd6, A: 0xff}
	// WHY verde e laranja: fogem do azul da seleção e do amarelo do highlight, para o olho não confundir.
	case edicao.EstiloBusca:
		return color.NRGBA{R: 0x4c, G: 0xc0, B: 0x5a, A: 0x66}
	case edicao.EstiloBuscaAtual:
		return color.NRGBA{R: 0xff, G: 0x8c, B: 0x00, A: 0x99}
	}
	return color.NRGBA{R: 0x3d, G: 0x8b, B: 0xff, A: 0x66}
}

// corDaFormaCor é a cor de uma forma, com a cor escolhida no realce. WHY só o realce: sublinhado,
// seleção e busca têm cor fixa (AC17.5). Realce com cor que não está na lista cai na cor fixa de antes,
// para a marca continuar visível em vez de sumir.
func corDaFormaCor(f edicao.Forma) color.NRGBA {
	if f.Estilo != edicao.EstiloRealce {
		return corDaForma(f.Estilo)
	}
	c, ok := f.Cor.RGB()
	if !ok {
		return corDaForma(f.Estilo)
	}
	// WHY alfa 0x80 como antes: o realce é translúcido para o texto aparecer por baixo, qualquer que
	// seja a cor. Só o matiz muda com a escolha.
	return color.NRGBA{R: uint8(c.R*255 + 0.5), G: uint8(c.G*255 + 0.5), B: uint8(c.B*255 + 0.5), A: 0x80}
}

// preencheForma pinta uma forma já em dp, convertida para px pelo gtx. WHY a conversão aqui e não
// na função pura: a densidade de tela (px por dp) só existe no contexto do Gio.
func preencheForma(gtx layout.Context, f edicao.Forma) {
	r := image.Rect(gtx.Dp(unit.Dp(f.R.X0)), gtx.Dp(unit.Dp(f.R.Y0)), gtx.Dp(unit.Dp(f.R.X1)), gtx.Dp(unit.Dp(f.R.Y1)))
	recorte := clip.Rect(r).Push(gtx.Ops)
	paint.ColorOp{Color: corDaFormaCor(f)}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	recorte.Pop()
}

// aplicaPinca aplica um passo da pinça do trackpad e pede um quadro novo.
func (e *estado) aplicaPinca(variacao float64) {
	e.mu.Lock()
	mudou := e.aplicaPincaLocked(variacao)
	e.mu.Unlock()
	if mudou {
		e.w.Invalidate()
	}
}

// aplicaPincaLocked multiplica o zoom pelo fator da pinça. Devolve falso quando não há o que fazer.
// HOW: variação 0.02 vira fator 1.02; DefineZoom limita o resultado e mantém a página no topo.
// WHY separada de aplicaPinca: o teste chama esta sem janela (e.w é nil no teste).
// WHY recusar variação <= -1, NaN e infinito: o fator seria zero, negativo ou inválido; o zoom não
// pode virar zero nem trocar de sinal por um evento estranho do sistema.
func (e *estado) aplicaPincaLocked(variacao float64) bool {
	if e.modelo == nil || math.IsNaN(variacao) || math.IsInf(variacao, 0) || variacao <= -1 || variacao == 0 {
		return false
	}
	e.modelo.DefineZoom(e.modelo.Zoom() * (1 + variacao))
	return true
}

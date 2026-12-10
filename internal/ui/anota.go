package ui

import (
	"context"
	"gioui.org/f32"
	"log"
	"strings"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"openlitepdf/internal/cli"
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/store"
	"openlitepdf/internal/ui/busca"
	"openlitepdf/internal/ui/edicao"
	"openlitepdf/internal/ui/gravacao"
	"openlitepdf/internal/ui/macbridge"
	"openlitepdf/internal/ui/viewer"
)

// anotacao junta o que a edição precisa de um documento aberto: as pendências, o gravador de
// produção e os dados das páginas. Só existe com documento aberto; antes da abertura é nil.
type anotacao struct {
	ed    *edicao.Editor
	grav  *gravacao.Adaptador
	infos []engine.PageInfo
}

// arrasto é o gesto em curso: a página onde o botão desceu e os dois pontos, em pt do PDF.
type arrasto struct {
	pagina  int
	de, ate domain.Point
}

// montaAnotacao prepara a edição de um PDF recém-aberto. O SHA é o do arquivo nesse instante: o
// store compara com o disco antes de cada gravação, então um SHA tirado depois da edição reprovaria
// o primeiro save com ErrDiskChanged.
func montaAnotacao(caminho string, infos []engine.PageInfo) (*anotacao, error) {
	saver, err := cli.ProductionSaver(false)
	if err != nil {
		return nil, err
	}
	sha, err := store.FileSHA256(caminho)
	if err != nil {
		return nil, err
	}
	return &anotacao{
		ed:    edicao.NovoEditor(),
		grav:  &gravacao.Adaptador{Saver: saver, Caminho: caminho, SHA: sha},
		infos: infos,
	}, nil
}

// ferramentaDeAcao traduz a ação do teclado ou do menu para a ferramenta de edição. Ok é falso
// para ação que não troca ferramenta, e a janela segue para a tela.
// WHY tabela pequena: H, U, N e Escape são atalhos do keymap; o mapa explícito deixa o teste
// fixar cada um e pegar uma troca de ferramenta.
func ferramentaDeAcao(act domain.Action) (edicao.Ferramenta, bool) {
	switch act {
	case domain.ActHighlight:
		return edicao.FerramentaHighlight, true
	case domain.ActUnderline:
		return edicao.FerramentaUnderline, true
	case domain.ActNote:
		return edicao.FerramentaNota, true
	case domain.ActCancelSelection:
		return edicao.FerramentaSelecao, true
	}
	return 0, false
}

// aplicaEdicao trata as ações de edição (ferramenta, desfazer e refazer). Devolve falso para ação
// que não é de edição. Quem chama trava e.mu e repassa a marca de não salvo quando sai true.
func (a *anotacao) aplicaEdicao(act domain.Action) bool {
	if f, ok := ferramentaDeAcao(act); ok {
		// WHY ignorar o erro: f sai da tabela acima, então é sempre uma ferramenta conhecida.
		_ = a.ed.DefineFerramenta(f)
		return true
	}
	switch act {
	case domain.ActUndo:
		a.ed.Desfaz()
		return true
	case domain.ActRedo:
		a.ed.Refaz()
		return true
	}
	return false
}

// salvaComConfirmacao grava as pendências e, a cada duplicata, pergunta ao usuário por meio de
// escolhe. Resposta 0 é "Anotar mesmo assim"; qualquer outra (inclusive -1, sem resposta) cancela
// a anotação parada, que continua pendente. Erro de gravação sobe sem perguntar mais nada.
// WHY o loop aqui e não no editor: o editor só decide duplicata; quem pergunta é a tela.
//
// travado roda um trecho com a trava da janela (e.mu). HOW: só as chamadas ao editor ficam dentro
// da trava; escolhe e o Grava rodam FORA dela. WHY: a pergunta é um NSAlert com dispatch_sync para
// a main thread. Se a trava ficasse presa durante a pergunta, a main thread, parada num frame do Gio
// que pede e.mu no layout, nunca rodaria o alerta, e o alerta nunca soltaria a trava: deadlock.
// WHY o Grava fora também: cada anotação é um round-trip ao worker (até 30 s). Com a trava presa, o
// laço de quadros e o menu esperariam o disco inteiro. O save é partido em IniciaSalvar (trava),
// Grava (sem trava) e RegistraSalvar (trava de novo), uma anotação por vez.
func salvaComConfirmacao(ctx context.Context, ed *edicao.Editor, g edicao.Gravador, escolhe func() int, travado func(func())) error {
	var err error
	for {
		var p edicao.Pedido
		var ok bool
		travado(func() { p, ok, err = ed.IniciaSalvar() })
		if err != nil || !ok {
			return err
		}
		r, errGrava := g.Grava(ctx, p)
		var dup bool
		travado(func() { dup, err = ed.RegistraSalvar(p, r, errGrava) })
		if err != nil {
			return err
		}
		if !dup {
			continue
		}
		if escolhe() != 0 {
			travado(ed.CancelaDuplicata)
			return nil
		}
		travado(func() { err = ed.Confirma() })
		if err != nil {
			return err
		}
	}
}

// perguntaDuplicata mostra o aviso de duplicata (AC4.15) e devolve a escolha do usuário.
func perguntaDuplicata() int {
	return macbridge.Pergunta(Texto("duplicata_pergunta"), Texto("duplicata_anotar"), Texto("duplicata_cancelar"))
}

// perguntaTroca mostra a pergunta de Salvar, Descartar ou Cancelar antes de trocar o PDF com
// alterações não salvas. Roda fora da trava de e.mu, pelo mesmo motivo de perguntaDuplicata.
func perguntaTroca() edicao.Escolha {
	return escolheTroca(macbridge.Pergunta(Texto("troca_pergunta"), Texto("troca_salvar"), Texto("troca_descartar"), Texto("troca_cancelar")))
}

// perguntaFecha mostra a pergunta de Salvar, Descartar ou Cancelar antes de fechar a janela com
// alterações não salvas. Usa os mesmos botões da troca; só o texto muda, porque "antes de abrir
// outro" não faz sentido ao fechar. Roda fora da trava, pelo mesmo motivo de perguntaTroca.
func perguntaFecha() edicao.Escolha {
	return escolheTroca(macbridge.Pergunta(Texto("fecha_pergunta"), Texto("troca_salvar"), Texto("troca_descartar"), Texto("troca_cancelar")))
}

// tamanhoNotaPt é o lado do quadrado que marca a nota na página, em pt do PDF. WHY um tamanho fixo:
// o Note do PDF precisa de uma caixa para ancorar o texto, e o clique não define largura. 16 pt é
// o tamanho de um ícone de nota do Preview, pequeno o bastante para não cobrir o texto ao redor.
const tamanhoNotaPt = 16

// notaDe monta a anotação de nota no ponto clicado. Texto vazio ou só espaços não vira nota: uma nota
// sem texto é recusada pelo domínio de qualquer jeito (ErrTextEmpty), e aqui a recusa vem antes, sem
// o usuário ver um erro por um clique que ele cancelou na prática. A caixa do quadrado é
// recortada para caber no MediaBox, senão o Validate recusaria a nota de um clique perto da borda.
func notaDe(pagina int, p domain.Point, texto string, media domain.Rect) (domain.Annotation, bool) {
	t := strings.TrimSpace(texto)
	if t == "" {
		return domain.Annotation{}, false
	}
	box := media.Normalize()
	x0, y0 := p.X, p.Y
	if x0+tamanhoNotaPt > box.X1 {
		x0 = box.X1 - tamanhoNotaPt
	}
	if x0 < box.X0 {
		x0 = box.X0
	}
	if y0+tamanhoNotaPt > box.Y1 {
		y0 = box.Y1 - tamanhoNotaPt
	}
	if y0 < box.Y0 {
		y0 = box.Y0
	}
	x1, y1 := x0+tamanhoNotaPt, y0+tamanhoNotaPt
	// WHY a ordem x0,y1 / x1,y1 / x0,y0 / x1,y0: é a ordem de QuadPoints do PDF, a mesma que a
	// marcação usa; o domínio valida a caixa pelos pares, então a ordem não pode trocar.
	q := domain.Quad{x0, y1, x1, y1, x0, y0, x1, y0}
	return domain.Annotation{Page: pagina, Type: domain.Note, Quads: []domain.Quad{q}, Text: t}, true
}

// pedeNotaCom roda a pergunta do texto FORA da trava e, se a pessoa confirmou, adiciona a nota
// dentro da trava. WHY o mesmo desenho de salvaComConfirmacao: o NSAlert precisa da main thread,
// e segurar e.mu enquanto ele espera deadlockaria o desenho do Gio. Cancelar não chama adiciona.
func pedeNotaCom(pede func() (string, bool), travado func(func()), adiciona func(texto string)) {
	texto, ok := pede()
	if !ok {
		return
	}
	travado(func() { adiciona(texto) })
}

// escolheTroca traduz o índice do botão da pergunta em Escolha. WHY sem resposta (-1) cai em
// Cancelar: sem resposta não se grava nem se descarta nada, e o documento atual segue aberto.
// Descartar sem a pessoa ter dito isso perderia trabalho.
func escolheTroca(i int) edicao.Escolha {
	switch i {
	case 0:
		return edicao.EscolhaSalvar
	case 1:
		return edicao.EscolhaDescartar
	}
	return edicao.EscolhaCancelar
}

// podeTrocar diz se o documento atual pode ser trocado. Sem pendência, pode, e a pergunta nem
// aparece. Com pendência, pergunta (escolhe) e aplica a resposta. Salvar só libera se tudo gravou
// e nada ficou pendente; duplicata cancelada ou erro mantêm o documento atual. dup é a pergunta
// de duplicata do Salvar, injetada para o teste não abrir NSAlert.
// WHY escolhe e travado injetados: o teste prova que a pergunta roda fora da trava sem janela,
// igual a salvaComConfirmacao. WHY Salvar usa salvaComConfirmacao e não Responde: Responde(Salvar)
// para na duplicata sem perguntar, e aqui o usuário precisa responder ao aviso antes de trocar.
// Descartar e Cancelar seguem pelo Responde do editor, que é a regra de fechar do domínio de edição.
func podeTrocar(ctx context.Context, ed *edicao.Editor, g edicao.Gravador, escolhe func() edicao.Escolha, dup func() int, travado func(func())) (bool, error) {
	var perguntar bool
	travado(func() { perguntar = ed.AoFechar() == edicao.DecisaoPerguntar })
	if !perguntar {
		return true, nil
	}
	esc := escolhe()
	if esc == edicao.EscolhaSalvar {
		if err := salvaComConfirmacao(ctx, ed, g, dup, travado); err != nil {
			return false, err
		}
		var limpo bool
		travado(func() { limpo = !ed.Editado() })
		return limpo, nil
	}
	var fecha bool
	var err error
	travado(func() { fecha, err = ed.Responde(ctx, g, esc) })
	return fecha, err
}

// localizaNaVista acha a página sob (x, y), em dp, na área de largura larguraDp. Cada página é
// centralizada pela própria largura, então a borda esquerda muda de página para página. Localiza
// recebe uma borda por vez, e por isso a chamada roda página a página: só vale o acerto da página
// cujo y bate com o ponto, porque páginas empilhadas não se cruzam em y.
func localizaNaVista(m *viewer.Modelo, infos []engine.PageInfo, x, y, larguraDp float64) (int, domain.Point, bool) {
	for _, n := range m.Visiveis() {
		esq := (larguraDp - m.Largura(n)) / 2
		if esq < 0 {
			esq = 0
		}
		if pag, p, ok := edicao.Localiza(m, infos, x, y, esq); ok && pag == n {
			return pag, p, true
		}
	}
	return 0, domain.Point{}, false
}

// pontoNaArea leva um ponto da janela ao ponto da área da Página: desconta a faixa de cima
// (pontoNaPagina) e o painel de busca da esquerda. HOW os dois descontos em px, antes da divisão
// por ppd, porque o Gio entrega o ponteiro em px.
func pontoNaArea(p f32.Point, alturaBarra, esquerda float32) f32.Point {
	q := pontoNaPagina(p, alturaBarra)
	q.X -= esquerda
	return q
}

// tratarPonteiro transforma pressionar, arrastar e soltar em gestos de edição. Coordenadas do Gio
// vêm em px; o desconto da faixa (pontoNaPagina) leva ao ponto da Página, e dividir por ppd leva a dp,
// a unidade que o modelo usa.
func (e *estado) tratarPonteiro(src input.Source, ppd float64, alturaBarra, esquerda float32) {
	for {
		// WHY Target da Página: a tag só existe abaixo da faixa (ver layout), então clique na faixa nunca chega aqui.
		ev, ok := src.Event(pointer.Filter{Target: &e.pagina, Kinds: pointer.Press | pointer.Drag | pointer.Release})
		if !ok {
			return
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		p := pontoNaArea(pe.Position, alturaBarra, esquerda)
		x := float64(p.X) / ppd
		y := float64(p.Y) / ppd
		switch pe.Kind {
		case pointer.Press:
			// WHY o foco volta à janela no clique da Página: com o painel de busca aberto, o campo
			// guardava o foco depois do clique, e Backspace apagava o texto da busca em vez da
			// Anotação escolhida. HOW só com x >= 0: clique no painel de busca (x negativo depois do
			// desconto) é do painel e não pode tirar o foco do campo.
			if p.X >= 0 {
				src.Execute(key.FocusCmd{Tag: &e.raiz})
			}
			e.pressiona(x, y)
		case pointer.Drag:
			e.arrastaPonteiro(x, y)
		case pointer.Release:
			e.solta(x, y)
		}
	}
}

// pressiona começa o gesto se a ferramenta atual faz algo com arrasto ou clique.
func (e *estado) pressiona(x, y float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	// WHY x < 0: o painel de busca fica à esquerda da Página; clique nele dá x negativo depois do
	// desconto (pontoNaArea) e não começa gesto de página.
	// WHY a checagem de x: o painel fica à direita da área de páginas e recebe os mesmos
	// eventos do ponteiro (a tag é a janela inteira). Clique no painel não começa gesto de página.
	if x < 0 || x > e.larguraDp {
		return
	}
	if e.anota == nil || e.modelo == nil || edicao.GestoDe(e.anota.ed.Ferramenta()) == edicao.GestoNenhum {
		return
	}
	// WHY limpar aqui: um gesto novo substitui a seleção anterior, então o texto antigo não fica
	// pintado enquanto o usuário arrasta outro.
	e.selecao = nil
	e.sincronizaAcoesLocked()
	e.w.Invalidate()
	pag, p, ok := localizaNaVista(e.modelo, e.anota.infos, x, y, e.larguraDp)
	if !ok {
		return
	}
	e.arrasto = &arrasto{pagina: pag, de: p, ate: p}
}

// arrastaPonteiro acompanha o ponteiro. Fora da página o ponto não existe (Localiza recusa), e o
// último ponto válido fica: o arrasto então termina na borda, como AC8.3 pede.
func (e *estado) arrastaPonteiro(x, y float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.arrasto == nil || e.modelo == nil || e.anota == nil {
		return
	}
	if pag, p, ok := localizaNaVista(e.modelo, e.anota.infos, x, y, e.larguraDp); ok && pag == e.arrasto.pagina {
		e.arrasto.ate = p
	}
}

// solta fecha o gesto. Seleção guarda os quads para o desenho; marcação vira anotação pendente;
// nota pede o texto numa goroutine e só vira anotação se a pessoa digitar algo.
func (e *estado) solta(x, y float64) {
	e.mu.Lock()
	a := e.arrasto
	e.arrasto = nil
	if a == nil || e.anota == nil {
		e.mu.Unlock()
		return
	}
	info := e.anota.infos[a.pagina-1]
	f := e.anota.ed.Ferramenta()
	gen := e.geracao
	e.mu.Unlock()
	// WHY go aqui: o alerta do texto precisa da main thread e espera a pessoa; segurar e.mu neste
	// trecho travaria o desenho. O ponto é o de pressionar, onde a pessoa começou o gesto.
	if edicao.GestoDe(f) == edicao.GestoNota {
		go e.pedeNota(a.pagina, a.de)
		return
	}
	// WHY goroutine e sem e.mu: os quads saem do motor por rend.Faz, que espera a fila do render.
	// Se a fila estiver rodando um Abre, o Abre pede e.mu (abreCaminho grava o modelo novo); com
	// e.mu preso aqui, cada lado esperaria o outro para sempre. Fora do laço de quadros, a fila
	// lenta também não congela a janela.
	// WHY toque com Seleção vai ao caminho de link antes da seleção: um clique sobre um link abre o
	// link; um clique fora de link cai em concluiArrasto, igual a antes. Arrasto nunca entra aqui.
	if edicao.GestoDe(f) == edicao.GestoSelecao && ehClique(a.de, a.ate) {
		go e.cliqueSelecao(a, info, f, gen)
		return
	}
	go e.concluiArrasto(a, info, f, gen)
}

// concluiArrasto pede os quads ao motor sem trava e só depois aplica o resultado sob e.mu. Se o
// documento mudou no meio (geracao diferente: abertura ou recarga), descarta: os quads seriam de
// outro arquivo, ou de páginas que podem ter mudado.
func (e *estado) concluiArrasto(a *arrasto, info engine.PageInfo, f edicao.Ferramenta, gen uint64) {
	var quads []domain.Quad
	err := e.rend.Faz(func(eng engine.Engine) error {
		var err error
		quads, err = edicao.ArrastaTexto(eng, info, a.pagina, a.de, a.ate)
		return err
	})
	e.mu.Lock()
	defer e.mu.Unlock()
	defer e.w.Invalidate()
	if e.geracao != gen || e.anota == nil {
		return
	}
	if edicao.GestoDe(f) == edicao.GestoSelecao {
		e.aplicaSelecaoLocked(a.pagina, quads, err)
		return
	}
	tipo, ok := edicao.TipoMarca(f)
	if !ok {
		return
	}
	// WHY: clique sem arrasto não marca nada; sem isto o caractere sob o cursor era realçado.
	if edicao.ArrastoCurto(a.de, a.ate) {
		return
	}
	if err != nil {
		log.Printf("seleção: %v", err)
		return
	}
	if len(quads) == 0 {
		return
	}
	ann := domain.Annotation{Page: a.pagina, Type: tipo, Quads: quads}
	// WHY a cor só no realce: sublinhado e nota mantêm a cor fixa (AC17.5); o domínio recusa cor nos outros.
	if tipo == domain.Highlight {
		ann.Cor = e.corEscolhida()
	}
	if err := e.anota.ed.Adiciona(ann, len(e.anota.infos), info.MediaBox.Normalize()); err != nil {
		log.Printf("anotação recusada: %v", err)
		return
	}
	e.sincronizaEditadoLocked()
}

// salvaPendentes é o Cmd+S. Roda numa goroutine. HOW: e.mu só envolve as chamadas ao editor (ver
// salvaComConfirmacao); as perguntas ao usuário rodam sem trava, senão a main thread e esta
// goroutine se esperam para sempre. salvando impede um segundo Cmd+S de começar enquanto o
// primeiro espera o usuário responder a um alerta.
// Custo conhecido: enquanto o worker grava, o laço de quadros espera a trava.
func (e *estado) salvaPendentes() {
	if !e.salvando.CompareAndSwap(false, true) {
		return
	}
	defer e.salvando.Store(false)
	e.mu.Lock()
	a := e.anota
	e.mu.Unlock()
	if a == nil {
		return
	}
	_, err := e.gravaPendentes(a)
	if err != nil {
		log.Printf("salvar: %v", err)
		macbridge.Pergunta(textoErro(err), Texto("salvar_falhou_botao"))
	} else {
		// WHY só após save bem-sucedido: com erro o arquivo não mudou, e recarregar seria só custo.
		// O recarregamento vem antes do painel para a leitura pegar os bytes gravados.
		go e.recarregaEAtualiza()
	}
	e.w.Invalidate()
}

// gravaPendentes grava as pendências com a regra de Cmd+S e devolve se nada ficou pendente. WHY o
// segundo valor além do erro: com a duplicata cancelada o save volta sem erro, mas a anotação parada
// segue pendente. Quem imprime precisa saber se o arquivo ficou igual à tela, não só se houve erro.
// Roda sem e.mu: as perguntas e o save não podem estar sob a trava (ver salvaComConfirmacao).
// WHY checar geração no fim: o Grava pode demorar, e a pessoa pode abrir outro PDF nesse meio-tempo
// (abertura sobe geracao e troca e.anota). O save continua gravando no arquivo de a, mas o estado
// da janela é do documento novo: não se sincroniza a marca de não salvo nem se conta como limpo.
func (e *estado) gravaPendentes(a *anotacao) (bool, error) {
	return e.gravaPendentesCom(a, a.grav)
}

// gravaPendentesCom é gravaPendentes com o gravador por parâmetro. WHY: o teste injeta um stub que
// troca o documento no meio do Grava; em produção o gravador é sempre a.grav.
func (e *estado) gravaPendentesCom(a *anotacao, g edicao.Gravador) (bool, error) {
	travado := func(f func()) {
		e.mu.Lock()
		defer e.mu.Unlock()
		f()
	}
	var gen uint64
	travado(func() { gen = e.geracao })
	err := salvaComConfirmacao(context.Background(), a.ed, g, perguntaDuplicata, travado)
	var atual, limpo bool
	travado(func() {
		atual = e.geracao == gen && e.anota == a
		if atual {
			e.sincronizaEditadoLocked()
			limpo = !a.ed.Editado()
		}
	})
	return atual && err == nil && limpo, err
}

// confirmaTroca roda antes de abrir outro PDF. Devolve falso quando a pessoa cancelou, ou quando o
// salvamento de Salvar falhou: nesse caso o documento atual fica aberto com as pendências. Erro de
// gravação aparece como o de Cmd+S, com a mesma saída, para a falha não sumir.
// HOW: a trava só lê a edição; a pergunta e o salvamento usam a mesma regra de salvaPendentes.
func (e *estado) confirmaTroca() bool {
	e.mu.Lock()
	a := e.anota
	e.mu.Unlock()
	if a == nil {
		return true
	}
	travado := func(f func()) {
		e.mu.Lock()
		defer e.mu.Unlock()
		f()
	}
	ok, err := podeTrocar(context.Background(), a.ed, a.grav, perguntaTroca, perguntaDuplicata, travado)
	travado(e.sincronizaEditadoLocked)
	if err != nil {
		log.Printf("trocar documento: %v", err)
		macbridge.Pergunta(textoErro(err), Texto("salvar_falhou_botao"))
	}
	return ok
}

// tentaFechar decide se a janela fecha, para o botão vermelho e o Cmd+W. Roda numa goroutine. HOW: a
// pergunta (perguntaFecha) e a gravação de Salvar rodam fora de e.mu, pelo mesmo motivo de
// confirmaTroca; fechando impede dois alertas empilhados. Sem documento, fecha direto.
// WHY Fecha só no fim: a ponte fecha a janela de verdade depois que o Go decidiu, e o botão
// vermelho já foi trocado para não passar por performClose.
func (e *estado) tentaFechar() {
	e.encerra(func() {
		e.mu.Lock()
		v := e.view
		e.mu.Unlock()
		macbridge.Fecha(v)
	})
}

// tentaSair é o Cmd+Q: mesma pergunta do fechar, e no fim encerra o app em vez de fechar a janela.
func (e *estado) tentaSair() { e.encerra(macbridge.Sai) }

// encerra resolve as pendências (pergunta Salvar/Descartar/Cancelar fora da trava) e chama fim
// só se pode encerrar. WHY uma função para fechar e sair: as duas perdem as pendências do mesmo
// jeito, então a pergunta e a regra de duplicata precisam ser as mesmas.
func (e *estado) encerra(fim func()) {
	if !e.fechando.CompareAndSwap(false, true) {
		return
	}
	defer e.fechando.Store(false)
	e.mu.Lock()
	a := e.anota
	e.mu.Unlock()
	if a == nil {
		fim()
		return
	}
	travado := func(f func()) {
		e.mu.Lock()
		defer e.mu.Unlock()
		f()
	}
	ok, err := podeTrocar(context.Background(), a.ed, a.grav, perguntaFecha, perguntaDuplicata, travado)
	travado(e.sincronizaEditadoLocked)
	if err != nil {
		log.Printf("encerrar: %v", err)
		macbridge.Pergunta(textoErro(err), Texto("salvar_falhou_botao"))
		return
	}
	if ok {
		// WHY antes de fim: fechar ou sair encerra o processo logo depois; a posição precisa estar
		// no disco antes disso.
		e.guardaPosicao()
		fim()
	}
}

// pedeNota pede o texto da nota e a adiciona na página no ponto clicado. Roda numa goroutine, com
// a mesma regra de pedeNotaCom: o alerta fora da trava, a inclusão dentro dela. Cancelar ou texto
// vazio não criam nada (notaDe recusa).
func (e *estado) pedeNota(pagina int, p domain.Point) {
	travado := func(f func()) {
		e.mu.Lock()
		defer e.mu.Unlock()
		f()
	}
	pede := func() (string, bool) {
		return macbridge.PedeTexto(Texto("nota_pergunta"), Texto("nota_adicionar"), Texto("nota_cancelar"))
	}
	pedeNotaCom(pede, travado, func(texto string) {
		a := e.anota
		if a == nil || pagina < 1 || pagina > len(a.infos) {
			return
		}
		media := a.infos[pagina-1].MediaBox.Normalize()
		ann, ok := notaDe(pagina, p, texto, media)
		if !ok {
			return
		}
		if err := a.ed.Adiciona(ann, len(a.infos), media); err != nil {
			log.Printf("nota recusada: %v", err)
			return
		}
		e.sincronizaEditadoLocked()
	})
	e.w.Invalidate()
}

// marcasTela é o que o desenho precisa, copiado sob e.mu. Os slices são só lidos: a seleção nova
// é um slice novo (guardaSelecaoLocked), e Pendentes devolve cópias.
type marcasTela struct {
	infos     []engine.PageInfo
	pendentes []domain.Annotation
	selPagina int
	selecao   []domain.Quad
	// ocorrencias e atual são a busca corrente: a lista inteira e a posição da atual (base 0).
	ocorrencias []busca.Ocorrencia
	atual       int
	// sel é a Anotação escolhida (contorno na página); nil sem seleção.
	sel *selAnota
	// esconder são as chaves das Anotações gravadas com exclusão pendente. O motor as pinta na imagem
	// da página; o render recebe a lista para escondê-las antes do save (AC19.3).
	esconder []domain.KeyFields
}

// marcasLocked copia o que o desenho precisa. Chamada com e.mu travado.
func (e *estado) marcasLocked() marcasTela {
	m := marcasTela{selPagina: e.selPagina, selecao: e.selecao, sel: e.anotSel}
	// WHY só com realce: depois de Esc no campo a lista fica, mas a Página volta limpa (AC21.2).
	if e.buscaRealce {
		m.ocorrencias, m.atual = e.busca.Todas(), e.busca.Indice()
	}
	if e.anota != nil {
		m.infos = e.anota.infos
		// WHY filtrar Excluir: a exclusão pendente já saiu da tela (AC19.3); o desenho só pinta criações.
		for _, a := range e.anota.ed.Pendentes() {
			if !a.Excluir {
				m.pendentes = append(m.pendentes, a)
				continue
			}
			m.esconder = append(m.esconder, domain.AnnotKeyFields(a.Page, a.Type, a.Quads, a.Text))
		}
	}
	return m
}

// aplicaSelecaoLocked grava os quads que o arrasto de Seleção pegou. Erro do motor só vai ao log e
// limpa a seleção: um texto que não se pôde ler não pode ficar pintado como se fosse o certo.
// Chamada com e.mu travado.
func (e *estado) aplicaSelecaoLocked(pagina int, quads []domain.Quad, err error) {
	defer e.sincronizaAcoesLocked()
	if err != nil {
		log.Printf("seleção: %v", err)
		e.selPagina, e.selecao = 0, nil
		return
	}
	e.selPagina, e.selecao = pagina, quads
}

// sincronizaEditadoLocked repassa ao macOS a marca de não salvo. Chamada com e.mu travado: lê a
// view direto, porque defineEditado pega a mesma trava e travaria a chamada.
func (e *estado) sincronizaEditadoLocked() {
	// WHY aqui também: esta função roda em todo ponto que muda a pilha (Adiciona, Desfaz, Refaz, fim de
	// save, descarte). Atualizar as flags de Desfazer e Refazer junto com a marca de não salvo evita
	// uma segunda lista de pontos que pode ficar para trás.
	e.sincronizaAcoesLocked()
	if e.anota != nil {
		macbridge.SetEdited(e.view, e.anota.ed.Editado())
	}
}

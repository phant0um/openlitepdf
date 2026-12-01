package ui

import (
	"context"
	"log"

	"gioui.org/io/input"
	"gioui.org/io/pointer"

	"openlitepdf/internal/cli"
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/store"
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
// da trava; escolhe roda FORA dela. WHY: a pergunta é um NSAlert com dispatch_sync para a main
// thread. Se a trava ficasse presa durante a pergunta, a main thread, parada num frame do Gio que
// pede e.mu no layout, nunca rodaria o alerta, e o alerta nunca soltaria a trava: deadlock.
func salvaComConfirmacao(ctx context.Context, ed *edicao.Editor, g edicao.Gravador, escolhe func() int, travado func(func())) error {
	var res edicao.Resultado
	var err error
	travado(func() { res, err = ed.Salvar(ctx, g) })
	for err == nil && res.AguardaDuplicata {
		if escolhe() != 0 {
			travado(ed.CancelaDuplicata)
			return nil
		}
		travado(func() { res, err = ed.ConfirmaDuplicata(ctx, g) })
	}
	return err
}

// perguntaDuplicata mostra o aviso de duplicata (AC4.15) e devolve a escolha do usuário.
func perguntaDuplicata() int {
	return macbridge.Pergunta(Texto("duplicata_pergunta"), Texto("duplicata_anotar"), Texto("duplicata_cancelar"))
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

// tratarPonteiro transforma pressionar, arrastar e soltar em gestos de edição. Coordenadas do Gio
// vêm em px; dividir por ppd leva a dp, a unidade que o modelo usa.
func (e *estado) tratarPonteiro(src input.Source, ppd float64) {
	for {
		ev, ok := src.Event(pointer.Filter{Target: &e.raiz, Kinds: pointer.Press | pointer.Drag | pointer.Release})
		if !ok {
			return
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		x := float64(pe.Position.X) / ppd
		y := float64(pe.Position.Y) / ppd
		switch pe.Kind {
		case pointer.Press:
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
	if e.anota == nil || e.modelo == nil || edicao.GestoDe(e.anota.ed.Ferramenta()) == edicao.GestoNenhum {
		return
	}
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

// solta fecha o gesto. Marcação vira anotação pendente; seleção e nota ainda não têm saída na tela.
func (e *estado) solta(x, y float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := e.arrasto
	e.arrasto = nil
	if a == nil || e.anota == nil {
		return
	}
	info := e.anota.infos[a.pagina-1]
	tipo, ok := edicao.TipoMarca(e.anota.ed.Ferramenta())
	if !ok {
		return
	}
	var quads []domain.Quad
	err := e.rend.Faz(func(eng engine.Engine) error {
		var err error
		quads, err = edicao.ArrastaTexto(eng, info, a.pagina, a.de, a.ate)
		return err
	})
	if err != nil {
		log.Printf("seleção: %v", err)
		return
	}
	if len(quads) == 0 {
		return
	}
	ann := domain.Annotation{Page: a.pagina, Type: tipo, Quads: quads}
	if err := e.anota.ed.Adiciona(ann, len(e.anota.infos), info.MediaBox.Normalize()); err != nil {
		log.Printf("anotação recusada: %v", err)
		return
	}
	e.sincronizaEditadoLocked()
	e.w.Invalidate()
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
	travado := func(f func()) {
		e.mu.Lock()
		defer e.mu.Unlock()
		f()
	}
	err := salvaComConfirmacao(context.Background(), a.ed, a.grav, perguntaDuplicata, travado)
	travado(e.sincronizaEditadoLocked)
	if err != nil {
		log.Printf("salvar: %v", err)
		macbridge.Pergunta(textoErro(err), Texto("salvar_falhou_botao"))
	}
	e.w.Invalidate()
}

// sincronizaEditadoLocked repassa ao macOS a marca de não salvo. Chamada com e.mu travado: lê a
// view direto, porque defineEditado pega a mesma trava e travaria a chamada.
func (e *estado) sincronizaEditadoLocked() {
	if e.anota != nil {
		macbridge.SetEdited(e.view, e.anota.ed.Editado())
	}
}

package ui

import (
	"image"
	"image/color"
	"log"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/ui/edicao"
)

// selAnota é a Anotação escolhida com a ferramenta Selecionar (AC19.2). Guarda o que o desenho e a
// exclusão precisam: a página, a geometria em pt, a chave canônica (para marcar a linha do painel) e
// o tipo do domínio (para montar o pedido de exclusão). WHY uma cópia e não um ponteiro: a pendência
// pode mudar na pilha depois do clique, e a seleção tem de continuar sendo o que foi clicado.
type selAnota struct {
	pagina   int
	chave    string
	pendente bool
	tipo     domain.AnnotType
	quads    []domain.Quad
	texto    string
}

// tipoDaSubtipo traduz o subtipo PDF de uma anotação gravada para o tipo do domínio. WHY só três: são
// as únicas que o app cria e pode excluir (realce, sublinhado e nota). Outro subtipo não é selecionável,
// então o clique passa direto e nada é excluído por engano.
func tipoDaSubtipo(s string) (domain.AnnotType, bool) {
	switch s {
	case "Highlight":
		return domain.Highlight, true
	case "Underline":
		return domain.Underline, true
	case "Text":
		return domain.Note, true
	}
	return 0, false
}

// acertoPendente procura, entre as pendências visíveis, a marca sob o ponto. Roda sob e.mu. Pendência
// de exclusão não entra: ela já saiu da tela (AC19.3), então não pode ser clicada de novo.
func (e *estado) acertoPendenteLocked(pagina int, p domain.Point) *selAnota {
	if e.anota == nil {
		return nil
	}
	pend := e.anota.ed.Pendentes()
	for i := len(pend) - 1; i >= 0; i-- {
		a := pend[i]
		if a.Excluir || a.Page != pagina {
			continue
		}
		if edicao.DentroDeQuads(a.Quads, p) {
			return &selAnota{
				pagina:   pagina,
				chave:    domain.Canonical(domain.AnnotKeyFields(a.Page, a.Type, a.Quads, a.Text)),
				pendente: true,
				tipo:     a.Type,
				quads:    a.Quads,
				texto:    a.Text,
			}
		}
	}
	return nil
}

// acertoGravadoLocked procura entre as anotações do arquivo a marca sob o ponto. Recebe a lista já lida
// do motor, fora de e.mu. WHY a última a casar: uma marcação por cima de outra é a que aparece por
// cima na tela, então é a que a pessoa acha que clicou.
func acertoGravado(anots []engine.AnnotInfo, pagina int, p domain.Point) *selAnota {
	var achado *selAnota
	for _, a := range anots {
		if a.Page != pagina {
			continue
		}
		// WHY pular a oculta por bandeira (Hidden, Invisible, NoView): ela não aparece na tela, então o clique
		// não pode selecioná-la. Usa só as bandeiras e não Visible(): Visible() também exige CA e área, e
		// fixtures de teste sem esses campos ficariam invisíveis (ver relatório T407-4).
		// Sem isto, uma marca Hidden por cima de uma visível ganhava a seleção (T407-4).
		if a.Flags&(engine.FlagHidden|engine.FlagInvisible|engine.FlagNoView) != 0 {
			continue
		}
		tipo, ok := tipoDaSubtipo(a.Subtype)
		if !ok {
			continue
		}
		qs := a.Quads
		if len(qs) == 0 {
			r := a.Rect
			qs = []domain.Quad{{r.X0, r.Y1, r.X1, r.Y1, r.X0, r.Y0, r.X1, r.Y0}}
		}
		if !edicao.DentroDeQuads(qs, p) || !excluivel(a, tipo, qs) {
			continue
		}
		achado = &selAnota{
			pagina: pagina,
			chave:  domain.Canonical(a.KeyFields()),
			tipo:   tipo,
			quads:  qs,
			texto:  a.Contents,
		}
	}
	return achado
}

// excluivel diz se a exclusão desta anotação gravada vai dar certo no save. WHY filtrar já no clique:
// o worker valida o pedido como valida uma criação (texto só em nota, nota com texto válido) e acha a
// anotação recomputando a chave a partir do pedido. Marca de outro app pode não caber nisso (um realce
// com /Contents, uma nota de tamanho diferente do padrão). Selecionável e não excluível faria o save
// inteiro falhar depois; então a marca simplesmente não é selecionável.
func excluivel(a engine.AnnotInfo, tipo domain.AnnotType, qs []domain.Quad) bool {
	texto := a.Contents
	switch tipo {
	case domain.Highlight, domain.Underline:
		if texto != "" {
			return false
		}
	case domain.Note:
		// Sanitize igual ao do worker: se o texto muda ao sanitizar, a chave do pedido não casaria.
		if texto == "" || domain.Sanitize(texto, domain.MultiLine) != texto || domain.ValidateText(texto) != nil {
			return false
		}
	}
	// A mesma comparação que o worker faz (excluir.go): chave do pedido contra os campos do arquivo.
	// Para nota, AnnotKeyFields usa NoteRect (quadrado padrão a partir do canto); nota de outro tamanho
	// não casa e fica de fora.
	return domain.SameFields(domain.AnnotKeyFields(a.Page, tipo, qs, texto), a.KeyFields())
}

// selecionaMarcaEm procura a marca sob o clique e a guarda como seleção. Devolve true quando achou:
// o chamador então não segue para a seleção de texto. Roda numa goroutine, sem e.mu na leitura do motor
// (o Faz pode esperar um Abre que pede a trava). Documento trocado no meio descarta o resultado.
func (e *estado) selecionaMarcaEm(pagina int, p domain.Point, gen uint64) bool {
	e.mu.Lock()
	if e.geracao != gen {
		e.mu.Unlock()
		return false
	}
	if s := e.acertoPendenteLocked(pagina, p); s != nil {
		e.defineSelecaoLocked(s)
		e.mu.Unlock()
		e.w.Invalidate()
		return true
	}
	e.mu.Unlock()

	var anots []engine.AnnotInfo
	err := e.rend.Faz(func(eng engine.Engine) error {
		var err error
		anots, err = eng.Annotations(pagina)
		return err
	})
	if err != nil {
		log.Printf("anotações da página %d: %v", pagina, err)
		return false
	}
	s := acertoGravado(anots, pagina, p)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.geracao != gen {
		return false
	}
	// WHY descartar a já excluída: ela some da tela, mas o arquivo ainda a tem até o save. Clicar no
	// lugar vazio a selecionaria de novo, e um segundo pedido de exclusão da mesma marca falharia no
	// worker (a primeira exclusão já a tirou), derrubando o save.
	if s != nil && e.anota != nil && exclusaoPendente(e.anota.ed.Pendentes(), s.chave) {
		s = nil
	}
	e.defineSelecaoLocked(s)
	e.w.Invalidate()
	return s != nil
}

// defineSelecaoLocked troca a Anotação selecionada (nil tira a seleção). Chamada com e.mu travado.
// WHY sincronizar as flags aqui: Excluir (e o item de menu) só habilita com uma seleção, e a flag
// atômica é o que a main thread do AppKit lê.
func (e *estado) defineSelecaoLocked(s *selAnota) {
	e.anotSel = s
	e.selVista.Store(s)
	e.sincronizaAcoesLocked()
}

// excluiSelecao põe a Anotação escolhida na fila de exclusão (AC19.3). Pendente de criação sai da fila
// direto (AC19.7); gravada entra como exclusão desfazível (AC19.4). Sob e.mu, com Grava parado: o editor recusa.
func (a *anotacao) excluiSelecao(s *selAnota) error {
	if s.pendente {
		for i, p := range a.ed.Pendentes() {
			if !p.Excluir && domain.Canonical(domain.AnnotKeyFields(p.Page, p.Type, p.Quads, p.Text)) == s.chave {
				return a.ed.RemovePendente(i)
			}
		}
		return nil
	}
	return a.ed.Exclui(domain.Annotation{Page: s.pagina, Type: s.tipo, Quads: s.quads, Text: s.texto})
}

// excluiAnotacaoSelecionada é o Delete e o item de menu (AC19.3). Roda sob e.mu no caminho de teclas;
// o painel é relido fora da trava, depois que a pilha mudou.
func (e *estado) excluiAnotacaoSelecionada() {
	e.mu.Lock()
	s := e.anotSel
	if s == nil || e.anota == nil {
		e.mu.Unlock()
		return
	}
	if err := e.anota.excluiSelecao(s); err != nil {
		e.mu.Unlock()
		log.Printf("exclusão recusada: %v", err)
		return
	}
	e.defineSelecaoLocked(nil)
	e.sincronizaEditadoLocked()
	e.mu.Unlock()
	go e.atualizaPainel()
	e.w.Invalidate()
}

// limpaSelecaoAnotacao tira a seleção de Anotação, por clique fora ou Escape. Pega e.mu sozinha.
func (e *estado) limpaSelecaoAnotacao() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.anotSel == nil {
		return
	}
	e.defineSelecaoLocked(nil)
	e.w.Invalidate()
}

// preencheContorno desenha a borda de um retângulo, em dp, com 2 dp de espessura. WHY a borda e não o
// preenchimento: o preenchimento sumiria sob o realce pintado no mesmo lugar; a borda deixa a marca
// visível por cima dela.
func preencheContorno(gtx layout.Context, r edicao.Retangulo) {
	const espessuraDp = 2
	x0, y0 := gtx.Dp(unit.Dp(r.X0)), gtx.Dp(unit.Dp(r.Y0))
	x1, y1 := gtx.Dp(unit.Dp(r.X1)), gtx.Dp(unit.Dp(r.Y1))
	e := gtx.Dp(unit.Dp(espessuraDp))
	lados := []image.Rectangle{
		image.Rect(x0, y0, x1, y0+e),
		image.Rect(x0, y1-e, x1, y1),
		image.Rect(x0, y0, x0+e, y1),
		image.Rect(x1-e, y0, x1, y1),
	}
	for _, l := range lados {
		recorte := clip.Rect(l).Push(gtx.Ops)
		paint.ColorOp{Color: color.NRGBA{R: 0x1e, G: 0x6f, B: 0xff, A: 0xff}}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		recorte.Pop()
	}
}

// exclusaoPendente diz se a chave já está na fila como exclusão.
func exclusaoPendente(pend []domain.Annotation, chave string) bool {
	for _, a := range pend {
		if a.Excluir && domain.Canonical(domain.AnnotKeyFields(a.Page, a.Type, a.Quads, a.Text)) == chave {
			return true
		}
	}
	return false
}

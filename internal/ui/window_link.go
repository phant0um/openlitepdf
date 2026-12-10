package ui

import (
	"log"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/ui/edicao"
	"openlitepdf/internal/ui/macbridge"
)

// abreURLFn é a porta de abertura. Vira variável para o teste trocar por um gravador e provar que
// uma URI fora da allowlist nunca chega até o sistema. WHY não chamar macbridge.AbreURL direto: sem
// a porta, a regra de defesa em profundidade só seria verificável com o NSWorkspace de verdade.
var abreURLFn = macbridge.AbreURL

// perguntaFn é a porta da pergunta de link. Vira variável para o teste simular a troca de documento
// enquanto a pessoa lê o aviso, sem abrir NSAlert.
var perguntaFn = macbridge.Pergunta

// geracaoMudou diz se o documento trocou desde o clique (gen). WHY um método com a trava: as leituras
// do link rodam fora de e.mu, e o documento pode trocar em qualquer ponto entre o clique e a abertura.
func (e *estado) geracaoMudou(gen uint64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.geracao != gen
}

// abreLinkURI reconfere a allowlist imediatamente antes de abrir (defesa em profundidade). A decisão
// de clique já passou por ela, mas a abertura não confia numa chamada anterior: se alguém futuro
// puser outro caminho até aqui, a URI ruim ainda é barrada. Devolve falso quando recusou.
func abreLinkURI(uri string) bool {
	if !domain.URIAllowed(uri) {
		return false
	}
	abreURLFn(uri)
	return true
}

// cliqueSelecao trata um toque (sem arrasto) com a ferramenta Seleção. Roda numa goroutine, sem e.mu:
// ler os links passa pelo render (Faz), que pode esperar um Abre que pede e.mu. Se o clique não cai
// em link, segue o caminho de seleção de sempre, então um toque em texto continua sendo seleção.
func (e *estado) cliqueSelecao(a *arrasto, info engine.PageInfo, f edicao.Ferramenta, gen uint64) {
	var links []engine.Link
	err := e.rend.Faz(func(eng engine.Engine) error {
		var err error
		links, err = eng.Links(a.pagina)
		return err
	})
	if err != nil {
		// WHY seguir como seleção e não recusar o clique: um erro ao ler links não pode tirar do
		// usuário a seleção de texto, que é o que ele pediu com a ferramenta.
		log.Printf("links da página %d: %v", a.pagina, err)
		links = nil
	}
	// WHY descartar se o documento trocou durante a leitura: os links lidos são do arquivo antigo, e
	// decidir um clique com eles aplicaria a decisão a outro PDF.
	if e.geracaoMudou(gen) {
		return
	}
	e.mu.Lock()
	total := 0
	if e.anota != nil {
		total = len(e.anota.infos)
	}
	e.mu.Unlock()

	d := decideClique(links, a.de, total)
	switch d.acao {
	case linkNada:
		// WHY antes da seleção de texto: um clique sobre a marca escolhe a Anotação (AC19.2) e não
		// começa uma seleção de texto por baixo dela. Fora da marca, o clique tira a Anotação escolhida.
		if e.selecionaMarcaEm(a.pagina, a.de, gen) {
			return
		}
		e.limpaSelecaoAnotacao()
		e.concluiArrasto(a, info, f, gen)
	case linkIrPagina:
		e.rolaParaPaginaDeLink(d.pagina, gen)
	case linkRecusa:
		macbridge.Pergunta(Texto("link_recusado"), Texto("link_recusado_ok"))
	case linkConfirma:
		e.confirmaLink(gen, d.uri, d.exibido)
	}
}

// confirmaLink pergunta antes de abrir um link externo e só abre se o documento do clique ainda é o
// aberto. WHY a pergunta fora de e.mu: o NSAlert espera a pessoa e usa a main thread; segurar a trava
// aqui travaria o desenho. Só o índice 0 (Abrir) abre; Cancelar e sem resposta não abrem.
// WHY reconferir depois da pergunta: a pessoa pode ficar um tempo no aviso, e o documento pode trocar
// nesse intervalo. Abrir a URI de um clique feito no arquivo anterior seria aplicar a decisão ao novo.
func (e *estado) confirmaLink(gen uint64, uri, exibido string) {
	if e.geracaoMudou(gen) {
		return
	}
	if perguntaFn(Texto("link_pergunta")+"\n\n"+exibido, Texto("link_abrir"), Texto("link_cancelar")) != 0 {
		return
	}
	if e.geracaoMudou(gen) {
		log.Printf("link descartado: o documento trocou enquanto o aviso estava aberto")
		return
	}
	abreLinkURI(uri)
}

// rolaParaPaginaDeLink rola até o topo da página de destino de um link interno. A geração confere se o
// documento ainda é o mesmo: um destino de outro arquivo não pode rolar o arquivo novo.
func (e *estado) rolaParaPaginaDeLink(pagina int, gen uint64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.geracao != gen || e.modelo == nil {
		return
	}
	e.saltaParaLocked(domain.Position{Page: pagina, Zoom: e.modelo.Zoom()})
	e.w.Invalidate()
}

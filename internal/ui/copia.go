package ui

import (
	"log"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/ui/macbridge"
)

// decisaoCopia é o que Cmd+C faz com a Seleção depois que o texto chega do motor (AC9.8).
// Começa em 1 pelo mesmo motivo de domain.Action: o zero value não pode parecer uma decisão.
type decisaoCopia int

const (
	// copiaNada: não há Seleção; Cmd+C não mexe no clipboard nem avisa.
	copiaNada decisaoCopia = iota + 1
	// copiaTexto: há texto recuperável; ele vai para o clipboard.
	copiaTexto
	// copiaAviso: há Seleção mas não sai texto (página escaneada, erro do motor). O clipboard
	// fica como estava e o usuário vê o aviso.
	copiaAviso
)

// decideCopia é a decisão pura de Cmd+C (AC9.8). Recebe o que o motor devolveu e diz se o
// clipboard recebe o texto, se o aviso aparece, ou se nada acontece. Não toca a janela nem o
// motor, por isso o teste cobre as três saídas sem PDFium.
//
// HOW: erro do motor vira aviso, não silêncio. Um erro calado deixaria o usuário achar que
// copiou; com o aviso ele sabe que o trecho não saiu.
// WHY o texto volta sanitizado junto com a decisão: quem escreve no clipboard recebe só o
// que pode ir, e a sanitização não depende de quem chama lembrar de aplicá-la.
func decideCopia(temSelecao bool, texto string, err error) (string, decisaoCopia) {
	if !temSelecao {
		return "", copiaNada
	}
	if err != nil {
		return "", copiaAviso
	}
	limpo, ok := domain.TextoParaCopiar(texto)
	if !ok {
		return "", copiaAviso
	}
	return limpo, copiaTexto
}

// copiaSelecao começa o Cmd+C da Seleção. Roda no laço de teclas, com e.mu livre: a leitura do
// texto passa pelo motor e espera a fila do render, então não pode ficar sob a trava.
// WHY campo focado sai antes: com o teclado no campo de busca, Cmd+C é do campo (o widget.Editor copia
// o próprio texto). Só o foco conta: com o painel de busca aberto e o foco na Página, Cmd+C copia a
// Seleção. Esta função só cuida do Documento.
func (e *estado) copiaSelecao() {
	e.mu.Lock()
	campoFocado := e.campoFocado
	pagina, quads, gen := e.selPagina, e.selecao, e.geracao
	e.mu.Unlock()
	if campoFocado {
		return
	}
	if len(quads) == 0 {
		return
	}
	go e.leCopia(pagina, quads, gen)
}

// leCopia lê o texto da Seleção no motor e aplica a decisão. Roda numa goroutine, sem trava, e
// a geração garante que um Documento trocado no meio não recebe a cópia do antigo.
func (e *estado) leCopia(pagina int, quads []domain.Quad, gen uint64) {
	var texto string
	err := e.rend.Faz(func(eng engine.Engine) error {
		var err error
		texto, err = eng.SelectionText(pagina, quads)
		return err
	})
	if err != nil {
		log.Printf("copiar seleção: %v", err)
	}
	e.mu.Lock()
	if e.geracao != gen {
		e.mu.Unlock()
		return
	}
	limpo, decisao := decideCopia(true, texto, err)
	if decisao == copiaTexto {
		// WHY pendente e não escrever aqui: o clipboard do Gio só recebe o comando dentro de um
		// quadro (src.Execute no layout). Guardar o texto sob e.mu e pedir um quadro cumpre isso.
		e.copiaPendente = limpo
		e.w.Invalidate()
	}
	e.mu.Unlock()
	if decisao == copiaAviso {
		e.avisaSemTexto()
	}
}

// avisaSemTexto mostra o aviso de Cmd+C sem texto. Chamada sem e.mu, porque Pergunta faz
// dispatch_sync para a main thread, e a main thread pode estar num quadro esperando a trava.
func (e *estado) avisaSemTexto() {
	macbridge.Pergunta(Texto("copia_sem_texto"), Texto("copia_sem_texto_botao"))
}

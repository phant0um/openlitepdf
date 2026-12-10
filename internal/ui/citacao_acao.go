package ui

import (
	"log"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/vault"
)

// copiaCitacaoSelecao começa Cmd+Shift+C sobre a Seleção (AC10.6). Roda no laço de teclas com e.mu
// livre. WHY o campo focado sai antes: com o teclado no campo de busca, a tecla é do campo, como no Cmd+C.
func (e *estado) copiaCitacaoSelecao() {
	e.mu.Lock()
	campoFocado := e.campoFocado
	pagina, quads, gen := e.selPagina, e.selecao, e.geracao
	caminho := e.caminhoDoDocumentoLocked()
	e.mu.Unlock()
	if campoFocado || len(quads) == 0 || caminho == "" {
		return
	}
	go e.leCitacaoSelecao(caminho, pagina, quads, gen)
}

// leCitacaoSelecao lê o texto da Seleção no motor e monta a citação. Roda numa goroutine, fora de
// e.mu. A ordem importa: o stat do vault (vault.Acha) e a leitura do motor acontecem antes da
// trava, e a geração decide se o resultado ainda vale quando a trava volta.
func (e *estado) leCitacaoSelecao(caminho string, pagina int, quads []domain.Quad, gen uint64) {
	raiz, achou := vault.Acha(caminho)
	var texto string
	err := e.rend.Faz(func(eng engine.Engine) error {
		var err error
		texto, err = eng.SelectionText(pagina, quads)
		return err
	})
	if err != nil {
		log.Printf("citação da seleção: %v", err)
	}
	limpo, decisao := decideCopia(true, texto, err)
	if decisao != copiaTexto {
		if decisao == copiaAviso {
			e.avisaSemTexto()
		}
		return
	}
	citacao := montaCitacao(caminho, limpo, "", pagina, raiz, achou)
	e.entregaCitacao(gen, citacao)
}

// copiaCitacaoLinha monta a citação de uma linha do painel (AC10.6, botão "Copiar como citação").
// Roda numa goroutine sem trava: a linha já traz o texto (PanelRow.Texto) e o comentário, então
// não precisa do motor; só o stat do vault é I/O.
func (e *estado) copiaCitacaoLinha(r domain.PanelRow) {
	e.mu.Lock()
	caminho := e.caminhoDoDocumentoLocked()
	gen := e.geracao
	e.mu.Unlock()
	if caminho == "" {
		return
	}
	if r.Texto == "" {
		// WHY aviso e não cópia vazia: nota ou marca sem texto não tem trecho para citar, e o
		// usuário precisa saber que nada foi para o clipboard.
		e.avisaSemTexto()
		return
	}
	raiz, achou := vault.Acha(caminho)
	citacao := montaCitacao(caminho, r.Texto, r.Comment, r.Page, raiz, achou)
	e.entregaCitacao(gen, citacao)
}

// entregaCitacao põe a citação no clipboard pelo mesmo caminho do Cmd+C: guarda o texto sob e.mu e
// pede um quadro, porque o Gio só escreve no clipboard dentro do layout. A geração descarta a
// citação se o documento mudou no meio.
func (e *estado) entregaCitacao(gen uint64, texto string) {
	e.mu.Lock()
	if e.geracao != gen {
		e.mu.Unlock()
		return
	}
	e.copiaPendente = texto
	e.w.Invalidate()
	e.mu.Unlock()
}

// caminhoDoDocumentoLocked devolve o caminho do PDF aberto, ou vazio sem documento. Chamada com
// e.mu preso; não trava nada.
func (e *estado) caminhoDoDocumentoLocked() string {
	if e.anota == nil || e.anota.grav == nil {
		return ""
	}
	return e.anota.grav.Caminho
}

package ui

import (
	"log"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/readstate"
	"openlitepdf/internal/store"
)

// saltaParaLocked é o ponto único de salto da tela: sumário, busca e link passam por aqui. Empilha a
// posição de origem e depois rola até o destino. WHY um caminho só: três rolagens soltas podiam
// empilhar em um caso e esquecer no outro, e a volta deixaria de ser confiável.
// Salto que não muda a posição não empilha: Cmd+[ teria de ser apertado à toa para voltar a lugar
// nenhum. Chamada com e.mu travado.
func (e *estado) saltaParaLocked(p domain.Position) {
	m := e.modelo
	if m == nil {
		return
	}
	antes := m.Posicao()
	m.AplicaPosicao(p)
	if m.Posicao() == antes {
		return
	}
	// WHY empilhar a origem depois de aplicar o destino: Jump limpa o ramo de avançar, e a origem é
	// o `antes` já lido, então a ordem não muda o que fica guardado.
	e.nav.Jump(antes)
}

// voltaOuAvancaLocked executa Cmd+[ (volta) e Cmd+] (avança). Sem posição na pilha, não faz nada.
// Chamada com e.mu travado.
func (e *estado) voltaOuAvancaLocked(volta bool) {
	m := e.modelo
	if m == nil {
		return
	}
	atual := m.Posicao()
	var p domain.Position
	var ok bool
	if volta {
		p, ok = e.nav.Back(atual)
	} else {
		p, ok = e.nav.Forward(atual)
	}
	if ok {
		m.AplicaPosicao(p)
	}
}

// posicaoAtualLocked devolve o caminho do Documento aberto e onde a leitura está. Chamada com e.mu
// travado. Devolve falso sem documento: não há o que gravar.
func (e *estado) posicaoAtualLocked() (string, domain.Position, bool) {
	if e.anota == nil || e.modelo == nil {
		return "", domain.Position{}, false
	}
	p := e.modelo.Posicao()
	return e.anota.grav.Caminho, p, p.Valid()
}

// guardaPosicao grava a posição do Documento aberto no estado de leitura. Usado ao trocar de
// documento e ao fechar ou sair. WHY o I/O fica fora de e.mu: gravar o arquivo com a trava presa
// travaria o laço de quadros; o snapshot da posição é lido sob a trava e a gravação roda depois.
// Erro vai ao log, não ao usuário: perder a posição não é motivo para travar o fechamento.
func (e *estado) guardaPosicao() {
	if e.leitura == nil {
		return
	}
	e.mu.Lock()
	caminho, p, ok := e.posicaoAtualLocked()
	e.mu.Unlock()
	if !ok {
		return
	}
	chave, err := store.Canonical(caminho)
	if err != nil {
		log.Printf("posição de leitura: %v", err)
		return
	}
	if err := e.leitura.Put(chave, p, time.Now()); err != nil {
		log.Printf("posição de leitura: %v", err)
	}
}

// lePosicaoDoDocumento devolve a posição guardada do arquivo, se houver e for válida. Roda fora de
// e.mu: lê o disco. Sem loja, ou com estado ausente ou corrompido, devolve falso e a abertura fica na
// Página 1, que é o comportamento de estado corrompido do AC9.7(a).
func (e *estado) lePosicaoDoDocumento(caminho string) (domain.Position, bool) {
	if e.leitura == nil {
		return domain.Position{}, false
	}
	chave, err := store.Canonical(caminho)
	if err != nil {
		return domain.Position{}, false
	}
	return e.leitura.Get(chave)
}

// abreLeituraDoDisco monta a loja no caminho padrão da constitution §5. Falha vira aviso no log e a
// janela segue sem posição de leitura; o app não deve deixar de abrir por causa do estado.
func abreLeituraDoDisco() *readstate.Store {
	p, err := readstate.DefaultPath()
	if err != nil {
		log.Printf("posição de leitura desligada: %v", err)
		return nil
	}
	return readstate.Open(p)
}

package edicao

import (
	"context"
	"errors"
	"reflect"

	"openlitepdf/internal/domain"
)

// Ferramenta é o que o arrasto ou o clique faz. Começa em 1 pelo mesmo motivo de AnnotType: o zero
// value não pode virar uma ferramenta válida sem querer.
type Ferramenta int

const (
	FerramentaSelecao Ferramenta = iota + 1
	FerramentaHighlight
	FerramentaUnderline
	FerramentaNota
)

// ErrFerramenta é o erro de uma ferramenta fora das quatro conhecidas.
var ErrFerramenta = errors.New("ferramenta desconhecida")

// ErrIndicePendencia é o erro de remover uma pendência que não é criação: índice fora da lista ou
// uma exclusão, que se desfaz com Desfaz.
var ErrIndicePendencia = errors.New("essa pendência não pode ser removida direto")

// ErrSemDuplicataPendente é o erro de confirmar ou cancelar quando nenhum save parou numa duplicata.
var ErrSemDuplicataPendente = errors.New("nenhuma duplicata aguarda confirmação")

// Pedido é o que o editor manda gravar: uma anotação e se a duplicata pode ser gravada mesmo
// assim. É o mesmo par que a CLI recebe como flag, --allow-duplicate.
type Pedido struct {
	Anotacao       domain.Annotation
	AllowDuplicate bool
}

// Resposta é o que volta de uma gravação. Duplicata = true quer dizer que nada foi gravado porque
// a anotação já existe visível (ADR 0005); o editor então pede confirmação ao usuário.
type Resposta struct {
	Duplicata bool
}

// Gravador é a porta de gravação. A janela (ETAPA 2) implementa com store.Saver; o teste usa um
// stub. WHY porta: o editor não pode fazer I/O (constitution §2), e a regra de duplicata fica
// testável sem o PDFium nem o worker.
type Gravador interface {
	Grava(ctx context.Context, p Pedido) (Resposta, error)
}

// Resultado descreve o que um Salvar fez. Gravadas conta as anotações que saíram da pendência.
// AguardaDuplicata = true quer dizer que o save parou na primeira anotação duplicada, que continua
// pendente e espera "Anotar mesmo assim" ou cancelamento.
type Resultado struct {
	Gravadas         int
	AguardaDuplicata bool
}

// Decisao diz o que o Fechar faz antes de fechar de fato.
type Decisao int

const (
	DecisaoFechar Decisao = iota + 1
	DecisaoPerguntar
)

// Escolha é a resposta à pergunta ao fechar com alteração não salva (AC8.4).
type Escolha int

const (
	EscolhaSalvar Escolha = iota + 1
	EscolhaDescartar
	EscolhaCancelar
)

// ErrSalvandoEmAndamento é o erro de salvar de novo, ou de responder à pergunta de fechar com
// Descartar, enquanto um Grava está rodando fora da trava. WHY erro e não fila: o save em curso já
// tem a anotação da frente nas mãos; um segundo save gravaria a mesma coisa duas vezes.
var ErrSalvandoEmAndamento = errors.New("há um salvamento em andamento")

// ErrPendenciaMudou é o erro de registrar a resposta de um Grava quando a frente da pendência não é
// mais a anotação que foi gravada. Não deveria acontecer: enquanto gravando, Desfaz e Refaz são
// recusados e Adiciona só põe no fim. Existe para o bug aparecer alto em vez de gravar a errada.
var ErrPendenciaMudou = errors.New("a pendência mudou durante o salvamento")

// Editor guarda as anotações pendentes e a ferramenta ativa. Não é seguro para uso concorrente:
// a janela chama tudo sob e.mu. O Grava, que é I/O lento, roda FORA de e.mu; por isso o save é
// partido em IniciaSalvar (sob a trava) e RegistraSalvar (sob a trava de novo), e o Editor marca
// o meio do caminho com gravando.
type Editor struct {
	pilha      domain.EditStack
	ferramenta Ferramenta
	// aguarda é a anotação parada numa duplicata. nil quando nenhum save está esperando.
	aguarda *domain.Annotation
	// confirmada vale só para a anotação de aguarda: foi confirmada com "Anotar mesmo assim" e o
	// próximo Grava dela sai com AllowDuplicate. Zera depois de gravar ou cancelar.
	confirmada bool
	// gravando fica true entre IniciaSalvar e RegistraSalvar: a anotação da frente está com o Grava,
	// fora da trava. Enquanto isso, Desfaz, Refaz, Descarta e um novo save são recusados, porque
	// mexeriam na frente da fila que está sendo gravada. Adiciona é permitido: a anotação nova entra
	// no fim e o mesmo laço de save a grava depois.
	gravando bool
}

// NovoEditor devolve um editor sem pendências, com a seleção como ferramenta inicial.
func NovoEditor() *Editor {
	return &Editor{ferramenta: FerramentaSelecao}
}

// Ferramenta devolve a ferramenta ativa.
func (e *Editor) Ferramenta() Ferramenta { return e.ferramenta }

// DefineFerramenta troca a ferramenta. Ferramenta fora das conhecidas é erro e a troca não acontece.
func (e *Editor) DefineFerramenta(f Ferramenta) error {
	switch f {
	case FerramentaSelecao, FerramentaHighlight, FerramentaUnderline, FerramentaNota:
		e.ferramenta = f
		return nil
	}
	return ErrFerramenta
}

// Editado diz se há anotação pendente. É o estado da marca de não salvo na janela (AC8.4).
func (e *Editor) Editado() bool { return e.pilha.Dirty() }

// Pendentes devolve as anotações pendentes, em ordem de criação, em cópia.
func (e *Editor) Pendentes() []domain.Annotation { return e.pilha.Items() }

// AguardaDuplicata devolve a anotação parada numa duplicata, se houver.
func (e *Editor) AguardaDuplicata() (domain.Annotation, bool) {
	if e.aguarda == nil {
		return domain.Annotation{}, false
	}
	return *e.aguarda, true
}

// Adiciona põe uma anotação na pendência depois de validar contra a página. Anotação inválida
// (quad fora do MediaBox, página fora do intervalo, texto vazio) é recusada e a pilha não muda:
// WHY validar aqui e não só no worker: o usuário vê o erro no momento do gesto, e não só no Salvar.
func (e *Editor) Adiciona(a domain.Annotation, paginas int, media domain.Rect) error {
	if err := a.Validate(paginas, media); err != nil {
		return err
	}
	return e.pilha.Push(a)
}

// Exclui põe na pendência a exclusão de uma anotação que já está no arquivo (AC19.4). Entra na mesma
// pilha de desfazer da criação, então Desfaz a tira de volta. Nada muda no disco até Salvar. WHY não
// valida a anotação de novo: ela veio do próprio arquivo, e a chave (página, tipo, quads, texto) é a
// que o worker procura. Recusada enquanto um Grava roda, pelo mesmo motivo de Adiciona.
func (e *Editor) Exclui(a domain.Annotation) error {
	if e.gravando {
		return ErrSalvandoEmAndamento
	}
	a.Excluir = true
	return e.pilha.Push(a)
}

// RemovePendente tira da pendência a criação de índice i, que ainda não foi salva (AC19.7). É recusado
// para uma exclusão: essa já é uma mudança registrada, e o jeito de desfazê-la é o Desfaz. WHY não entra
// no desfazer: a criação nunca chegou ao arquivo, então tirá-la é só deixar de gravar.
func (e *Editor) RemovePendente(i int) error {
	if e.gravando {
		return ErrSalvandoEmAndamento
	}
	items := e.pilha.Items()
	if i < 0 || i >= len(items) || items[i].Excluir {
		return ErrIndicePendencia
	}
	// WHY limpar a parada de duplicata: se a anotação removida era a que aguardava confirmação, a
	// confirmação não pode sobrar para a próxima da fila.
	if e.aguarda != nil && reflect.DeepEqual(*e.aguarda, items[i]) {
		e.aguarda = nil
		e.confirmada = false
	}
	e.pilha.RemoveAt(i)
	return nil
}

// Desfaz e Refaz trocam a última mudança de pendência, como na pilha de edição. Recusados enquanto
// um Grava roda: a anotação da frente já saiu para o disco, e desfazer agora mexeria nela.
func (e *Editor) Desfaz() bool {
	if e.gravando {
		return false
	}
	return e.pilha.Undo()
}

// PodeDesfazer diz se Desfaz teria efeito agora. Falso enquanto grava, pelo mesmo motivo de Desfaz
// recusar: o botão não pode acender para um clique que o editor vai ignorar.
func (e *Editor) PodeDesfazer() bool { return !e.gravando && e.pilha.PodeDesfazer() }

// PodeRefazer diz se Refaz teria efeito agora. Falso enquanto grava, pelo mesmo motivo de PodeDesfazer.
func (e *Editor) PodeRefazer() bool { return !e.gravando && e.pilha.PodeRefazer() }

// Refaz desfaz o último Desfaz. Recusado enquanto gravando, pelo mesmo motivo de Desfaz.
func (e *Editor) Refaz() bool {
	if e.gravando {
		return false
	}
	return e.pilha.Redo()
}

// IniciaSalvar é a primeira metade de um save: devolve o pedido da anotação da frente e marca
// gravando. Quem chama grava o pedido FORA da trava e devolve a resposta a RegistraSalvar.
// Sem pendência, o save termina aqui (Saved zera o ramo de refazer, AC9.1) e ok = false.
// Segundo save enquanto o primeiro grava é recusado com ErrSalvandoEmAndamento.
// WHY o pedido sai com AllowDuplicate só se a duplicata foi confirmada: sem confirmação o save
// repetido ainda pergunta, não grava em silêncio.
func (e *Editor) IniciaSalvar() (Pedido, bool, error) {
	if e.gravando {
		return Pedido{}, false, ErrSalvandoEmAndamento
	}
	a, ok := e.primeira()
	if !ok {
		// WHY Saved aqui: sem pendência sobrando, o save terminou e o ramo de refazer não tem
		// mais anotação a que valer (AC9.1: salvar zera a pilha). Parar no meio (duplicata ou
		// erro) não chega a este ponto, então o refazer continua valendo enquanto há pendência.
		e.pilha.Saved()
		return Pedido{}, false, nil
	}
	e.gravando = true
	return Pedido{Anotacao: a, AllowDuplicate: e.confirmada && e.aguarda != nil}, true, nil
}

// RegistraSalvar é a segunda metade: recebe a resposta do Grava de p e a aplica. Devolve
// duplicata = true quando o save deve parar e perguntar; a anotação fica pendente. Erro de Grava
// também deixa a anotação pendente e nada mais muda. WHY conferir a frente: a anotação gravada tem
// de ser a que ainda está na frente, senão Consumir tiraria a errada da pendência.
func (e *Editor) RegistraSalvar(p Pedido, r Resposta, errGrava error) (duplicata bool, err error) {
	e.gravando = false
	if errGrava != nil {
		return false, errGrava
	}
	a, ok := e.primeira()
	if !ok || !reflect.DeepEqual(a, p.Anotacao) {
		return false, ErrPendenciaMudou
	}
	if r.Duplicata {
		e.aguarda = &a
		return true, nil
	}
	e.pilha.Consumir()
	e.aguarda = nil
	e.confirmada = false
	return false, nil
}

// Salvar grava as pendências uma a uma, na ordem de criação, sem soltar o Editor: é o caminho
// inteiro de IniciaSalvar, Grava e RegistraSalvar seguido, para quem não tem trava. Para no primeiro
// erro (a anotação volta a ser pendente e nenhuma parte do que falta é gravada) e na primeira
// duplicata (a anotação fica pendente, esperando confirmação).
func (e *Editor) Salvar(ctx context.Context, g Gravador) (Resultado, error) {
	var res Resultado
	for {
		p, ok, err := e.IniciaSalvar()
		if err != nil {
			return res, err
		}
		if !ok {
			return res, nil
		}
		r, errGrava := g.Grava(ctx, p)
		dup, err := e.RegistraSalvar(p, r, errGrava)
		if err != nil {
			return res, err
		}
		if dup {
			res.AguardaDuplicata = true
			return res, nil
		}
		res.Gravadas++
	}
}

// Confirma responde "Anotar mesmo assim" sem gravar: marca a duplicata parada para sair com
// AllowDuplicate no próximo IniciaSalvar. WHY separado: a janela confirma na trava e grava fora dela.
func (e *Editor) Confirma() error {
	if e.gravando {
		return ErrSalvandoEmAndamento
	}
	if e.aguarda == nil {
		return ErrSemDuplicataPendente
	}
	e.confirmada = true
	return nil
}

// ConfirmaDuplicata responde "Anotar mesmo assim": a anotação parada grava com AllowDuplicate,
// e o save segue com as próximas sem essa permissão. Sem duplicata pendente, é erro e nada é gravado.
func (e *Editor) ConfirmaDuplicata(ctx context.Context, g Gravador) (Resultado, error) {
	if err := e.Confirma(); err != nil {
		return Resultado{}, err
	}
	return e.Salvar(ctx, g)
}

// CancelaDuplicata desiste da anotação parada. Ela continua pendente, e nada é gravado.
func (e *Editor) CancelaDuplicata() {
	e.aguarda = nil
	e.confirmada = false
}

// primeira devolve a anotação mais antiga da pendência sem tirá-la.
func (e *Editor) primeira() (domain.Annotation, bool) {
	items := e.pilha.Items()
	if len(items) == 0 {
		return domain.Annotation{}, false
	}
	return items[0], true
}

// AoFechar decide se a janela fecha direto ou pergunta. Sem pendência, fecha; com pendência,
// pergunta Salvar, Descartar ou Cancelar (AC8.4). WHY a decisão é função e não efeito: a janela
// só mostra o diálogo quando recebe Perguntar, e o teste prova o caso sem janela.
func (e *Editor) AoFechar() Decisao {
	if e.Editado() {
		return DecisaoPerguntar
	}
	return DecisaoFechar
}

// Responde aplica a escolha da pergunta ao fechar e diz se a janela pode fechar. Salvar fecha só
// se tudo foi gravado: uma duplicata ou um erro mantém a janela aberta, para o usuário ver o aviso.
// Descartar joga as pendências fora sem gravar. Cancelar não muda nada.
func (e *Editor) Responde(ctx context.Context, g Gravador, esc Escolha) (fecha bool, err error) {
	// WHY recusa Descartar durante um save: descartar zeraria a pendência que o Grava em curso ainda
	// não registrou, e o RegistraSalvar falharia. Cancelar não mexe em nada, então passa.
	if e.gravando && esc != EscolhaCancelar {
		return false, ErrSalvandoEmAndamento
	}
	switch esc {
	case EscolhaSalvar:
		res, err := e.Salvar(ctx, g)
		if err != nil {
			return false, err
		}
		return !res.AguardaDuplicata && !e.Editado(), nil
	case EscolhaDescartar:
		e.pilha.Descarta()
		e.CancelaDuplicata()
		return true, nil
	case EscolhaCancelar:
		return false, nil
	}
	return false, errors.New("escolha desconhecida")
}

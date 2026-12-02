package edicao

import (
	"context"
	"errors"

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

// Editor guarda as anotações pendentes e a ferramenta ativa. Não é seguro para uso concorrente:
// a janela chama tudo da goroutine da UI, como o Modelo.
type Editor struct {
	pilha      domain.EditStack
	ferramenta Ferramenta
	// aguarda é a anotação parada numa duplicata. nil quando nenhum save está esperando.
	aguarda *domain.Annotation
	// confirmada vale só para a anotação de aguarda: foi confirmada com "Anotar mesmo assim" e o
	// próximo Grava dela sai com AllowDuplicate. Zera depois de gravar ou cancelar.
	confirmada bool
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

// Desfaz e Refaz trocam a última mudança de pendência, como na pilha de edição.
func (e *Editor) Desfaz() bool { return e.pilha.Undo() }

// Refaz desfaz o último Desfaz.
func (e *Editor) Refaz() bool { return e.pilha.Redo() }

// Salvar grava as pendências uma a uma, na ordem de criação. Para no primeiro erro (a anotação
// volta a ser pendente e nenhuma parte do que falta é gravada) e na primeira duplicata (a anotação
// fica pendente, esperando confirmação). Sem confirmação, a duplicata nunca sai com
// AllowDuplicate: o save repetido ainda pergunta, não grava em silêncio.
func (e *Editor) Salvar(ctx context.Context, g Gravador) (Resultado, error) {
	var res Resultado
	for {
		a, ok := e.primeira()
		if !ok {
			// WHY Saved aqui: sem pendência sobrando, o save terminou e o ramo de refazer não tem
			// mais anotação a que valer (AC9.1: salvar zera a pilha). Parar no meio (duplicata ou
			// erro) não chega a este ponto, então o refazer continua valendo enquanto há pendência.
			e.pilha.Saved()
			return res, nil
		}
		permitir := e.confirmada && e.aguarda != nil
		r, err := g.Grava(ctx, Pedido{Anotacao: a, AllowDuplicate: permitir})
		if err != nil {
			return res, err
		}
		if r.Duplicata {
			e.aguarda = &a
			res.AguardaDuplicata = true
			return res, nil
		}
		e.pilha.Consumir()
		e.aguarda = nil
		e.confirmada = false
		res.Gravadas++
	}
}

// ConfirmaDuplicata responde "Anotar mesmo assim": a anotação parada grava com AllowDuplicate,
// e o save segue com as próximas sem essa permissão. Sem duplicata pendente, é erro e nada é gravado.
func (e *Editor) ConfirmaDuplicata(ctx context.Context, g Gravador) (Resultado, error) {
	if e.aguarda == nil {
		return Resultado{}, ErrSemDuplicataPendente
	}
	e.confirmada = true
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

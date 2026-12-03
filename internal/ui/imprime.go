package ui

import (
	"context"
	"errors"
	"image"
	"log"
	"math"
	"path/filepath"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/ui/macbridge"
)

// Impressão (AC8.7, ADR 0008). A decisão e o fluxo ficam aqui em Go puro, com portas injetadas, para
// o teste provar a ordem (salvar antes de mandar página ao painel) sem AppKit nem motor.

// decisaoImprime é o que Cmd+P faz antes de qualquer página sair. Começa em 1 pelo mesmo motivo de
// decisaoCopia: o zero value não pode parecer uma decisão.
type decisaoImprime int

const (
	// imprimeDireto: nada pendente, o arquivo já é o que está na tela; o painel abre na hora.
	imprimeDireto decisaoImprime = iota + 1
	// perguntaSalvar: há alteração não salva; antes do painel, a pessoa escolhe salvar ou cancelar.
	perguntaSalvar
)

// decidePrint é a decisão pura de Cmd+P. Com alteração pendente, a impressão não pode sair do arquivo
// gravado sem que a pessoa saiba, então pergunta antes de qualquer página ir ao painel (AC8.7b).
// WHY só a flag e não o documento: a regra não depende do conteúdo, e quem chama já sabe se há
// pendência (Editado) sob a trava.
func decidePrint(pendentes bool) decisaoImprime {
	if pendentes {
		return perguntaSalvar
	}
	return imprimeDireto
}

// Impressora é a porta para o painel nativo. No macOS é macbridge.Imprime; a janela a guarda no
// estado, para o teste poder trocar por um fake sem AppKit. WHY função e não interface: a porta tem
// um único método e nenhum estado próprio; uma função basta e o fake fica numa linha.
type Impressora func(titulo string, paginas []macbridge.Tamanho, desenha macbridge.Desenho) error

// errNaoImprimiu marca os caminhos em que o usuário ou um passo anterior já deu o aviso (Cancelar,
// falha de save). Quem chama não mostra mais nada por cima disso.
var errNaoImprimiu = errors.New("impressão não iniciada")

// portasImprime são as chamadas que o fluxo faz, injetadas: a pergunta, o save e o envio ao painel.
// WHY portas: o teste (AC8.7b) troca cada uma por um fake que grava a ordem, e prova que nenhuma
// página chega ao painel antes do save.
type portasImprime struct {
	// Pergunta devolve 0 para "Salvar e imprimir"; qualquer outro valor é cancelar.
	Pergunta func() int
	// Salva grava as pendências, recarrega o motor e diz se o arquivo ficou igual à tela.
	Salva func() bool
	// Imprime manda o job ao painel nativo.
	Imprime func() error
}

// fluxoImprime aplica a decisão. Imprime só roda quando não há pendência, ou quando o save deu certo.
// Cancelar e falha de save devolvem errNaoImprimiu: nada foi impresso e nada precisa de aviso novo.
func fluxoImprime(pendentes bool, p portasImprime) error {
	if decidePrint(pendentes) == imprimeDireto {
		return p.Imprime()
	}
	if p.Pergunta() != 0 {
		return errNaoImprimiu
	}
	if !p.Salva() {
		return errNaoImprimiu
	}
	return p.Imprime()
}

// tamanhosDasPaginas converte o MediaBox de cada página em pontos, com a rotação aplicada. WHY aqui e
// não no macbridge: a regra de rotação é do PDF, e o macbridge só recebe números prontos (espelha
// printPixelSize do motor).
func tamanhosDasPaginas(infos []engine.PageInfo) []macbridge.Tamanho {
	out := make([]macbridge.Tamanho, 0, len(infos))
	for _, info := range infos {
		w := math.Abs(info.MediaBox.X1 - info.MediaBox.X0)
		h := math.Abs(info.MediaBox.Y1 - info.MediaBox.Y0)
		if info.Rotation == 90 || info.Rotation == 270 {
			w, h = h, w
		}
		out = append(out, macbridge.Tamanho{W: w, H: h})
	}
	return out
}

// perguntaSalvarImprime mostra a pergunta de Cmd+P. Roda fora de e.mu: Pergunta faz dispatch_sync
// para a main thread, pelo mesmo motivo de perguntaTroca.
func perguntaSalvarImprime() int {
	return macbridge.Pergunta(Texto("imprime_pergunta"), Texto("botao_salvar_imprimir"), Texto("troca_cancelar"))
}

// tentaImprimir é Cmd+P e o item de menu. Roda numa goroutine. HOW: e.mu só lê a pendência; o fluxo,
// o save e o painel rodam fora da trava. imprimindo impede dois Cmd+P sobre o mesmo documento.
func (e *estado) tentaImprimir() {
	if !e.imprimindo.CompareAndSwap(false, true) {
		return
	}
	defer e.imprimindo.Store(false)
	e.mu.Lock()
	a := e.anota
	pendentes := a != nil && a.ed.Editado()
	e.mu.Unlock()
	if a == nil {
		return
	}
	err := fluxoImprime(pendentes, portasImprime{
		Pergunta: perguntaSalvarImprime,
		Salva:    e.salvaParaImprimir,
		Imprime:  e.imprimeSalvo,
	})
	if err == nil || errors.Is(err, errNaoImprimiu) {
		return
	}
	log.Printf("imprimir: %v", err)
	macbridge.Pergunta(Texto("imprime_falhou"), Texto("imprime_falhou_botao"))
}

// salvaParaImprimir grava antes de imprimir: o papel tem de bater com o arquivo (ADR 0008). Devolve
// falso se o save não deixou o documento limpo (falha, ou duplicata cancelada que deixa a anotação
// pendente), se o motor não recarregou, ou se um Cmd+S já está correndo. WHY o salvando: dois saves
// simultâneos disputariam o mesmo arquivo; quem perde não imprime.
func (e *estado) salvaParaImprimir() bool {
	if !e.salvando.CompareAndSwap(false, true) {
		return false
	}
	defer e.salvando.Store(false)
	e.mu.Lock()
	a := e.anota
	e.mu.Unlock()
	if a == nil {
		return false
	}
	ok, err := e.gravaPendentes(a)
	e.w.Invalidate()
	if err != nil {
		log.Printf("salvar para imprimir: %v", err)
		macbridge.Pergunta(textoErro(err), Texto("salvar_falhou_botao"))
		return false
	}
	if !ok {
		return false
	}
	// WHY recarrega aqui e não em goroutine: o painel de impressão rasteriza pelo motor. Se o motor
	// ainda tivesse os bytes de antes do save, as anotações gravadas sumiriam do papel.
	if err := e.recarregaMotor(); err != nil {
		log.Printf("recarregar para imprimir: %v", err)
		macbridge.Pergunta(Texto("imprime_falhou"), Texto("imprime_falhou_botao"))
		return false
	}
	go e.atualizaPainel()
	return true
}

// imprimeSalvo monta as páginas e entrega o job à porta de impressão. A geração é lida depois do
// save (que a pode ter mudado com o recarregamento), e cada página confere se o documento ainda é o
// mesmo antes de renderizar: um documento trocado no meio do painel não vira páginas do outro.
func (e *estado) imprimeSalvo() error {
	e.mu.Lock()
	a := e.anota
	gen := e.geracao
	var paginas []macbridge.Tamanho
	if a != nil {
		paginas = tamanhosDasPaginas(a.infos)
	}
	e.mu.Unlock()
	if a == nil {
		return errNaoImprimiu
	}
	return e.impressora(filepath.Base(a.grav.Caminho), paginas, e.rasterizaParaImpressao(gen))
}

// rasterizaParaImpressao devolve o desenho de uma página para a ponte. Roda na main thread, dentro do
// painel, por isso pega e.mu só para ler a geração (a trava nunca fica presa esperando a main thread)
// e manda o render pela fila do motor com as flags de impressão (ADR 0008): anotações no papel e
// escala de PrintDPI, que o motor reduz para caber no teto de 64 MP. O prazo de 5 s por página é o
// do próprio RenderPage.
func (e *estado) rasterizaParaImpressao(gen uint64) macbridge.Desenho {
	return func(pagina int) (macbridge.Raster, bool) {
		e.mu.Lock()
		atual := e.geracao
		e.mu.Unlock()
		if atual != gen {
			return macbridge.Raster{}, false
		}
		var img *image.RGBA
		err := e.rend.Faz(func(eng engine.Engine) error {
			var err error
			img, err = eng.RenderPage(context.Background(), pagina, engine.RenderOptions{
				Scale:       domain.PrintScale,
				Annotations: true,
				Print:       true,
			})
			return err
		})
		if err != nil {
			log.Printf("imprimir página %d: %v", pagina, err)
			return macbridge.Raster{}, false
		}
		return macbridge.Raster{W: img.Bounds().Dx(), H: img.Bounds().Dy(), RGBA: img.Pix}, true
	}
}

// acaoHabilitada decide se o item de menu da ação fica ativo. Imprimir sem documento não tem o
// que imprimir, então o item fica cinza e o Cmd+P não dispara. WHY só Imprimir: as outras ações
// sem documento já são no-op silencioso ou abrem algo (Abrir), e apagar o menu inteiro esconderia
// atalhos que a pessoa usa para descobrir o app.
func acaoHabilitada(a domain.Action, temDocumento bool) bool {
	if a == domain.ActPrint {
		return temDocumento
	}
	return true
}

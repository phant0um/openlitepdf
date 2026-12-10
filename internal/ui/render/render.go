// Package render dá um dono único ao motor de PDF dentro da UI. Uma goroutine executa
// todas as chamadas ao motor, uma por vez, e a janela só enfileira pedidos.
//
// WHY uma goroutine só: o motor não é concorrente. Duas chamadas ao PDFium em paralelo
// corrompem o estado do documento; a serialização não é otimização, é a condição de
// correção. A janela (thread do Gio) nunca toca o motor, só lê o cache e pede.
package render

import (
	"context"
	"image"
	"sort"
	"strings"
	"sync"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/pagecache"
)

// Chave identifica uma página renderizada na escala atual, igual à chave do cache.
type Chave = pagecache.Key

// trabalho é uma tarefa da fila. Tudo que toca o motor entra como trabalho, render
// e abertura incluídos, para que a serialização valha para o motor inteiro.
type trabalho struct {
	ctx     context.Context
	cancela context.CancelFunc
	chave   *Chave // nil para trabalho que não é render (abrir, ler infos)
	// vizinha diz se o trabalho é de página ao lado da visível (AC12.1). WHY marcar: o laço escolhe
	// pela prioridade e Imagem precisa saber quem cancelar; uma vizinha nunca pode cancelar a visível.
	vizinha bool
	executa func(ctx context.Context, eng engine.Engine)
}

// Renderer é o dono do motor. O zero value não funciona; use Novo.
type Renderer struct {
	cache *pagecache.Cache[*image.RGBA]
	avisa func() // chamado depois de cada página pronta; a janela faz Invalidate

	mu sync.Mutex
	// fila guarda os renders visíveis, pedidos por Imagem. WHY fila separada de vizinhas: o laço
	// esvazia esta primeiro, então uma página na tela nunca espera atrás de uma vizinha.
	fila []*trabalho
	// vizinhas guarda os renders de página ao lado (PreparaVizinha). Só roda quando fila está vazia.
	vizinhas []*trabalho
	// rodando é o trabalho que o laço executa agora. WHY guardar: Imagem precisa saber se há uma
	// vizinha no motor para cancelá-la, e a fila não diz quem está executando.
	rodando *trabalho
	// protegidas são as chaves visíveis agora, vindas de Mantem. WHY guardar aqui: o render de vizinha
	// roda no laço, sem a janela por perto, e precisa saber o que o cache não pode despejar.
	protegidas map[Chave]bool
	emVoo      map[Chave]*trabalho // renders pendentes ou em execução, para não pedir a mesma página duas vezes
	// falhou marca as páginas cujo render deu erro real neste documento. WHY marca: sem ela, Imagem
	// pediria a mesma página a cada quadro e a janela nunca saberia que o render não vai chegar.
	falhou map[Chave]bool
	// esconder são as Anotações gravadas que o render não pinta (exclusão pendente, AC19.3), e
	// assinatura é a forma canônica delas, para Esconde saber se a lista mudou sem comparar campo a campo.
	// versao sobe a cada mudança: um render que começou com a lista velha não grava a imagem no cache.
	esconder   []domain.KeyFields
	assinatura string
	versao     uint64
	acorda     chan struct{} // sinal de um item: buffer 1, para o envio nunca bloquear a janela
	fecha      chan struct{}
	pronto     chan struct{} // fechado quando o dono sai do laço

	eng engine.Engine
}

// Novo cria o renderer e sobe a goroutine dona. eng pode ser nil: a abertura entra como
// trabalho depois, pela Faz, e é o primeiro a usar o motor.
func Novo(cache *pagecache.Cache[*image.RGBA], avisa func()) *Renderer {
	r := &Renderer{
		cache:  cache,
		avisa:  avisa,
		emVoo:  map[Chave]*trabalho{},
		falhou: map[Chave]bool{},
		acorda: make(chan struct{}, 1),
		fecha:  make(chan struct{}),
		pronto: make(chan struct{}),
	}
	go r.laco()
	return r
}

// laco é o único lugar que chama o motor. Pega um trabalho por vez e roda até a fila
// esvaziar. WHY o laço sai na fecha e não por ctx: o motor precisa ser fechado por quem
// o dono, na ordem certa, e não pelo cancelamento de um pedido de página.
func (r *Renderer) laco() {
	defer close(r.pronto)
	for {
		select {
		case <-r.fecha:
			return
		case <-r.acorda:
		}
		for {
			t := r.proximo()
			if t == nil {
				break
			}
			r.roda(t)
		}
	}
}

// roda executa um trabalho. Pedido cancelado antes de começar é descartado sem tocar no
// motor, porque a página já saiu da tela e não há razão para gastar a rasterização.
func (r *Renderer) roda(t *trabalho) {
	defer t.cancela()
	if t.ctx.Err() == nil {
		t.executa(t.ctx, r.eng)
	}
	r.mu.Lock()
	r.rodando = nil
	// WHY comparar com t: a vizinha cancelada pode ter sido substituída no emVoo por um pedido visível
	// da mesma página. Apagar sem checar removeria o visível, e a página nunca mais seria pedida.
	if t.chave != nil && r.emVoo[*t.chave] == t {
		delete(r.emVoo, *t.chave)
	}
	r.mu.Unlock()
	if t.chave != nil {
		r.avisa()
	}
}

// proximo tira o próximo item da fila: visível primeiro, vizinha só quando não há visível.
// Devolve nil quando as duas estão vazias. WHY a prioridade fica aqui: é o único ponto que decide
// a ordem do motor, então é onde um visível pode furar as vizinhas.
func (r *Renderer) proximo() *trabalho {
	r.mu.Lock()
	defer r.mu.Unlock()
	var t *trabalho
	switch {
	case len(r.fila) > 0:
		t = r.fila[0]
		r.fila = r.fila[1:]
	case len(r.vizinhas) > 0:
		t = r.vizinhas[0]
		r.vizinhas = r.vizinhas[1:]
	default:
		return nil
	}
	r.rodando = t
	return t
}

// enfileira põe o trabalho na fila e acorda o dono. O envio para o canal é não bloqueante:
// se o sinal já está pendente, o dono vai ver a fila inteira de qualquer jeito.
func (r *Renderer) enfileira(t *trabalho) {
	r.mu.Lock()
	r.fila = append(r.fila, t)
	r.mu.Unlock()
	r.acordaDono()
}

// acordaDono envia o sinal sem bloquear. WHY não bloqueante: quem chama pode estar na thread do Gio.
func (r *Renderer) acordaDono() {
	select {
	case r.acorda <- struct{}{}:
	default:
	}
}

// Faz roda fn no dono do motor, serializado com os renders, e espera o fim. Só para o
// trabalho que precisa de resposta síncrona (abrir, contar páginas); render usa Imagem.
func (r *Renderer) Faz(fn func(eng engine.Engine) error) error {
	done := make(chan error, 1)
	ctx, cancela := context.WithCancel(context.Background())
	r.enfileira(&trabalho{ctx: ctx, cancela: cancela, executa: func(_ context.Context, eng engine.Engine) {
		done <- fn(eng)
	}})
	return <-done
}

// novoRender monta o trabalho de render de uma página. Visível e vizinha usam o mesmo executa:
// a única diferença entre elas é a prioridade, e a regra de falha vale igual para as duas.
func (r *Renderer) novoRender(chave Chave, pagina int, escala float64, vizinha bool) *trabalho {
	ctx, cancela := context.WithCancel(context.Background())
	t := &trabalho{ctx: ctx, cancela: cancela, chave: &chave, vizinha: vizinha}
	t.executa = func(ctx context.Context, eng engine.Engine) {
		r.mu.Lock()
		esconder, versao := r.esconder, r.versao
		r.mu.Unlock()
		img, err := eng.RenderPage(ctx, pagina, engine.RenderOptions{Scale: escala, Annotations: true, Esconder: esconder})
		r.mu.Lock()
		velha := r.versao != versao
		r.mu.Unlock()
		if velha {
			// WHY descartar sem marcar falha: a lista de exclusões mudou durante o render, então esta imagem
			// mostra (ou esconde) a marca errada. Fora do cache, a página é pedida de novo no próximo quadro.
			return
		}
		if err != nil {
			// WHY só marca com contexto vivo: página que sai da tela cancela o próprio render, e marcá-la
			// como falha a deixaria sem imagem até trocar o documento. Vale para vizinha cancelada pela
			// visível (AC12.2): o cancelamento não é erro do motor.
			if ctx.Err() == nil {
				r.mu.Lock()
				r.falhou[chave] = true
				r.mu.Unlock()
			}
			return // página que falha fica com placeholder; o erro não derruba a rolagem
		}
		tamanho := int64(len(img.Pix))
		if !vizinha {
			r.cache.Put(chave, img, tamanho)
			return
		}
		// AC12.3: vizinha nunca despeja página visível. WHY ler protegidas aqui e não na criação: a
		// lista muda a cada quadro, e a visível de agora é a que vale no momento de gravar.
		r.mu.Lock()
		prot := r.protegidas
		r.mu.Unlock()
		// WHY sem repetir: se a recusa acontecer, a página volta a ser pedida quando ficar visível.
		r.cache.PutProtegido(chave, img, tamanho, prot)
	}
	return t
}

// Vizinhas devolve as páginas ao lado de k (k−1 e k+1) que existem em 1..total. Fora desse
// intervalo não há página para rasterizar, então o pedido seria um render jogado fora.
// WHY função pura: a regra de limite é o que os testes protegem, e ela não precisa de motor nem janela.
func Vizinhas(k, total int) []int {
	if k < 1 || k > total {
		return nil
	}
	var out []int
	if k-1 >= 1 {
		out = append(out, k-1)
	}
	if k+1 <= total {
		out = append(out, k+1)
	}
	return out
}

// Imagem devolve a página na escala pedida se ela já está no cache. Se não está, põe o
// render na fila (uma vez só) e devolve false; o aviso chega quando a imagem ficar pronta.
// WHY não bloquear: a janela chama isto a cada frame, e um bloqueio aqui travaria a rolagem.
func (r *Renderer) Imagem(pagina int, escala float64) (*image.RGBA, bool) {
	chave := Chave{Page: pagina, ScaleMilli: int(escala * 1000)}
	if img, ok := r.cache.Get(chave); ok {
		return img, true
	}
	r.mu.Lock()
	// WHY só a visível bloqueia aqui: uma vizinha da mesma página não basta para o pedido, porque o
	// visível precisa de prioridade. Ela é substituída abaixo, não reaproveitada.
	if atual, ja := r.emVoo[chave]; ja && !atual.vizinha {
		r.mu.Unlock()
		return nil, false
	}
	// WHY sair sem pedir: página que já falhou não volta à fila. Erro do motor é determinístico
	// para a mesma página, e repetir a cada quadro só gastaria o motor.
	if r.falhou[chave] {
		r.mu.Unlock()
		return nil, false
	}
	// Vizinha da mesma página: cancela para ela não gravar no cache depois do visível. WHY cancelar
	// e não só deixar na frente: a vizinha pode já estar no motor, e o visível não pode esperar por ela.
	if velha, ja := r.emVoo[chave]; ja {
		velha.cancela()
	}
	t := r.novoRender(chave, pagina, escala, false)
	r.emVoo[chave] = t
	r.fila = append(r.fila, t)
	// AC12.2: pedido visível cancela a vizinha em andamento. WHY só a que está no motor: a vizinha
	// da fila ainda não começou e a prioridade já a põe atrás. Cancelar é não bloqueante, então
	// cabe dentro da trava.
	if r.rodando != nil && r.rodando.vizinha {
		r.rodando.cancela()
	}
	r.mu.Unlock()
	r.acordaDono()
	return nil, false
}

// PreparaVizinha põe o render de uma página ao lado da visível (k−1 ou k+1) na fila de vizinhas.
// Não é chamada por ninguém ainda: T112 faz o agendamento. Não cancela nada: vizinha nunca tira
// trabalho visível do motor (AC12.2). WHY não bloquear também: mesma regra de Imagem.
func (r *Renderer) PreparaVizinha(pagina int, escala float64) {
	chave := Chave{Page: pagina, ScaleMilli: int(escala * 1000)}
	if _, ok := r.cache.Get(chave); ok {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	// WHY sair se já há trabalho: visível ou vizinha da mesma página já está a caminho, e uma segunda
	// cópia só renderizaria duas vezes a mesma página.
	if _, ja := r.emVoo[chave]; ja || r.falhou[chave] {
		return
	}
	t := r.novoRender(chave, pagina, escala, true)
	r.emVoo[chave] = t
	r.vizinhas = append(r.vizinhas, t)
	r.acordaDono()
}

// Falhou diz se o render da página na escala pedida já falhou neste documento. A janela usa isto
// para tirar o indicador de carregando: sem esse aviso, a página ficaria pendente para sempre,
// porque Imagem não a pede de novo.
func (r *Renderer) Falhou(pagina int, escala float64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.falhou[Chave{Page: pagina, ScaleMilli: int(escala * 1000)}]
}

// Mantem cancela os renders visíveis que não estão na lista de páginas visíveis. Chamada a cada
// frame com o conjunto atual: página que saiu da tela deixa de consumir o motor.
// WHY pula as vizinhas: vizinha nunca está na lista de visíveis por definição. Cancelá-la aqui
// anularia todas as vizinhas a cada quadro, antes de o agendamento (T112) conseguir usá-las.
func (r *Renderer) Mantem(visiveis map[Chave]bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// WHY guardar o conjunto: é a lista de chaves que o despejo de vizinha não pode tocar (AC12.3).
	// HOW cópia e não o mapa do chamador: a goroutine do render lê protegidas depois de soltar a
	// trava; se a janela reaproveitasse o mapa no quadro seguinte, seria leitura e escrita
	// concorrentes. A cópia é pequena (só as páginas na tela) e torna o contrato independente do chamador.
	prot := make(map[Chave]bool, len(visiveis))
	for k, v := range visiveis {
		prot[k] = v
	}
	r.protegidas = prot
	for k, t := range r.emVoo {
		if !t.vizinha && !visiveis[k] {
			t.cancela()
		}
	}
}

// Fecha para o dono e fecha o motor dentro da goroutine dona, para o Close também ficar
// serializado com os renders. Depois disto, Imagem e Faz não devem mais ser chamados.
func (r *Renderer) Fecha() {
	_ = r.Faz(func(eng engine.Engine) error {
		if eng != nil {
			return eng.Close()
		}
		return nil
	})
	close(r.fecha)
	<-r.pronto
}

// Abre troca o documento. Roda no dono: fn abre o motor novo, o antigo é fechado e o novo
// só passa a servir depois disso. WHY descartar a fila: um render do documento anterior que
// ainda estivesse na fila rodaria com o motor novo e gravaria uma página errada no cache.
func (r *Renderer) Abre(fn func() (engine.Engine, error)) error {
	return r.Faz(func(_ engine.Engine) error {
		r.descarta()
		eng, err := fn()
		if err != nil {
			return err
		}
		velho := r.eng
		r.eng = eng
		if velho != nil {
			// WHY erro ignorado: o documento novo já abriu; falhar aqui só esconderia a página.
			_ = velho.Close()
		}
		return nil
	})
}

// descarta cancela os renders pendentes e esvazia o cache: tudo isso pertence ao documento anterior.
func (r *Renderer) descarta() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range r.emVoo {
		t.cancela()
	}
	r.emVoo = map[Chave]*trabalho{}
	// WHY zerar: a falha era do documento anterior; o novo tem direito a tentar as mesmas páginas.
	r.falhou = map[Chave]bool{}
	r.fila = nil
	r.vizinhas = nil
	r.cache.Clear()
}

// Esconde troca a lista de Anotações gravadas que o render não pinta (exclusão pendente, AC19.3).
// Chamada a cada quadro pela janela; só age quando a lista muda.
//
// HOW: compara a forma canônica das chaves com a última vista. Mudou: guarda a lista, sobe a versão
// e limpa o cache. WHY limpar o cache inteiro: a imagem guardada tem a marca pintada (ou escondida)
// conforme a lista antiga, e qualquer página pode ter uma exclusão. Excluir é ação rara, e só as
// páginas visíveis voltam a ser renderizadas na hora.
func (r *Renderer) Esconde(chaves []domain.KeyFields) {
	partes := make([]string, len(chaves))
	for i, k := range chaves {
		partes[i] = domain.Canonical(k)
	}
	sort.Strings(partes)
	assinatura := strings.Join(partes, "\n")
	r.mu.Lock()
	if assinatura == r.assinatura {
		r.mu.Unlock()
		return
	}
	r.esconder = append([]domain.KeyFields(nil), chaves...)
	r.assinatura = assinatura
	r.versao++
	r.mu.Unlock()
	r.cache.Clear()
}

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
	"sync"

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
	executa func(ctx context.Context, eng engine.Engine)
}

// Renderer é o dono do motor. O zero value não funciona; use Novo.
type Renderer struct {
	cache *pagecache.Cache[*image.RGBA]
	avisa func() // chamado depois de cada página pronta; a janela faz Invalidate

	mu    sync.Mutex
	fila  []*trabalho
	emVoo map[Chave]*trabalho // renders pendentes ou em execução, para não pedir a mesma página duas vezes
	// falhou marca as páginas cujo render deu erro real neste documento. WHY marca: sem ela, Imagem
	// pediria a mesma página a cada quadro e a janela nunca saberia que o render não vai chegar.
	falhou map[Chave]bool
	acorda chan struct{} // sinal de um item: buffer 1, para o envio nunca bloquear a janela
	fecha  chan struct{}
	pronto chan struct{} // fechado quando o dono sai do laço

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
	if t.chave != nil {
		r.mu.Lock()
		delete(r.emVoo, *t.chave)
		r.mu.Unlock()
		r.avisa()
	}
}

// proximo tira o primeiro item da fila. Devolve nil quando ela está vazia.
func (r *Renderer) proximo() *trabalho {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.fila) == 0 {
		return nil
	}
	t := r.fila[0]
	r.fila = r.fila[1:]
	return t
}

// enfileira põe o trabalho na fila e acorda o dono. O envio para o canal é não bloqueante:
// se o sinal já está pendente, o dono vai ver a fila inteira de qualquer jeito.
func (r *Renderer) enfileira(t *trabalho) {
	r.mu.Lock()
	r.fila = append(r.fila, t)
	r.mu.Unlock()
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

// Imagem devolve a página na escala pedida se ela já está no cache. Se não está, põe o
// render na fila (uma vez só) e devolve false; o aviso chega quando a imagem ficar pronta.
// WHY não bloquear: a janela chama isto a cada frame, e um bloqueio aqui travaria a rolagem.
func (r *Renderer) Imagem(pagina int, escala float64) (*image.RGBA, bool) {
	chave := Chave{Page: pagina, ScaleMilli: int(escala * 1000)}
	if img, ok := r.cache.Get(chave); ok {
		return img, true
	}
	r.mu.Lock()
	if _, ja := r.emVoo[chave]; ja {
		r.mu.Unlock()
		return nil, false
	}
	// WHY sair sem pedir: página que já falhou não volta à fila. Erro do motor é determinístico
	// para a mesma página, e repetir a cada quadro só gastaria o motor.
	if r.falhou[chave] {
		r.mu.Unlock()
		return nil, false
	}
	ctx, cancela := context.WithCancel(context.Background())
	t := &trabalho{ctx: ctx, cancela: cancela, chave: &chave}
	t.executa = func(ctx context.Context, eng engine.Engine) {
		img, err := eng.RenderPage(ctx, pagina, engine.RenderOptions{Scale: escala, Annotations: true})
		if err != nil {
			// WHY só marca com contexto vivo: página que sai da tela cancela o próprio render, e marcá-la
			// como falha a deixaria sem imagem até trocar o documento.
			if ctx.Err() == nil {
				r.mu.Lock()
				r.falhou[chave] = true
				r.mu.Unlock()
			}
			return // página que falha fica com placeholder; o erro não derruba a rolagem
		}
		r.cache.Put(chave, img, int64(len(img.Pix)))
	}
	r.emVoo[chave] = t
	r.fila = append(r.fila, t)
	r.mu.Unlock()
	select {
	case r.acorda <- struct{}{}:
	default:
	}
	return nil, false
}

// Falhou diz se o render da página na escala pedida já falhou neste documento. A janela usa isto
// para tirar o indicador de carregando: sem esse aviso, a página ficaria pendente para sempre,
// porque Imagem não a pede de novo.
func (r *Renderer) Falhou(pagina int, escala float64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.falhou[Chave{Page: pagina, ScaleMilli: int(escala * 1000)}]
}

// Mantem cancela os renders que não estão na lista de páginas visíveis. Chamada a cada
// frame com o conjunto atual: página que saiu da tela deixa de consumir o motor.
func (r *Renderer) Mantem(visiveis map[Chave]bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, t := range r.emVoo {
		if !visiveis[k] {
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
	r.cache.Clear()
}

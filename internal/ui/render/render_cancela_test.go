package render

import (
	"context"
	"image"
	"sync/atomic"
	"testing"
	"time"

	"openlitepdf/internal/engine"
	"openlitepdf/internal/engine/fake"
	"openlitepdf/internal/pagecache"
)

// motorBloqueia segura a primeira chamada de render até o contexto ser cancelado, como um render
// longo que a rolagem deixou para trás. As chamadas seguintes voltam normais, para o teste ver a
// página entrar de novo na fila. WHY contador atômico: o render roda na goroutine dona e o teste
// lê de fora.
type motorBloqueia struct {
	*fake.Fake
	chamadas atomic.Int32
	entrou   chan struct{} // avisa que a primeira chamada começou; buffer 1 para nunca bloquear o motor
}

func (m *motorBloqueia) RenderPage(ctx context.Context, pagina int, opt engine.RenderOptions) (*image.RGBA, error) {
	if m.chamadas.Add(1) == 1 {
		m.entrou <- struct{}{}
		<-ctx.Done()
		// WHY devolver ctx.Err(): é o erro que o motor real devolve quando o pedido é cancelado.
		// Ele precisa chegar ao laço como erro para exercitar o ramo que decide marcar ou não falha.
		return nil, ctx.Err()
	}
	return m.Fake.RenderPage(ctx, pagina, opt)
}

// TestRenderCanceladoNaoViraFalha cobre o ramo `ctx.Err() == nil` de t.executa. Uma página que sai
// da tela cancela o próprio render; esse erro é esperado e não pode marcar a página como falha, senão
// ela ficaria sem imagem até trocar o documento. O teste prova os dois efeitos: sem marca em
// Falhou e Imagem volta a enfileirar a página quando ela reaparece.
func TestRenderCanceladoNaoViraFalha(t *testing.T) {
	motor := &motorBloqueia{Fake: novoFake(1), entrou: make(chan struct{}, 1)}
	// fim recebe o aviso que o dono dá ao fim de cada render com chave. WHY não bloqueante no envio:
	// o dono não pode travar esperando o teste ler o canal.
	fim := make(chan struct{}, 8)
	r := Novo(pagecache.New[*image.RGBA](pagecache.DefaultBudget), func() {
		select {
		case fim <- struct{}{}:
		default:
		}
	})
	defer r.Fecha()
	if err := r.Abre(func() (engine.Engine, error) { return motor, motor.Open(context.Background(), nil) }); err != nil {
		t.Fatalf("definir motor: %v", err)
	}

	r.Imagem(1, 1.0)
	select {
	case <-motor.entrou:
	case <-time.After(5 * time.Second):
		t.Fatal("render da página 1 não chegou ao motor")
	}

	// WHY conjunto vazio: a página 1 saiu da tela. Mantem cancela só os renders fora do conjunto,
	// então este é exatamente o cancelamento que o código trata como não-falha.
	r.Mantem(map[Chave]bool{})
	select {
	case <-fim:
	case <-time.After(5 * time.Second):
		t.Fatal("render cancelado não terminou")
	}

	if r.Falhou(1, 1.0) {
		t.Fatal("render cancelado por Mantem foi marcado como falha; quer não-falha")
	}

	// WHY esperar a imagem: se a página voltou à fila, o segundo render entrega a imagem no cache.
	// Imagem é o caminho real da janela, então é ele que deve reenfileirar.
	prazo := time.Now().Add(5 * time.Second)
	for {
		if _, ok := r.Imagem(1, 1.0); ok {
			break
		}
		if time.Now().After(prazo) {
			t.Fatal("página cancelada não voltou a ser renderizada ao ser pedida de novo")
		}
		time.Sleep(time.Millisecond)
	}
	if n := motor.chamadas.Load(); n != 2 {
		t.Fatalf("RenderPage chamado %d vezes; quer 2 (cancelamento + novo pedido)", n)
	}
}

package store

import (
	"context"
	"errors"
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"

	"openlitepdf/internal/domain"
)

// sinaisDoTeste são os dois sinais que o handler precisa tratar igual. Cada um vira um subteste.
var sinaisDoTeste = []struct {
	nome string
	sig  syscall.Signal
}{
	{"SIGTERM", syscall.SIGTERM},
	{"SIGINT", syscall.SIGINT},
}

// sinalEspera espera o contexto cancelar. WHY 2 s: o sinal chega em milissegundos, então o
// prazo só cobre máquina lenta sem mascarar sinal perdido.
func sinalEspera(t *testing.T, ctx context.Context) {
	t.Helper()
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("contexto não cancelou em 2 s depois do sinal")
	}
}

// TestSignalsCancelaComCausa prova o caminho feliz: o sinal real chega ao processo e vira a
// causa ErrInterrupted. Negativo plantado: sem a causa no cancel, o errors.Is reprova; e sem o
// Notify, o SIGTERM mataria este processo de teste (o go test reporta falha, não passa).
func TestSignalsCancelaComCausa(t *testing.T) {
	for _, c := range sinaisDoTeste {
		t.Run(c.nome, func(t *testing.T) {
			ctx, stop := WithSignals(context.Background())
			defer stop()
			// WHY Kill só depois do WithSignals: com o Notify ativo o sinal vira cancelamento.
			// Sem ele, o sinal padrão derruba o go test inteiro.
			if err := syscall.Kill(os.Getpid(), c.sig); err != nil {
				t.Fatal(err)
			}
			sinalEspera(t, ctx)
			if !errors.Is(context.Cause(ctx), domain.ErrInterrupted) {
				t.Fatalf("causa = %v, quer ErrInterrupted", context.Cause(ctx))
			}
		})
	}
}

// TestSignalsSinaisExtrasNaoMatamOProcesso: depois do primeiro sinal, a limpeza ainda roda.
// Um segundo sinal chegando nessa janela não pode matar o processo. WHY o teste acaba no stop:
// se o processo morrer, o go test nunca chega ao fim e a falha aparece como "signal: terminated".
// Negativo plantado: um handler que chame signal.Stop logo após o primeiro sinal faz o segundo
// SIGTERM cair no padrão do SO e matar este processo de teste.
func TestSignalsSinaisExtrasNaoMatamOProcesso(t *testing.T) {
	ctx, stop := WithSignals(context.Background())
	defer stop()
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	sinalEspera(t, ctx)
	// WHY 100 ms antes dos extras: a goroutine do handler sai do select logo depois do cancel. Sem
	// essa folga, os sinais extras podem chegar antes dela entrar no laço de absorção, e o teste
	// não distinguiria um handler que desliga o Notify cedo demais.
	time.Sleep(100 * time.Millisecond)
	// A entrega do sinal é assíncrona e não há gancho para saber quando o handler o leu. 200 ms
	// dá tempo de sobra para os dois sinais chegarem antes do stop.
	for _, s := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		if err := syscall.Kill(os.Getpid(), s); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(200 * time.Millisecond)
	stop()
	if !errors.Is(context.Cause(ctx), domain.ErrInterrupted) {
		t.Fatalf("a causa mudou depois dos sinais extras: %v", context.Cause(ctx))
	}
}

// TestSignalsStopEncerraGoroutineECancela mede o vazamento pelo número de goroutines. WHY
// NumGoroutine e não canal interno: o teste fica na API pública, sem seam só para teste.
// WHY aquecer antes: o primeiro signal.Notify do processo inicia uma goroutine do próprio pacote
// signal que nunca termina; medir antes disso contaria essa goroutine como vazamento do handler.
// Negativo plantado: um stop que não fecha o canal feito deixa a goroutine presa; o stop trava e
// o go test estoura o -timeout, o que também reprova.
func TestSignalsStopEncerraGoroutineECancela(t *testing.T) {
	_, stop := WithSignals(context.Background())
	stop()

	antes := runtime.NumGoroutine()
	ctx, stop := WithSignals(context.Background())
	stop()

	if ctx.Err() == nil {
		t.Fatal("stop não cancelou o contexto")
	}
	// WHY poll e não sleep fixo: a goroutine sai logo depois do close(saiu), mas o runtime só a
	// deixa de contar quando ela termina de fato. Até 1 s é folga; o teste não passa por sorte.
	for i := 0; i < 100 && runtime.NumGoroutine() > antes; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if depois := runtime.NumGoroutine(); depois > antes {
		t.Fatalf("goroutines: %d antes, %d depois do stop; o handler vazou", antes, depois)
	}
}

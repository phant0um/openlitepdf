package store

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"openlitepdf/internal/domain"
)

// WithSignals devolve um contexto que cancela no primeiro SIGINT ou SIGTERM, com a causa
// domain.ErrInterrupted (mais o nome do sinal). WHY existir: o worker roda em grupo próprio
// (Setpgid), então o Ctrl+C do terminal não chega a ele. Sem este handler, o sinal mata o pai
// pelo padrão do SO: o defer do Save não roda, o temporário fica e o worker vira órfão até o prazo.
//
// stop desfaz o handler, cancela o contexto e espera a goroutine sair. Chame uma vez, com defer:
// sem stop, o processo continua com o handler registrado e ignora Ctrl+C depois do save.
func WithSignals(parent context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(parent)
	// WHY Notify fica registrado até o stop: enquanto ele está ativo, um SIGINT ou SIGTERM extra
	// (um Ctrl+C no meio da limpeza do Save) cai no canal e não mata o processo antes de o grupo
	// do worker ser morto e o temporário removido. O padrão do SO só volta no stop.
	// WHY buffer 2: se o canal encher, o runtime descarta o sinal sem derrubar o processo, porque
	// o Notify continua ativo. O buffer só deixa uma rajada pequena ficar registrada.
	sinais := make(chan os.Signal, 2)
	signal.Notify(sinais, syscall.SIGINT, syscall.SIGTERM)

	feito := make(chan struct{})
	saiu := make(chan struct{})
	go func() {
		defer close(saiu)
		select {
		case sig := <-sinais:
			cancel(fmt.Errorf("%w: %v", domain.ErrInterrupted, sig))
		case <-feito:
		}
	}()

	var uma sync.Once
	stop := func() {
		uma.Do(func() {
			// WHY Stop antes de fechar: depois de signal.Stop nenhum sinal chega ao canal, e a
			// goroutine sai pelo feito. O cancel com nil é o último passo, para o ctx ficar
			// cancelado mesmo se o save nunca recebeu sinal.
			signal.Stop(sinais)
			close(feito)
			<-saiu
			cancel(nil)
		})
	}
	return ctx, stop
}

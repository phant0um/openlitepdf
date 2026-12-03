package ui

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// Esperas de teste: longas o bastante para não dar falso vermelho em máquina lenta, curtas o bastante
// para um laço travado falhar rápido. Nenhum teste depende delas para passar, só para terminar.
const esperaLaco = 2 * time.Second

// lacoTeste monta o laço com entradas controladas: le devolve o par atual guardado em atomic e
// aplica manda cada par para um canal, que o teste lê para ver o que foi aplicado.
type lacoTeste struct {
	escuro atomic.Bool
	reduz  atomic.Bool
	vistos chan [2]bool
}

func novoLacoTeste() *lacoTeste {
	return &lacoTeste{vistos: make(chan [2]bool, 16)}
}

func (l *lacoTeste) le() (bool, bool) { return l.escuro.Load(), l.reduz.Load() }

func (l *lacoTeste) aplica(escuro, reduz bool) { l.vistos <- [2]bool{escuro, reduz} }

// espera devolve o próximo par aplicado ou falha o teste se nada chegar a tempo.
func (l *lacoTeste) espera(t *testing.T) [2]bool {
	t.Helper()
	select {
	case v := <-l.vistos:
		return v
	case <-time.After(esperaLaco):
		t.Fatal("laço não aplicou nada no prazo")
		return [2]bool{}
	}
}

// Leitura inicial: ao entrar, o laço aplica o valor do sistema sem esperar nenhum sinal. Sem isso a
// janela sairia com a aparência padrão até a primeira troca.
func TestLacoAparenciaAplicaAoEntrar(t *testing.T) {
	l := novoLacoTeste()
	l.escuro.Store(true)
	ctx, cancela := context.WithCancel(context.Background())
	defer cancela()
	go laçoAparencia(ctx, make(chan struct{}), make(chan time.Time), l.le, l.aplica)
	if got := l.espera(t); got != [2]bool{true, false} {
		t.Fatalf("leitura inicial = %v, quer [true false]", got)
	}
}

// Notificação: um aviso no canal aplica na hora, sem esperar o tique. É o ganho do trabalho: a troca
// de tema chega sem o atraso de até 1 s do polling antigo. O tique aqui nunca dispara.
func TestLacoAparenciaSinalAplicaSemEsperarTique(t *testing.T) {
	l := novoLacoTeste()
	ctx, cancela := context.WithCancel(context.Background())
	defer cancela()
	mudou := make(chan struct{}, 1)
	tique := make(chan time.Time)
	go laçoAparencia(ctx, mudou, tique, l.le, l.aplica)
	l.espera(t) // leitura inicial

	l.reduz.Store(true)
	mudou <- struct{}{}
	if got := l.espera(t); got != [2]bool{false, true} {
		t.Fatalf("após sinal = %v, quer [false true]", got)
	}
}

// Tique de segurança: sem aviso, o tique ainda relê. É a rede que cobre notificação perdida.
func TestLacoAparenciaTiqueAplica(t *testing.T) {
	l := novoLacoTeste()
	ctx, cancela := context.WithCancel(context.Background())
	defer cancela()
	mudou := make(chan struct{})
	tique := make(chan time.Time, 1)
	go laçoAparencia(ctx, mudou, tique, l.le, l.aplica)
	l.espera(t) // leitura inicial

	l.escuro.Store(true)
	tique <- time.Now()
	if got := l.espera(t); got != [2]bool{true, false} {
		t.Fatalf("após tique = %v, quer [true false]", got)
	}
}

// Saída: com ctx cancelado, o laço retorna e não aplica mais nada. Sem isso a goroutine ficaria
// viva depois de a janela fechar.
func TestLacoAparenciaCtxCancelado(t *testing.T) {
	l := novoLacoTeste()
	ctx, cancela := context.WithCancel(context.Background())
	mudou := make(chan struct{}, 1)
	tique := make(chan time.Time)
	saiu := make(chan struct{})
	go func() {
		laçoAparencia(ctx, mudou, tique, l.le, l.aplica)
		close(saiu)
	}()
	l.espera(t) // leitura inicial

	cancela()
	select {
	case <-saiu:
	case <-time.After(esperaLaco):
		t.Fatal("laço não saiu com ctx cancelado")
	}
	mudou <- struct{}{}
	select {
	case v := <-l.vistos:
		t.Fatalf("laço aplicou %v depois de sair", v)
	case <-time.After(50 * time.Millisecond):
	}
}

//go:build darwin

package macbridge

/*
#cgo LDFLAGS: -framework Cocoa
int ponte_escuro(void);
int ponte_reduz_movimento(void);
void ponte_aparencia_registra(void);
*/
import "C"

// mudouAparencia leva o aviso do observador ObjC para a goroutine Go. Buffer 1: basta saber que
// algo mudou; avisos seguidos viram um só, porque quem lê relê os dois valores do sistema.
var mudouAparencia = make(chan struct{}, 1)

// RegistraAparencia pede ao lado C que ouça a troca de tema e Reduzir movimento. Idempotente: o
// dispatch_once em ponte_aparencia.m registra uma vez só, então chamar de novo não duplica aviso.
func RegistraAparencia() { C.ponte_aparencia_registra() }

// MudancasAparencia devolve o canal que recebe um aviso quando o sistema muda tema ou Reduzir
// movimento. Fora do macOS o canal nunca dispara (ver aparencia_outros.go).
func MudancasAparencia() <-chan struct{} { return mudouAparencia }

// Escuro diz se o sistema está no modo escuro. Chamada sem trava e sem dispatch: quem chama
// (observaAparencia) roda numa goroutine própria e guarda o valor em cache atômico.
func Escuro() bool { return C.ponte_escuro() != 0 }

// ReduzMovimento diz se "Reduzir movimento" está ligado nas Preferências do Sistema (AC9.6).
func ReduzMovimento() bool { return C.ponte_reduz_movimento() != 0 }

// gioPonteAparenciaMudou é chamada pelo observador ObjC, na thread que entregou a notificação
// (normalmente a main thread do AppKit).
//
//export gioPonteAparenciaMudou
func gioPonteAparenciaMudou() {
	// WHY envio com select default: um envio bloqueante travaria a main thread enquanto o laço
	// não lê. Com o buffer cheio já existe um aviso pendente, então descartar este é seguro.
	select {
	case mudouAparencia <- struct{}{}:
	default:
	}
}

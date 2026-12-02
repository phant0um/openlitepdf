//go:build darwin

package macbridge

/*
#cgo LDFLAGS: -framework Cocoa
int ponte_escuro(void);
int ponte_reduz_movimento(void);
*/
import "C"

// Escuro diz se o sistema está no modo escuro. Chamada sem trava e sem dispatch: quem chama
// (observaAparencia) roda numa goroutine própria e guarda o valor em cache atômico.
func Escuro() bool { return C.ponte_escuro() != 0 }

// ReduzMovimento diz se "Reduzir movimento" está ligado nas Preferências do Sistema (AC9.6).
func ReduzMovimento() bool { return C.ponte_reduz_movimento() != 0 }

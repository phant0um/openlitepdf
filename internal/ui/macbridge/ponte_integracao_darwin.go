//go:build darwin && integration

package macbridge

/*
#include <stdint.h>

uintptr_t ponte_teste_janela(void);
int ponte_teste_editado(uintptr_t view);
*/
import "C"

// O cgo não aceita C em arquivo _test.go, então a chamada ao AppKit mora aqui, num arquivo
// comum com a mesma tag. O teste só fala com estas duas funções Go.

// testeJanela cria uma NSWindow com content view e devolve o handle da view.
func testeJanela() uintptr { return uintptr(C.ponte_teste_janela()) }

// testeEditado lê isDocumentEdited da janela da view: 1 se marcada, 0 se não.
func testeEditado(view uintptr) int { return int(C.ponte_teste_editado(C.uintptr_t(view))) }

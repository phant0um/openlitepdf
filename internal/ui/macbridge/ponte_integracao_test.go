//go:build darwin && integration

package macbridge

import (
	"os"
	"runtime"
	"testing"
)

// init prende a goroutine principal à thread principal. WHY: o AppKit só aceita a janela e
// o setDocumentEdited: na main thread. Só a goroutine principal fica nessa thread.
func init() {
	runtime.LockOSThread()
}

// resultadoEdicao guarda o que a janela de verdade respondeu, medido em TestMain.
var resultadoEdicao struct{ ligado, desligado int }

// TestMain roda o caminho AppKit na goroutine principal. WHY aqui e não no teste: cada
// teste roda numa goroutine própria, que não está na main thread, e NSWindow falha fora
// dela. O go test não serve a main queue, então o SetEdited segue direto (já estamos na main).
func TestMain(m *testing.M) {
	v := testeJanela()
	SetEdited(v, true)
	resultadoEdicao.ligado = testeEditado(v)
	SetEdited(v, false)
	resultadoEdicao.desligado = testeEditado(v)
	os.Exit(m.Run())
}

// TestSetEditedLeDeVoltaNaJanela: liga, lê de volta da NSWindow, desliga, lê de volta. Se
// SetEdited for ignorado, a leitura de "ligado" continua 0 e o teste reprova.
func TestSetEditedLeDeVoltaNaJanela(t *testing.T) {
	if resultadoEdicao.ligado != 1 {
		t.Fatalf("depois de SetEdited(true), isDocumentEdited = %d; quer 1", resultadoEdicao.ligado)
	}
	if resultadoEdicao.desligado != 0 {
		t.Fatalf("depois de SetEdited(false), isDocumentEdited = %d; quer 0", resultadoEdicao.desligado)
	}
}

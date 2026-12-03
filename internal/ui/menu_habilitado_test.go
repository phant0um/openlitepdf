package ui

import (
	"testing"

	"openlitepdf/internal/domain"
)

// Imprimir só fica ativo com documento aberto; as outras ações não mudam. Negativo plantado: o
// par (ActPrint, sem documento) exige false, então devolver true sempre reprova aqui.
func TestAcaoHabilitadaImprimirPedeDocumento(t *testing.T) {
	if acaoHabilitada(domain.ActPrint, false) {
		t.Fatal("Imprimir ativo sem documento")
	}
	if !acaoHabilitada(domain.ActPrint, true) {
		t.Fatal("Imprimir inativo com documento aberto")
	}
	for _, a := range []domain.Action{domain.ActOpen, domain.ActSave, domain.ActClose} {
		if !acaoHabilitada(a, false) {
			t.Errorf("ação %v apagada sem documento; só Imprimir deve apagar", a)
		}
	}
}

// O estado da janela liga a regra ao menu: antes de abrir, Imprimir apaga; depois, acende.
// Negativo plantado: sem o campo Habilitada em callbacksMac(), AcaoHabilitada cai no padrão true
// e o primeiro caso reprova.
func TestCallbacksHabilitadaSegueDocumento(t *testing.T) {
	e := &estado{}
	cb := e.callbacksMac()
	if cb.Habilitada == nil || cb.Habilitada(domain.ActPrint) {
		t.Fatal("sem documento, Habilitada(ActPrint) devia ser false")
	}
	e.temDocumento.Store(true)
	if !cb.Habilitada(domain.ActPrint) {
		t.Fatal("com documento, Habilitada(ActPrint) devia ser true")
	}
}

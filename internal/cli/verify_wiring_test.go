package cli

import "testing"

// O Saver de produção liga a conferência do temporário (F-12/F-13). WHY teste próprio: Verify
// nil desliga a conferência sem erro nenhum, então tirar a linha de ProductionSaver deixaria
// todos os outros testes verdes. Negativo plantado: apagar `Verify: pdfiumInspector` reprova aqui.
func TestProductionSaverLigaVerificacao(t *testing.T) {
	s, err := ProductionSaver(false)
	if err != nil {
		t.Skipf("ProductionSaver indisponível neste ambiente: %v", err)
	}
	if s.Verify == nil {
		t.Fatal("ProductionSaver sem Verify: a conferência do temporário ficou desligada")
	}
}

//go:build integration

package cli

import (
	"strings"
	"testing"
)

// AC6.10 no nível do CLI: teto de memória do motor reduzido faz o render sair com exit 1 e
// sem crash. WHY render e não annotate: render roda o motor em processo, sem worker, então o
// teste não depende do sandbox do save. O teto vem de OLP_TEST_ENGINE_MEM_PAGES
// (pdfium/config_integration.go), o mesmo que memoryPagesHook troca nos testes do motor.
func TestIntegAC610TetoDeMemoriaReduzidoDevolveExit1(t *testing.T) {
	bin, home := anConstroiBin(t), t.TempDir()
	doc := anCopia(t, "basic.pdf")
	code, out, errb := anRoda(t, bin, home, []string{"OLP_TEST_ENGINE_MEM_PAGES=32"}, "render", doc, "--page", "1")
	if code != 1 {
		t.Fatalf("AC6.10: exit %d, quer 1; stderr %q", code, errb)
	}
	if strings.Contains(errb, "goroutine") || strings.Contains(errb, "panic") {
		t.Fatalf("AC6.10: crash no stderr: %q", errb)
	}
	if out != "" {
		t.Fatalf("AC6.10: stdout com dados de PNG depois do erro: %d bytes", len(out))
	}
}

// AC6.10 negativo plantado: teto zero desliga o limite (WithMemoryLimitPages não é chamado),
// e o mesmo render sai com 0. Prova que é o teto de 32 páginas que faz o teste acima reprovar.
func TestIntegAC610SemTetoRenderSai0(t *testing.T) {
	bin, home := anConstroiBin(t), t.TempDir()
	doc := anCopia(t, "basic.pdf")
	code, _, errb := anRoda(t, bin, home, []string{"OLP_TEST_ENGINE_MEM_PAGES=0"}, "render", doc, "--page", "1")
	if code != 0 {
		t.Fatalf("negativo: exit %d, quer 0; stderr %q", code, errb)
	}
}

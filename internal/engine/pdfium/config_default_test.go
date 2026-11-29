//go:build !integration

package pdfium

import (
	"testing"

	"openlitepdf/internal/domain"
)

// Os testes de integração rodam com config_integration.go, então nunca veem a configuração
// que vai para o binário de produção. Este teste roda no `make test` (sem tag) e trava os
// dois valores de segurança de config_default.go: um FSConfig nil faria o go-pdfium montar
// `/` (AC6.3), e um teto 0 tiraria o WithMemoryLimitPages (AC6.10).
func TestConfigDeProducao(t *testing.T) {
	if fsConfig() == nil {
		t.Fatal("fsConfig() de produção é nil: o go-pdfium montaria / (AC6.3)")
	}
	if got := memoryPages(); got != uint32(domain.EngineMemoryPages) {
		t.Fatalf("memoryPages() = %d; quer %d (domain.EngineMemoryPages)", got, domain.EngineMemoryPages)
	}
	// AC6.5: o prazo de página de produção é o de domain. Um hook trocado aqui faria o
	// render parar de cortar em 5 s sem nenhum teto de integração perceber.
	if got := pageTimeout(); got != domain.PageTimeout {
		t.Fatalf("pageTimeout() = %s; quer %s (domain.PageTimeout)", got, domain.PageTimeout)
	}
}

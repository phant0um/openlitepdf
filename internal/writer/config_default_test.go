//go:build !integration

package writer

import (
	"testing"
	"time"
)

// Os testes de integração trocam os seams; este roda no `go test` sem tag e trava os valores
// de produção. WHY: um teto errado aqui deixaria o filho crescer sem limite, e nenhum teste
// de integração perceberia porque ele roda com o seam trocado.
func TestConfigDeProducao(t *testing.T) {
	// 1 GiB x 1.15 = 1234803097.6 bytes; int64 trunca para 1234803097.
	if got := rssCap(); got != 1234803097 {
		t.Fatalf("rssCap() = %d; quer 1234803097 (1 GiB x 1.15)", got)
	}
	if got := workerTimeout(); got != 30*time.Second {
		t.Fatalf("workerTimeout() = %s; quer 30s", got)
	}
	// Kill por tamanho desligado: um valor > 0 em produção mataria todo save com temporário grande.
	if got := killAfterBytes(); got != 0 {
		t.Fatalf("killAfterBytes() = %d; quer 0 (desligado)", got)
	}
}

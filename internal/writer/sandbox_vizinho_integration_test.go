//go:build integration

package writer

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"openlitepdf/internal/domain"
)

// TestSandbox_LeituraVizinhaDoPlistDeLog prova que a exceção do diagnosticd.filter.plist é um
// literal, não um subpath. WHY: a allowlist ganhou um arquivo de /Library/Preferences/Logging;
// se alguém trocar o literal por (subpath "/Library/Preferences/Logging"), os outros plists de
// log do diretório passariam a ser legíveis pelo worker, e nenhum outro teste notaria, porque
// TestSandbox_LeituraPlantada lê /private/etc/hosts, longe dali.
//
// HOW: lê um plist vizinho (Subsystems/*.plist) pelo gancho OLP_TEST_WORKER_READ e exige
// SIGKILL. O diretório Subsystems vem com o macOS, mas o conteúdo varia de máquina para máquina;
// sem nenhum arquivo ali o teste não tem o que provar e pula, dizendo por quê.
func TestSandbox_LeituraVizinhaDoPlistDeLog(t *testing.T) {
	vizinhos, _ := filepath.Glob("/Library/Preferences/Logging/Subsystems/*.plist")
	if len(vizinhos) == 0 {
		t.Skip("nenhum plist em /Library/Preferences/Logging/Subsystems nesta máquina")
	}
	bin := buildBinario(t)
	t.Setenv("OLP_TEST_WORKER_READ", vizinhos[0])
	_, err := (Supervisor{Exe: bin}).Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight())
	if !errors.Is(err, domain.ErrWorkerKilled) {
		t.Fatalf("leitura de %s: quer ErrWorkerKilled (allowlist com literal), veio %v", vizinhos[0], err)
	}
}

package writer

import (
	"strings"
	"testing"
)

// TestWorkerEnv_DesligaLogDoSistema prova que o filho sempre recebe OS_ACTIVITY_MODE=disable,
// uma vez só, e que o valor do pai não vaza. WHY: com o log ligado, a libsystem lê o
// diagnosticd.filter.plist na partida (quando o arquivo existe), e o sandbox mata a leitura fora
// da allowlist. Medido em 2026-12-09: o binário real sob o perfil SEM o literal do plist morre
// com SIGKILL; com OS_ACTIVITY_MODE=disable sai normalmente. O log não serve ao worker de
// qualquer forma, porque mach-lookup com.apple.logd já é negado.
func TestWorkerEnv_DesligaLogDoSistema(t *testing.T) {
	got := workerEnv([]string{"PATH=/bin", "OS_ACTIVITY_MODE=debug"})
	conta := 0
	for _, kv := range got {
		if strings.HasPrefix(kv, "OS_ACTIVITY_MODE=") {
			conta++
			if kv != "OS_ACTIVITY_MODE=disable" {
				t.Fatalf("OS_ACTIVITY_MODE = %q; quer disable", kv)
			}
		}
	}
	if conta != 1 {
		t.Fatalf("OS_ACTIVITY_MODE aparece %d vezes; quer 1: %v", conta, got)
	}
}

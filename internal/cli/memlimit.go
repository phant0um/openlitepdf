package cli

import (
	"os"
	"runtime/debug"

	"openlitepdf/internal/domain"
)

// AplicaLimiteDeMemoria liga o limite macio do heap Go (domain.GoSoftMemoryLimitBytes).
// HOW: debug.SetMemoryLimit faz o coletor rodar mais cedo quando o heap se aproxima do
// limite, em vez de esperar o heap dobrar (GOGC=100). WHY aqui e não no motor: é política do
// processo inteiro (CLI, janela e worker passam pelo main), e uma biblioteca que mexe em
// estado global do runtime surpreende quem a usa em outro programa.
// GOMEMLIMIT no ambiente vence: quem define a variável está medindo ou ajustando de propósito,
// e sobrescrever calaria o ajuste dele.
func AplicaLimiteDeMemoria() {
	if os.Getenv("GOMEMLIMIT") != "" {
		return
	}
	debug.SetMemoryLimit(domain.GoSoftMemoryLimitBytes)
}

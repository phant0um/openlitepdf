package cli

import (
	"math"
	"runtime/debug"
	"testing"

	"openlitepdf/internal/domain"
)

// limiteAtual lê o limite sem mudar: SetMemoryLimit com valor negativo só consulta.
func limiteAtual() int64 { return debug.SetMemoryLimit(-1) }

// TestAplicaLimiteDeMemoria prova que o main liga o limite do AC1.4. O estado é global do
// runtime, então o teste guarda e restaura o valor anterior para não vazar para outros testes.
func TestAplicaLimiteDeMemoria(t *testing.T) {
	antes := limiteAtual()
	t.Cleanup(func() { debug.SetMemoryLimit(antes) })
	t.Setenv("GOMEMLIMIT", "")

	debug.SetMemoryLimit(math.MaxInt64)
	AplicaLimiteDeMemoria()
	if got := limiteAtual(); got != domain.GoSoftMemoryLimitBytes {
		t.Fatalf("limite = %d, quero %d", got, domain.GoSoftMemoryLimitBytes)
	}
}

// Negativo plantado: com GOMEMLIMIT no ambiente a função não toca o limite. Se ela ignorasse
// a variável, este teste veria o limite de produção no lugar do valor sentinela.
func TestAplicaLimiteRespeitaGOMEMLIMIT(t *testing.T) {
	antes := limiteAtual()
	t.Cleanup(func() { debug.SetMemoryLimit(antes) })
	t.Setenv("GOMEMLIMIT", "1GiB")

	const sentinela = 777 << 20
	debug.SetMemoryLimit(sentinela)
	AplicaLimiteDeMemoria()
	if got := limiteAtual(); got != sentinela {
		t.Fatalf("limite = %d, quero o sentinela %d intacto", got, sentinela)
	}
}

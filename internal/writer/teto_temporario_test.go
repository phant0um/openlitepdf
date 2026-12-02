package writer

import "testing"

// F-14: em produção o gancho é 0, então o teto do temporário tem de vir do tamanho do original.
// Sem isso um worker que grava sem parar enche o disco; o teto de RSS não vê arquivo em disco.
func TestLimiteTemporario_ProducaoTemTeto(t *testing.T) {
	if killAfterBytes() != 0 {
		t.Skip("build com gancho de teste ligado; o teto de produção não é o foco")
	}
	orig := int64(1 << 20)
	want := orig*2 + tetoTemporarioExtra
	if got := limiteTemporario(orig); got != want {
		t.Fatalf("limiteTemporario(%d) = %d; quer %d", orig, got, want)
	}
}

// Negativo plantado: se o teto voltasse a 0 (o bug), a conta devolveria 0 e o laço nunca mataria.
// O original vazio ainda precisa de teto: 64 MiB de folga.
func TestLimiteTemporario_NuncaZeroEmProducao(t *testing.T) {
	if killAfterBytes() != 0 {
		t.Skip("build com gancho de teste ligado")
	}
	if got := limiteTemporario(0); got <= 0 {
		t.Fatalf("limiteTemporario(0) = %d; teto zero desliga o kill por tamanho", got)
	}
}

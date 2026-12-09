package busca

import "testing"

// TestProximaDaUltimaVoltaPrimeira e a irmã abaixo fecham o AC15.6: Próxima depois da última volta
// à primeira, e Anterior depois da primeira vai à última. Arquivo próprio porque o busca_test.go
// commitado não tem esses dois casos de borda.
func TestProximaDaUltimaVoltaPrimeira(t *testing.T) {
	var e Estado
	e.Define("x", []Ocorrencia{{Pagina: 1}, {Pagina: 2}, {Pagina: 3}})
	e.Proxima()
	e.Proxima()
	e.Proxima() // a terceira já era a última: aqui volta
	if e.Posicao() != 1 {
		t.Fatalf("Próxima após a última: posição %d, quero 1", e.Posicao())
	}
}

func TestAnteriorDaPrimeiraVaiUltima(t *testing.T) {
	var e Estado
	e.Define("x", []Ocorrencia{{Pagina: 1}, {Pagina: 2}, {Pagina: 3}})
	e.Anterior()
	if e.Posicao() != 3 {
		t.Fatalf("Anterior após a primeira: posição %d, quero 3", e.Posicao())
	}
}

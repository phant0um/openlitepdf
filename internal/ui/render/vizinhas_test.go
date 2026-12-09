package render

import (
	"reflect"
	"testing"
)

// TestVizinhasRespeitaLimites cobre AC12.1 nas bordas: a página 1 não tem k−1, a última não tem
// k+1, e nenhuma vizinha sai de 1..total. Um índice fora do intervalo chegaria ao motor como
// página inexistente e gastaria um render à toa, então o caso de borda é o que o teste protege.
func TestVizinhasRespeitaLimites(t *testing.T) {
	casos := []struct {
		nome      string
		k, total  int
		esperadas []int
	}{
		{"meio do documento tem as duas", 3, 5, []int{2, 4}},
		{"página 1 não tem k−1", 1, 5, []int{2}},
		{"última não tem k+1", 5, 5, []int{4}},
		{"documento de uma página não tem vizinha", 1, 1, nil},
		{"k abaixo de 1 não gera nada", 0, 5, nil},
		{"k acima do total não gera nada", 6, 5, nil},
		{"sem páginas não gera nada", 1, 0, nil},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got := Vizinhas(c.k, c.total)
			if !reflect.DeepEqual(got, c.esperadas) {
				t.Errorf("Vizinhas(%d, %d) = %v, want %v", c.k, c.total, got, c.esperadas)
			}
		})
	}
}

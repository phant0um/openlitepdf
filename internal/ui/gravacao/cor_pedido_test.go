package gravacao

import (
	"testing"
	"time"

	"openlitepdf/internal/domain"
)

// TestPedidoLevaACorDoRealce prova que a cor da pendente chega ao pedido do worker (AC17.4). Negativo
// plantado: pedidoDe sem Cor reprova, porque o worker gravaria o amarelo.
func TestPedidoLevaACorDoRealce(t *testing.T) {
	ann := domain.Annotation{Page: 1, Type: domain.Highlight, Quads: []domain.Quad{{0, 0, 1, 0, 0, 1, 1, 1}}, Cor: domain.CorRosa}
	req, err := pedidoDe(ann, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if req.Cor != int(domain.CorRosa) {
		t.Fatalf("pedido.Cor = %d; esperado rosa (%d)", req.Cor, domain.CorRosa)
	}
}

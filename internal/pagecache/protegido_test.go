package pagecache

import "testing"

// Os testes de PutProtegido cobrem a parte de AC12.3 que o cache precisa garantir: uma vizinha
// nunca pode despejar a página visível. Ficam em arquivo próprio para não tocar cache_test.go.

// Com orçamento apertado, a única forma de caber a vizinha é despejar a visível. PutProtegido
// tem de recusar e deixar as duas chaves intactas, não despejar a visível em silêncio.
func TestPutProtegidoRecusaQuandoDespejaChaveProtegida(t *testing.T) {
	c := New[string](80)
	visivel, outra := Key{Page: 1, ScaleMilli: 1000}, Key{Page: 2, ScaleMilli: 1000}
	vizinha := Key{Page: 3, ScaleMilli: 1000}
	c.Put(visivel, "V", 40)
	c.Put(outra, "O", 40)
	// visivel é a menos recente: sem proteção ela seria a primeira a sair.
	protegidas := map[Key]bool{visivel: true}

	if c.PutProtegido(vizinha, "N", 40, protegidas) {
		t.Fatal("PutProtegido aceitou a vizinha, mas o despejo tocaria a chave protegida")
	}
	if _, ok := c.Get(visivel); !ok {
		t.Error("a chave protegida saiu do cache: a vizinha expulsou a visível")
	}
	if _, ok := c.Get(outra); !ok {
		t.Error("a recusa não pode mexer em nenhuma entrada, e outra saiu")
	}
	if _, ok := c.Get(vizinha); ok {
		t.Error("a vizinha recusada não pode ter entrado")
	}
	if c.Bytes() != 80 || c.Len() != 2 {
		t.Errorf("Bytes=%d Len=%d; want 80 e 2, cache deve ficar como estava", c.Bytes(), c.Len())
	}
}

// Quando o despejo só toca chaves não protegidas, a inserção passa como um Put comum. Recusar
// tudo por precaução deixaria a vizinha sem lugar mesmo com espaço a liberar.
func TestPutProtegidoAceitaQuandoDespejoNaoTocaProtegida(t *testing.T) {
	c := New[string](80)
	antiga, visivel := Key{Page: 1, ScaleMilli: 1000}, Key{Page: 2, ScaleMilli: 1000}
	vizinha := Key{Page: 3, ScaleMilli: 1000}
	c.Put(antiga, "A", 40)
	c.Put(visivel, "V", 40)
	protegidas := map[Key]bool{visivel: true}

	if !c.PutProtegido(vizinha, "N", 40, protegidas) {
		t.Fatal("PutProtegido recusou sem necessidade: o despejo só tocaria a chave não protegida")
	}
	if _, ok := c.Get(antiga); ok {
		t.Error("a menos recente não protegida deveria ter saído")
	}
	if _, ok := c.Get(visivel); !ok {
		t.Error("a protegida saiu")
	}
	if _, ok := c.Get(vizinha); !ok {
		t.Error("a vizinha deveria estar no cache")
	}
}

// Sem nada protegido, PutProtegido se comporta como Put. Garante que o caminho de vizinha sem
// visível conhecida não recusa inserções válidas.
func TestPutProtegidoSemProtegidasIgualAPut(t *testing.T) {
	c := New[string](80)
	c.Put(Key{Page: 1, ScaleMilli: 1000}, "A", 40)
	c.Put(Key{Page: 2, ScaleMilli: 1000}, "B", 40)
	if !c.PutProtegido(Key{Page: 3, ScaleMilli: 1000}, "C", 40, nil) {
		t.Fatal("sem protegidas, PutProtegido deveria aceitar como Put")
	}
	if c.Len() != 2 || c.Bytes() != 80 {
		t.Errorf("Len=%d Bytes=%d; want 2 e 80", c.Len(), c.Bytes())
	}
}

// Tamanho inválido continua recusado antes de qualquer conta, igual ao Put.
func TestPutProtegidoRecusaTamanhoInvalido(t *testing.T) {
	c := New[string](80)
	if c.PutProtegido(Key{Page: 1, ScaleMilli: 1000}, "A", 0, nil) {
		t.Error("tamanho zero deveria ser recusado")
	}
	if c.PutProtegido(Key{Page: 1, ScaleMilli: 1000}, "A", 81, nil) {
		t.Error("tamanho acima do orçamento deveria ser recusado")
	}
}

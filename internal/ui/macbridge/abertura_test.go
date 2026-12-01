package macbridge

import (
	"reflect"
	"testing"
)

// TestPendenteAntesDoAttach cobre o lançamento a frio: o "Abrir com" chega antes do Attach,
// então a entrega não tem callback. O caminho tem de sair exatamente uma vez quando a janela
// se anexar. Se o Recebe descartasse o pedido, a lista ficaria vazia e este teste falharia.
func TestPendenteAntesDoAttach(t *testing.T) {
	var f Fila
	f.Recebe("/docs/a.pdf")

	var entregues []string
	f.Pronta(func(c string) { entregues = append(entregues, c) })

	if want := []string{"/docs/a.pdf"}; !reflect.DeepEqual(entregues, want) {
		t.Fatalf("pendente entregue = %v, quer %v", entregues, want)
	}
	// Segunda drenagem não reentrega: o pendente é consumido na primeira.
	f.Pronta(func(c string) { entregues = append(entregues, c) })
	if len(entregues) != 1 {
		t.Fatalf("pendente reentregue: %v", entregues)
	}
}

// TestSemPendenteNaoEntrega garante o lado oposto: sem "Abrir com" antes do Attach, o Pronta
// não inventa uma abertura. Um callback disparado sem arquivo abriria um documento fantasma.
func TestSemPendenteNaoEntrega(t *testing.T) {
	var f Fila
	chamou := false
	f.Pronta(func(string) { chamou = true })
	if chamou {
		t.Fatal("Pronta chamou o callback sem pendente")
	}
}

// TestRecebeDepoisDoAttachEntregaDireto cobre o caso normal: a janela já existe, então o
// caminho vai para o callback no mesmo instante, sem passar pela fila.
func TestRecebeDepoisDoAttachEntregaDireto(t *testing.T) {
	var f Fila
	var entregues []string
	f.Pronta(func(c string) { entregues = append(entregues, c) })
	f.Recebe("/docs/b.pdf")
	if want := []string{"/docs/b.pdf"}; !reflect.DeepEqual(entregues, want) {
		t.Fatalf("entregue = %v, quer %v", entregues, want)
	}
}

// TestRecebeArquivoSoAceitaPDF prova que a regra do PDF vale também para o "Abrir com": um
// .txt entregue pelo Finder não chega à janela. Usa a fila do processo, por isso o callback
// é ligado aqui e deixado de pé; o teste é o único que mexe nela.
func TestRecebeArquivoSoAceitaPDF(t *testing.T) {
	var entregues []string
	ProntaArquivo(func(c string) { entregues = append(entregues, c) })

	RecebeArquivo("/docs/notas.txt")
	if len(entregues) != 0 {
		t.Fatalf(".txt chegou à janela: %v", entregues)
	}
	RecebeArquivo("/docs/Livro.PDF")
	if want := []string{"/docs/Livro.PDF"}; !reflect.DeepEqual(entregues, want) {
		t.Fatalf("entregue = %v, quer %v", entregues, want)
	}
}

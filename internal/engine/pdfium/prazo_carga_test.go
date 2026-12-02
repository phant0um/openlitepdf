package pdfium

import (
	"errors"
	"testing"
	"time"
)

// TestRodaComPrazoDerrubaInstancia prova o mecanismo do prazo sem subir o motor: fn fica
// bloqueada até a instância ser cancelada, como uma chamada travada no PDFium. Se o
// AfterFunc não existisse (negativo plantado), fn esperaria o fallback de 2 s e o teste
// reprovaria, em vez de ficar verde por omissão.
func TestRodaComPrazoDerrubaInstancia(t *testing.T) {
	derrubada := make(chan struct{})
	cancelInst := func() { close(derrubada) }

	estourou, err := rodaComPrazo(20*time.Millisecond, cancelInst, func() error {
		select {
		case <-derrubada:
			return errors.New("motor cancelado")
		case <-time.After(2 * time.Second):
			t.Fatal("prazo não derrubou a instância: fn ficou presa")
			return nil
		}
	})
	if !estourou {
		t.Fatalf("estourou = false; quer true (fn falhou depois do prazo)")
	}
	if err == nil {
		t.Fatal("err = nil; quer erro da chamada cancelada")
	}
}

// TestRodaComPrazoSemEstouro garante que o prazo não recusa uma chamada que deu certo:
// sem falha e dentro do prazo, o retorno é sucesso e estourou fica falso.
func TestRodaComPrazoSemEstouro(t *testing.T) {
	chamado := false
	estourou, err := rodaComPrazo(time.Second, func() {}, func() error {
		chamado = true
		return nil
	})
	if !chamado {
		t.Fatal("fn não foi chamada")
	}
	if estourou || err != nil {
		t.Fatalf("estourou=%v err=%v; quer false e nil", estourou, err)
	}
}

// TestRodaComPrazoErroSemPrazo separa erro de prazo de erro comum: fn falha antes do
// prazo, então não há estouro e o erro original volta intacto para o chamador.
func TestRodaComPrazoErroSemPrazo(t *testing.T) {
	alvo := errors.New("falha comum")
	estourou, err := rodaComPrazo(time.Second, func() {}, func() error { return alvo })
	if estourou {
		t.Fatal("estourou = true para erro comum; quer false")
	}
	if !errors.Is(err, alvo) {
		t.Fatalf("err = %v; quer o erro original", err)
	}
}

// TestRodaComPrazoCancelNil cobre o cancelInst nil (instância ainda não criada): sem o
// guarda, o AfterFunc chamaria nil quando o prazo vencesse e o processo entraria em pânico.
func TestRodaComPrazoCancelNil(t *testing.T) {
	estourou, _ := rodaComPrazo(5*time.Millisecond, nil, func() error {
		time.Sleep(30 * time.Millisecond)
		return errors.New("lenta")
	})
	if !estourou {
		t.Fatal("estourou = false; quer true com cancelInst nil")
	}
}

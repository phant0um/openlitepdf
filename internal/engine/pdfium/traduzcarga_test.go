package pdfium

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	pdferr "github.com/klippa-app/go-pdfium/errors"

	"openlitepdf/internal/domain"
)

// Sem tag: o helper é função pura, então o teste roda em todo go test, sem WASM.
// WHY sentinelas reais do go-pdfium e não strings: errors.Is é o que o app usa; uma string
// casaria mesmo se o motor trocasse o erro por outro de texto igual.
func TestTraduzCargaMapeiaFormatoDoPDFium(t *testing.T) {
	for _, falha := range []error{pdferr.ErrFormat, pdferr.ErrPage, pdferr.ErrSecurity} {
		embrulhado := fmt.Errorf("texto da página 2: %w", classificaCarga(falha))
		if !errors.Is(embrulhado, domain.ErrMalformed) {
			t.Fatalf("%v não virou ErrMalformed", falha)
		}
		// A causa original continua acessível: o diagnóstico não perde o código do motor.
		if !errors.Is(embrulhado, falha) {
			t.Fatalf("perdeu a causa original %v", falha)
		}
	}
}

// Negativo plantado: erro que não é do PDFium não pode virar ErrMalformed. Se o helper
// mapeasse tudo, o cancelamento e o estouro de memória apareceriam como "PDF malformado".
func TestTraduzCargaNaoMapeiaErrosDeContextoNemSenha(t *testing.T) {
	for _, outro := range []error{context.Canceled, context.DeadlineExceeded, pdferr.ErrPassword, pdferr.ErrUnknown, pdferr.ErrFile} {
		if errors.Is(classificaCarga(outro), domain.ErrMalformed) {
			t.Fatalf("%v virou ErrMalformed; deveria ficar de fora", outro)
		}
	}
}

// Trap do WASM vira ErrMalformed com só a primeira linha do trap; o stack trace some.
// Negativo plantado no teste de cima: context.Canceled e companhia não viram ErrMalformed,
// então o classificador não é "tudo vira".
func TestClassificaTrapComoMalformado(t *testing.T) {
	trap := errors.New("MediaBox: wasm error: unreachable\nwasm stack trace:\n\t.$87(i32,i32) i32")
	err := classificaCarga(trap)
	if !errors.Is(err, domain.ErrMalformed) {
		t.Fatalf("trap = %v; quero ErrMalformed", err)
	}
	if strings.Contains(err.Error(), "\n") || strings.Contains(err.Error(), "stack trace") {
		t.Fatalf("mensagem levou o stack trace: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "wasm error: unreachable") {
		t.Fatalf("mensagem perdeu a causa do trap: %q", err.Error())
	}
}

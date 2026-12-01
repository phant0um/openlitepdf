package ui

import (
	"strings"
	"testing"

	"openlitepdf/internal/domain"
)

// TestTelaVaziaVemDoCatalogo prova que o convite não é string solta na janela: o texto sai do
// catálogo, e o catálogo traz a frase exata do AC9.5.
func TestTelaVaziaVemDoCatalogo(t *testing.T) {
	const esperado = "Arraste um PDF para cá ou use Cmd+O"
	if got := Texto("tela_vazia"); got != esperado {
		t.Fatalf("tela vazia = %q, esperado %q", got, esperado)
	}
}

// TestErroSemProximoPassoCaiNoPadrao é o negativo do AC9.5: erro sem próximo passo não pode
// chegar à tela vazio; cai no texto padrão do catálogo.
func TestErroSemProximoPassoCaiNoPadrao(t *testing.T) {
	err := domain.UserError{Code: "x", Cause: "causa", Exit: domain.ExitUsage}
	got := textoErro(err)
	if !strings.Contains(got, Texto("erro_proximo_passo")) || !strings.Contains(got, Texto("erro_causa_padrao")) {
		t.Fatalf("erro sem próximo passo mostrou %q", got)
	}
}

func TestErroComCausaEProximoPassoUsaOsDele(t *testing.T) {
	err := domain.UserError{Code: "x", Cause: "O arquivo não existe.", Next: "Confira o caminho.", Exit: domain.ExitUsage}
	if got := textoErro(err); got != "O arquivo não existe. Confira o caminho." {
		t.Fatalf("erro completo mostrou %q", got)
	}
}

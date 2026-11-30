package domain

import (
	"errors"
	"fmt"
	"testing"
)

// Ida e volta do código de erro: o worker escreve CodeFor(err) no protocolo e o pai usa
// SentinelForCode para reconstruir o sentinela. Se uma das pontas perder uma entrada do
// catálogo, o erro cai no caminho genérico e o usuário perde a mensagem certa.
func TestCodigoIdaEVolta(t *testing.T) {
	for _, e := range catalog {
		if got := CodeFor(e.sentinel); got != e.Code {
			t.Errorf("CodeFor(%v) = %q, quer %q", e.sentinel, got, e.Code)
		}
		sent, ok := SentinelForCode(e.Code)
		if !ok || sent != e.sentinel {
			t.Errorf("SentinelForCode(%q) = %v, %v; quer %v, true", e.Code, sent, ok, e.sentinel)
		}
	}
}

// Erro embrulhado com %w ainda acha o código, porque CodeFor usa errors.Is como Classify.
func TestCodeForAceitaEmbrulhado(t *testing.T) {
	err := fmt.Errorf("camada: %w", ErrNeedRewrite)
	if got := CodeFor(err); got != "need_rewrite" {
		t.Fatalf("CodeFor embrulhado = %q, quer need_rewrite", got)
	}
}

// Caminho genérico: erro sem sentinela não ganha código. "" e não "internal", porque
// "internal" não está no catálogo e o pai precisa tratá-lo como desconhecido.
func TestCodigoDesconhecidoFicaVazio(t *testing.T) {
	if got := CodeFor(errors.New("falha de outro tipo")); got != "" {
		t.Fatalf("erro desconhecido ganhou código %q", got)
	}
	for _, c := range []string{"", "internal", "codigo_que_nao_existe"} {
		if sent, ok := SentinelForCode(c); ok || sent != nil {
			t.Errorf("SentinelForCode(%q) = %v, %v; quer nil, false", c, sent, ok)
		}
	}
}

// Negativo plantado: se CodeFor devolvesse "internal" para tudo que não casa, este teste
// reprova, porque o erro desconhecido deixaria de ser distinguível do erro de bug.
func TestCodeForNegativoPlantado(t *testing.T) {
	if CodeFor(errors.New("x")) == "internal" {
		t.Fatal("CodeFor tratou erro desconhecido como internal")
	}
}

package domain

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// allSentinels lista à mão todo sentinela exportado do domínio. Go não tem como
// enumerar variáveis de pacote, então a lista é explícita: quem adiciona um erro
// novo precisa colocá-lo aqui, e o teste de cobertura abaixo cobra o catálogo.
var allSentinels = []error{
	// annotation.go
	ErrAnnotType, ErrQuadEmpty, ErrQuadCount, ErrQuadTooMany, ErrQuadNonFinite,
	ErrQuadOutOfBounds, ErrTextTooLong, ErrTextEncoding, ErrTextEmpty, ErrPageRange,
	// limits.go
	ErrFileTooLarge, ErrTooManyPages, ErrNoPages, ErrRenderSize, ErrPageTooLarge,
	ErrRenderTimeout, ErrEngineMemory, ErrWorkerRSS, ErrWorkerTimeout, ErrWorkerKilled, ErrWorkerProtocol, ErrMalformed,
	// errors.go
	ErrDiskChanged, ErrReadOnly, ErrNotIncremental, ErrNeedRewrite, ErrSignatureWillBreak,
	ErrSandboxMissing, ErrCacheInsecure, ErrKeymap, ErrEditStackFull, ErrSearchQuery,
	ErrInterrupted, ErrAnotacaoNaoEncontrada, ErrChaveAmbigua, ErrExcluirVersao,
}

// copyCatalog duplica a tabela para o negativo plantado mexer na cópia sem tocar
// no catálogo real. Entradas são structs, então o append já copia os valores.
func copyCatalog() []entry {
	return append([]entry(nil), catalog...)
}

func TestCatalogValido(t *testing.T) {
	if err := validateCatalog(catalog); err != nil {
		t.Fatalf("catálogo real reprovado: %v", err)
	}
}

// Negativo plantado (AC9.5): o validador só vale se reprovar cada defeito de verdade.
// Cada caso estraga uma cópia do catálogo de um jeito e exige erro.
func TestValidateCatalogNegativoPlantado(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(cp []entry) []entry
	}{
		{"Next vazio", func(cp []entry) []entry {
			cp[0].Next = ""
			return cp
		}},
		{"Next só espaços", func(cp []entry) []entry {
			cp[0].Next = "   "
			return cp
		}},
		{"Cause vazio", func(cp []entry) []entry {
			cp[0].Cause = ""
			return cp
		}},
		{"Code vazio", func(cp []entry) []entry {
			cp[0].Code = ""
			return cp
		}},
		{"Code duplicado", func(cp []entry) []entry {
			cp[1].Code = cp[0].Code
			return cp
		}},
		{"sentinela duplicado", func(cp []entry) []entry {
			cp[1].sentinel = cp[0].sentinel
			return cp
		}},
		{"sentinela nil", func(cp []entry) []entry {
			cp[0].sentinel = nil
			return cp
		}},
		{"exit fora da faixa", func(cp []entry) []entry {
			cp[0].Exit = ExitOK
			return cp
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := validateCatalog(c.mutate(copyCatalog())); err == nil {
				t.Fatalf("validateCatalog aceitou o defeito %q; o gate não reprovou", c.name)
			}
		})
	}
}

// Cobertura: todo sentinela exportado precisa classificar para um código próprio.
// Se alguém criar ErrNovo e esquecer a entrada, Classify cai em "internal" e este teste quebra.
func TestTodoSentinelaTemEntrada(t *testing.T) {
	if len(catalog) != len(allSentinels) {
		t.Fatalf("catálogo tem %d entradas, lista de sentinelas tem %d", len(catalog), len(allSentinels))
	}
	for _, s := range allSentinels {
		ue := Classify(s)
		if ue.Code == "internal" {
			t.Errorf("sentinela %q caiu em internal: falta entrada no catálogo", s)
		}
		if strings.TrimSpace(ue.Cause) == "" || strings.TrimSpace(ue.Next) == "" {
			t.Errorf("sentinela %q sem causa ou próximo passo (AC9.5)", s)
		}
	}
}

func TestClassifyPreservaDetalhe(t *testing.T) {
	err := fmt.Errorf("%w: valor 12", ErrQuadNonFinite)
	ue := Classify(err)
	if ue.Exit != ExitUsage {
		t.Fatalf("Exit = %d, quer %d (entrada de usuário)", ue.Exit, ExitUsage)
	}
	if !strings.Contains(ue.Cause, "valor 12") {
		t.Fatalf("Cause %q não preserva o detalhe 'valor 12'", ue.Cause)
	}
}

func TestClassifySemDetalheNaoDuplica(t *testing.T) {
	ue := Classify(ErrQuadCount)
	if strings.Contains(ue.Cause, "()") {
		t.Fatalf("Cause %q ganhou parênteses vazios sem detalhe", ue.Cause)
	}
}

func TestClassifyExitPorGrupo(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want ExitCode
	}{
		{"quad count é entrada", ErrQuadCount, ExitUsage},
		{"arquivo grande é limite", ErrFileTooLarge, ExitFail},
		{"sandbox ausente é dependência", ErrSandboxMissing, ExitDependency},
		{"gravação não incremental é falha do save", ErrNotIncremental, ExitFail},
		{"interrupção por sinal é falha do save", ErrInterrupted, ExitFail},
		{"erro desconhecido é falha", errors.New("x"), ExitFail},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Classify(c.err).Exit; got != c.want {
				t.Fatalf("Exit = %d, quer %d", got, c.want)
			}
		})
	}
}

func TestClassifyNilEDesconhecido(t *testing.T) {
	if ue := Classify(nil); ue.Exit != ExitOK {
		t.Fatalf("nil: Exit = %d, quer %d", ue.Exit, ExitOK)
	}
	ue := Classify(errors.New("x"))
	if ue.Code != "internal" || ue.Exit != ExitFail {
		t.Fatalf("desconhecido: Code=%q Exit=%d, quer internal/1", ue.Code, ue.Exit)
	}
	if ue.Cause == "" || ue.Next == "" {
		t.Fatalf("desconhecido sem causa ou próximo passo: %+v", ue)
	}
}

func TestUserErrorError(t *testing.T) {
	ue := UserError{Code: "c", Cause: "causa", Next: "passo", Exit: ExitFail}
	if ue.Error() != "causa" {
		t.Fatalf("Error() = %q, quer a causa", ue.Error())
	}
}

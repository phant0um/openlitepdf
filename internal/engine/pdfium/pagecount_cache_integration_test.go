//go:build integration

package pdfium

import (
	"errors"
	"testing"

	"openlitepdf/internal/domain"
)

// Fixtures com contagens diferentes: basic.pdf tem 3 páginas e perf-300p.pdf tem 300.
// WHY dois PDFs de tamanhos distantes: o teste de troca de documento precisa que uma
// contagem antiga vazada apareça como valor errado, o que só acontece se as duas diferem.
const (
	fixtureCurto = "basic.pdf"
	fixtureLongo = "perf-300p.pdf"
)

// PageInfo depois do open não chama FPDF_GetPageCount: a contagem veio do open. Se
// PageInfo voltasse a contar no motor (negativo plantado: PageInfo chamando contaMotor),
// cada uma das N chamadas somaria uma chamada e o teste reprovaria.
func TestPageInfoNaoVoltaAoMotorDepoisDoOpen(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, fixtureCurto)

	n, err := e.PageCount()
	if err != nil {
		t.Fatalf("PageCount: %v", err)
	}
	if n < 2 {
		t.Fatalf("fixture com %d página(s); o teste precisa de várias para contar a diferença", n)
	}

	antes := e.chamadasContagem
	for p := 1; p <= n; p++ {
		if _, err := e.PageInfo(p); err != nil {
			t.Fatalf("PageInfo(%d): %v", p, err)
		}
	}
	if gastos := e.chamadasContagem - antes; gastos != 0 {
		t.Fatalf("%d PageInfo gastaram %d chamadas a FPDF_GetPageCount; quer 0 (contagem do open)", n, gastos)
	}
}

// Depois de a instância morrer, a próxima chamada recarrega e recupera a mesma contagem.
// Prova que o cache não some junto com a instância nem fica com valor velho.
func TestContagemDepoisDeRecargaContinuaCerta(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, fixtureCurto)
	antes, err := e.PageCount()
	if err != nil {
		t.Fatalf("PageCount antes: %v", err)
	}

	// Simula o prazo de página estourado: o ctx da instância morre.
	e.instCancel()

	depois, err := e.PageCount()
	if err != nil {
		t.Fatalf("PageCount depois da recarga: %v", err)
	}
	if depois != antes {
		t.Fatalf("contagem depois da recarga = %d; quer %d", depois, antes)
	}
	if _, err := e.PageInfo(depois); err != nil {
		t.Fatalf("PageInfo(última) depois da recarga: %v", err)
	}
	if _, err := e.PageInfo(depois + 1); !errors.Is(err, domain.ErrPageRange) {
		t.Fatalf("PageInfo(n+1) depois da recarga = %v; quer ErrPageRange", err)
	}
}

// Abrir outro documento troca a contagem: o valor do documento anterior não pode sobreviver
// ao open. Cada lado é comparado com um Engine novo aberto só com aquele arquivo.
func TestContagemTrocaComOOpenDeOutroDocumento(t *testing.T) {
	esperadoCurto := contagemDeFresco(t, fixtureCurto)
	esperadoLongo := contagemDeFresco(t, fixtureLongo)
	if esperadoCurto == esperadoLongo {
		t.Fatalf("fixtures com a mesma contagem (%d); o teste não separa as duas", esperadoCurto)
	}

	e := newEngine(t)
	openFixture(t, e, fixtureCurto)
	if n, err := e.PageCount(); err != nil || n != esperadoCurto {
		t.Fatalf("PageCount(%s) = %d, %v; quer %d", fixtureCurto, n, err, esperadoCurto)
	}

	openFixture(t, e, fixtureLongo)
	if n, err := e.PageCount(); err != nil || n != esperadoLongo {
		t.Fatalf("PageCount(%s) depois do reopen = %d, %v; quer %d (contagem antiga vazou)", fixtureLongo, n, err, esperadoLongo)
	}
	// Página acima do teto do documento antigo tem de existir no novo.
	if _, err := e.PageInfo(esperadoCurto + 1); err != nil {
		t.Fatalf("PageInfo(%d) no documento novo: %v", esperadoCurto+1, err)
	}
}

// contagemDeFresco lê a contagem de um arquivo num Engine próprio, sem cache herdado.
func contagemDeFresco(t *testing.T, name string) int {
	t.Helper()
	e := newEngine(t)
	openFixture(t, e, name)
	n, err := e.PageCount()
	if err != nil {
		t.Fatalf("PageCount(%s): %v", name, err)
	}
	return n
}

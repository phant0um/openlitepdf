//go:build integration

package pdfium

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/klippa-app/go-pdfium/requests"
	"github.com/tetratelabs/wazero"

	"openlitepdf/internal/domain"
)

// testdataPath resolve um fixture a partir deste pacote (internal/engine/pdfium).
// WHY absoluto: o teste de isolamento passa caminho do host ao motor, e o caminho
// precisa existir independente do diretório de trabalho do `go test`.
func testdataPath(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func newEngine(t *testing.T) *Engine {
	t.Helper()
	e, err := New(context.Background(), Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e
}

func openFixture(t *testing.T, e *Engine, name string) {
	t.Helper()
	f, err := os.Open(testdataPath(t, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := e.Open(context.Background(), f); err != nil {
		t.Fatalf("Open %s: %v", name, err)
	}
}

// isolationHolds diz se o motor NÃO enxerga o arquivo do host. Usa um caminho absoluto
// de um PDF real: com FS vazio o PDFium responde "unable to read file"; com "/" montado
// abre o arquivo. Um PDF real evita o falso sinal de /etc/hosts, que com FS montado
// falha por formato e pareceria isolado (spike A1).
func isolationHolds(e *Engine, path string) bool {
	_, err := e.inst.OpenDocument(&requests.OpenDocument{FilePath: &path})
	return err != nil
}

func TestPageCountBasico(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "basic.pdf")

	n, err := e.PageCount()

	if err != nil {
		t.Fatalf("PageCount: %v", err)
	}
	if n < 2 {
		t.Fatalf("PageCount = %d, quer >= 2 (basic.pdf tem a página 2 com texto, spike A1)", n)
	}
}

// AC4.14: o leitor é fechado logo após o Open. Se os bytes não estivessem em memória,
// PageInfo falharia com "incorrect page".
func TestDocumentoSobreviveAoFechamentoDoLeitor(t *testing.T) {
	e := newEngine(t)
	f, err := os.Open(testdataPath(t, "basic.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Open(context.Background(), f); err != nil {
		t.Fatalf("Open: %v", err)
	}
	f.Close()

	info, err := e.PageInfo(1)

	if err != nil {
		t.Fatalf("PageInfo depois de fechar o leitor: %v", err)
	}
	if info.MediaBox.X1 <= info.MediaBox.X0 {
		t.Fatalf("MediaBox inválida: %+v", info.MediaBox)
	}
	// Contrato 1-based: 0 e n+1 caem fora, com o mesmo sentinela do fake.
	n, err := e.PageCount()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []int{0, n + 1} {
		if _, err := e.PageInfo(p); !errors.Is(err, domain.ErrPageRange) {
			t.Errorf("PageInfo(%d) = %v; quer ErrPageRange", p, err)
		}
	}
}

// AC6.3: com a config de produção o motor não enxerga o host.
func TestIsolamentoEmProducao(t *testing.T) {
	e := newEngine(t)
	if !isolationHolds(e, testdataPath(t, "basic.pdf")) {
		t.Fatal("o motor leu um caminho do host com a config de produção")
	}
}

// AC6.3 negativo plantado: montar "/" tem que fazer o teste acima reprovar. Se o
// isolationHolds continuar true com "/" montado, o detector não detecta nada.
func TestIsolamentoNegativoPlantado(t *testing.T) {
	restore := fsConfigHook
	fsConfigHook = func() wazero.FSConfig {
		return wazero.NewFSConfig().WithDirMount("/", "/")
	}
	t.Cleanup(func() { fsConfigHook = restore })

	e := newEngine(t)
	if isolationHolds(e, testdataPath(t, "basic.pdf")) {
		t.Fatal("FS montado em / e isolamento ainda diz 'holds': o teste não detecta a quebra")
	}
}

// AC6.1 (parcial, o resto é de T023/T024): documento acima do teto de páginas abre, e
// PageCount recusa com ErrTooManyPages.
func TestPageCountRecusaMuitasPaginas(t *testing.T) {
	e := newEngine(t)
	openFixture(t, e, "hostile-many-pages.pdf")

	_, err := e.PageCount()

	if !errors.Is(err, domain.ErrTooManyPages) {
		t.Fatalf("PageCount = %v, quer ErrTooManyPages", err)
	}
}

// AC6.10: teto reduzido (32 páginas de 64 KiB, abaixo do piso de 289 do módulo) faz a
// criação do motor reprovar com erro, sem panic.
func TestTetoDeMemoriaReduzidoDevolveErro(t *testing.T) {
	restore := memoryPagesHook
	memoryPagesHook = func() uint32 { return 32 }
	t.Cleanup(func() { memoryPagesHook = restore })

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic com teto reduzido: %v", r)
		}
	}()
	e, err := New(context.Background(), Options{})
	if err == nil {
		_ = e.Close()
		t.Fatal("New aceitou teto abaixo do piso do módulo; quer erro")
	}
}

// AC6.10 negativo plantado: sem WithMemoryLimitPages (hook 0), o mesmo caminho abre.
// Prova que é o teto, e não outra coisa, que faz o teste acima reprovar.
func TestTetoDeMemoriaNegativoPlantado(t *testing.T) {
	restore := memoryPagesHook
	memoryPagesHook = func() uint32 { return 0 }
	t.Cleanup(func() { memoryPagesHook = restore })

	e, err := New(context.Background(), Options{})
	if err != nil {
		t.Fatalf("New sem teto: %v", err)
	}
	t.Cleanup(func() { _ = e.Close() })
	openFixture(t, e, "basic.pdf")
}

// Recarga: ctx cancelado derruba a instância; reload com ctx novo devolve o documento.
func TestRecargaDepoisDeCancelamento(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	e, err := New(ctx, Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = e.Close() })
	openFixture(t, e, "basic.pdf")

	cancel()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := e.PageCount(); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("PageCount continuou funcionando depois do cancelamento")
		}
		time.Sleep(10 * time.Millisecond)
	}

	if err := e.reload(context.Background()); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if n, err := e.PageCount(); err != nil || n < 2 {
		t.Fatalf("PageCount depois da recarga = %d, %v; quer >= 2", n, err)
	}
}

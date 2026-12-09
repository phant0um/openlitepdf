//go:build integration

package pdfium

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// AC6.12: a enumeração de anotações de uma página roda sob o prazo de página. WHY: 10.000
// anotações num PDF pesado passam de 5 s; sem prazo, Annotations travaria a UI e o CLI. O
// prazo reduzido (pageTimeoutHook) força o estouro numa enumeração que levaria mais.
func TestAnnotationsEstouraPrazoDePagina(t *testing.T) {
	e := newEngine(t)
	if err := e.Open(context.Background(), bytes.NewReader(buildPaginaComAnotacoes(10001))); err != nil {
		t.Fatalf("Open: %v", err)
	}
	// Conta páginas antes de trocar o prazo: o PageCount interno de Annotations usa o mesmo
	// prazo, e o teste quer medir só a enumeração.
	if _, err := e.PageCount(); err != nil {
		t.Fatalf("PageCount: %v", err)
	}
	restore := pageTimeoutHook
	pageTimeoutHook = func() time.Duration { return time.Millisecond }
	t.Cleanup(func() { pageTimeoutHook = restore })

	_, err := e.Annotations(1)
	// O prazo da enumeração (deadline) devolve ErrWorkerTimeout, o mesmo de Links e Outline.
	if !errors.Is(err, domain.ErrWorkerTimeout) {
		t.Fatalf("AC6.12: err = %v; quer ErrWorkerTimeout com prazo de 1 ms", err)
	}
}

// AC6.12 negativo plantado: com o prazo de produção a mesma enumeração termina sem erro de
// prazo; o único aviso aceito é o teto de 10.000 (ErrAnnotsTruncated). Prova que é o prazo reduzido, e não a página, que faz o teste acima reprovar.
func TestAnnotationsPrazoDeProducaoPassa(t *testing.T) {
	e := newEngine(t)
	if err := e.Open(context.Background(), bytes.NewReader(buildPaginaComAnotacoes(10001))); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := e.Annotations(1); err != nil && !errors.Is(err, engine.ErrAnnotsTruncated) {
		t.Fatalf("prazo de produção reprovou: %v", err)
	}
}

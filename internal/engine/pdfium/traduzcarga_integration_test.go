//go:build integration

package pdfium

import (
	"context"
	"errors"
	"os"
	"testing"

	"openlitepdf/internal/domain"
)

// AC6.1 no adapter: a página 2 de hostile-circular.pdf tem o ciclo e o PDFium devolve
// "6: incorrect page" (ErrPage). A página 1 é válida, então o erro tem de cair na página 2 e não
// no documento inteiro. Sem traduzCarga o CLI mostrava "internal".
func TestCircularPagina2DevolveMalformado(t *testing.T) {
	f, err := os.Open(testdataPath(t, "hostile-circular.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	e := newEngine(t)
	defer e.Close()
	if err := e.Open(context.Background(), f); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := e.PageInfo(2); !errors.Is(err, domain.ErrMalformed) {
		t.Fatalf("PageInfo(2) = %v, quero ErrMalformed", err)
	}
	if _, err := e.Search(context.Background(), "ciclo"); !errors.Is(err, domain.ErrMalformed) {
		t.Fatalf("Search = %v, quero ErrMalformed", err)
	}
}

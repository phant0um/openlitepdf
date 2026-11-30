//go:build integration

package pdfium

import (
	"context"
	"errors"
	"math"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// ADR 0008: basic.pdf p1 (A4, 595x842 pt) a 300 dpi sai no tamanho calculado com ceil, que
// é o mesmo arredondamento da tela. ceil(595*300/72) = 2480 e ceil(842*300/72) = 3509.
// A área fica muito abaixo de MaxRenderPixels, então nada é reduzido.
func TestPrintBasicP1Tamanho(t *testing.T) {
	e := openRenderFixture(t, "basic.pdf")

	img, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: domain.PrintScale, Print: true})
	if err != nil {
		t.Fatalf("RenderPage impressão: %v", err)
	}
	b := img.Bounds()
	if b.Dx() != 2480 || b.Dy() != 3509 {
		t.Fatalf("impressão basic p1 = %dx%d; quer 2480x3509", b.Dx(), b.Dy())
	}
	if area := int64(b.Dx()) * int64(b.Dy()); area > domain.MaxRenderPixels {
		t.Fatalf("área %d passa do teto %d", area, domain.MaxRenderPixels)
	}
}

// ADR 0008: página gigante imprime reduzida, sem erro, com a proporção preservada e área
// dentro do teto. Usa o mesmo fixture que AC2.4 recusa na tela.
func TestPrintGiganteReduzDentroDoTeto(t *testing.T) {
	e := openRenderFixture(t, "hostile-giant-page.pdf")
	info, err := e.PageInfo(1)
	if err != nil {
		t.Fatalf("PageInfo: %v", err)
	}

	img, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: domain.PrintScale, Print: true})
	if err != nil {
		t.Fatalf("RenderPage impressão de página gigante: %v", err)
	}
	b := img.Bounds()
	w, h := int64(b.Dx()), int64(b.Dy())
	t.Logf("giant a PrintScale: MediaBox %.2fx%.2f pt, imagem %dx%d px", info.MediaBox.X1-info.MediaBox.X0, info.MediaBox.Y1-info.MediaBox.Y0, w, h)
	if w < 1 || h < 1 {
		t.Fatalf("imagem %dx%d sem pixel", w, h)
	}
	if w*h > domain.MaxRenderPixels {
		t.Fatalf("área %d passa do teto %d", w*h, domain.MaxRenderPixels)
	}
	// Proporção: o arredondamento de FitPixels é um pixel por lado, então a razão
	// w/h fica a 1% da razão do MediaBox em qualquer página deste tamanho.
	bw := info.MediaBox.X1 - info.MediaBox.X0
	bh := info.MediaBox.Y1 - info.MediaBox.Y0
	if math.Abs(float64(w)/float64(h)-bw/bh) > 0.01*bw/bh {
		t.Fatalf("proporção %d/%d = %.4f; MediaBox %.4f", w, h, float64(w)/float64(h), bw/bh)
	}
}

// Negativo: o mesmo arquivo, na mesma escala, SEM impressão, continua recusado. Prova que a
// redução é só do modo impressão e que a tela não ficou mais permissiva.
func TestTelaGiganteAindaRecusada(t *testing.T) {
	e := openRenderFixture(t, "hostile-giant-page.pdf")

	_, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: domain.PrintScale})
	if !errors.Is(err, domain.ErrPageTooLarge) {
		t.Fatalf("tela a PrintScale: err = %v; quer ErrPageTooLarge", err)
	}
}

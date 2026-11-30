package pdfium

import (
	"errors"
	"math"
	"testing"

	"github.com/klippa-app/go-pdfium/enums"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// Tamanho de impressão: página que cabe no teto mantém o tamanho (com ceil, como a tela);
// página gigante é reduzida até caber, com a proporção preservada.
func TestPrintPixelSize(t *testing.T) {
	t.Run("A4 não muda", func(t *testing.T) {
		info := engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 595, Y1: 842}}
		w, h, err := printPixelSize(info, domain.PrintScale)
		if err != nil {
			t.Fatalf("printPixelSize: %v", err)
		}
		// ceil(595*300/72) e ceil(842*300/72): 2479,17 e 3508,33 sobem para 2480 e 3509.
		if w != 2480 || h != 3509 {
			t.Fatalf("A4 a 300 dpi = %dx%d; quer 2480x3509", w, h)
		}
	})

	t.Run("14400x14400 é reduzido e cabe", func(t *testing.T) {
		info := engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 14400, Y1: 14400}}
		w, h, err := printPixelSize(info, domain.PrintScale)
		if err != nil {
			t.Fatalf("printPixelSize: %v", err)
		}
		if err := domain.CheckRenderSize(w, h); err != nil {
			t.Fatalf("%dx%d não cabe no teto: %v", w, h, err)
		}
		if w*h > domain.MaxRenderPixels {
			t.Fatalf("área %d > teto %d", w*h, domain.MaxRenderPixels)
		}
		if w != h {
			t.Fatalf("página quadrada saiu %dx%d; a proporção deveria ser 1:1", w, h)
		}
	})

	t.Run("rotação 90 troca largura e altura", func(t *testing.T) {
		info := engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 595, Y1: 842}, Rotation: 90}
		w, h, err := printPixelSize(info, domain.PrintScale)
		if err != nil {
			t.Fatalf("printPixelSize: %v", err)
		}
		if w != 3509 || h != 2480 {
			t.Fatalf("A4 girada = %dx%d; quer 3509x2480", w, h)
		}
	})

	t.Run("escala inválida é ErrRenderSize", func(t *testing.T) {
		info := engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 595, Y1: 842}}
		for _, s := range []float64{0, -1, math.NaN(), math.Inf(1)} {
			if _, _, err := printPixelSize(info, s); !errors.Is(err, domain.ErrRenderSize) {
				t.Errorf("escala %v: err = %v; quer ErrRenderSize", s, err)
			}
		}
	})

	t.Run("MediaBox sem área é ErrRenderSize", func(t *testing.T) {
		info := engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 0, Y1: 842}}
		if _, _, err := printPixelSize(info, domain.PrintScale); !errors.Is(err, domain.ErrRenderSize) {
			t.Fatalf("largura zero: err = %v; quer ErrRenderSize", err)
		}
	})

	// Negativo: MediaBox NaN não pode passar pela comparação e virar tamanho.
	t.Run("MediaBox NaN é ErrRenderSize", func(t *testing.T) {
		info := engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: math.NaN(), Y1: 842}}
		if _, _, err := printPixelSize(info, domain.PrintScale); !errors.Is(err, domain.ErrRenderSize) {
			t.Fatalf("MediaBox NaN: err = %v; quer ErrRenderSize", err)
		}
	})
}

// Flags: impressão sempre leva ANNOT e PRINTING, mesmo com Annotations desligado. Tela só
// liga ANNOT quando pedido. Esta é a prova de que as flags de impressão entram na chamada.
func TestRenderFlags(t *testing.T) {
	casos := []struct {
		nome string
		opt  engine.RenderOptions
		quer enums.FPDF_RENDER_FLAG
	}{
		{"tela sem anotação", engine.RenderOptions{Scale: 1}, 0},
		{"tela com anotação", engine.RenderOptions{Scale: 1, Annotations: true}, enums.FPDF_RENDER_FLAG_ANNOT},
		{"impressão com Annotations false", engine.RenderOptions{Scale: 1, Print: true}, enums.FPDF_RENDER_FLAG_ANNOT | enums.FPDF_RENDER_FLAG_PRINTING},
		{"impressão com Annotations true", engine.RenderOptions{Scale: 1, Annotations: true, Print: true}, enums.FPDF_RENDER_FLAG_ANNOT | enums.FPDF_RENDER_FLAG_PRINTING},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := renderFlags(c.opt); got != c.quer {
				t.Fatalf("renderFlags = %#x; quer %#x", got, c.quer)
			}
		})
	}
}

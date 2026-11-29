package domain

import (
	"errors"
	"math"
	"testing"
)

func TestCheckFileSize(t *testing.T) {
	// Fronteira exata: MaxFileBytes é aceito, um byte a mais é recusado.
	// É isso que garante que o leitor não precise abrir arquivo que já sabemos grande demais.
	if err := CheckFileSize(MaxFileBytes); err != nil {
		t.Fatalf("MaxFileBytes deveria passar, veio %v", err)
	}
	if err := CheckFileSize(MaxFileBytes + 1); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("MaxFileBytes+1 deveria dar ErrFileTooLarge, veio %v", err)
	}
}

func TestCheckPageCount(t *testing.T) {
	cases := []struct {
		name    string
		n       int
		wantErr error
	}{
		{"zero páginas", 0, ErrNoPages},
		{"negativo", -3, ErrNoPages},
		{"uma página", 1, nil},
		{"exatamente o teto", 10000, nil},
		{"um acima do teto", 10001, ErrTooManyPages},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := CheckPageCount(c.n)
			// Igual a nil passa direto; senão exige a sentinela via errors.Is (cobre wrap).
			if err != c.wantErr && !errors.Is(err, c.wantErr) {
				t.Fatalf("CheckPageCount(%d) = %v, quer %v", c.n, err, c.wantErr)
			}
		})
	}
}

func TestCheckRenderSize(t *testing.T) {
	cases := []struct {
		name    string
		w, h    int64
		wantErr error
	}{
		// 8000*8000 = 64.000.000 cai exatamente no teto de MaxRenderPixels.
		{"8000x8000 no teto", 8000, 8000, nil},
		{"8001x8000 passa do teto", 8001, 8000, ErrPageTooLarge},
		{"largura zero", 0, 10, ErrRenderSize},
		{"altura zero", 10, 0, ErrRenderSize},
		{"negativo", -1, 10, ErrRenderSize},
		// Sem a checagem prévia de w > Max/h, 1<<40 * 1<<40 estoura int64 e passa
		// por valor pequeno e enganoso. O teste trava esse caso.
		{"overflow", 1 << 40, 1 << 40, ErrPageTooLarge},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := CheckRenderSize(c.w, c.h)
			// Igual a nil passa direto; senão exige a sentinela via errors.Is (cobre wrap).
			if err != c.wantErr && !errors.Is(err, c.wantErr) {
				t.Fatalf("CheckRenderSize(%d,%d) = %v, quer %v", c.w, c.h, err, c.wantErr)
			}
		})
	}
}

func TestFitPixels(t *testing.T) {
	t.Run("20000x20000 cabe no teto e mantém proporção", func(t *testing.T) {
		w, h := FitPixels(20000, 20000)
		if w*h > MaxRenderPixels {
			t.Fatalf("FitPixels(20000,20000) = %dx%d, estoura %d px", w, h, MaxRenderPixels)
		}
		// ±1 px porque a raiz de 0,16 em float não é exata e o floor pode perder 1.
		if math.Abs(float64(w)-8000) > 1 || math.Abs(float64(h)-8000) > 1 {
			t.Fatalf("FitPixels(20000,20000) = %dx%d, quer ~8000x8000", w, h)
		}
	})
	t.Run("100x100 fica inalterado", func(t *testing.T) {
		w, h := FitPixels(100, 100)
		if w != 100 || h != 100 {
			t.Fatalf("FitPixels(100,100) = %dx%d, quer 100x100", w, h)
		}
	})
	t.Run("nunca aumenta", func(t *testing.T) {
		w, h := FitPixels(300, 100)
		if w > 300 || h > 100 {
			t.Fatalf("FitPixels(300,100) = %dx%d, aumentou", w, h)
		}
	})
}

func TestLimitConstants(t *testing.T) {
	// 1 GiB / 64 KiB por página WASM = 16384. É o número que vai para WithMemoryLimitPages,
	// então um erro de conta aqui vira limite de memória errado sem aviso.
	if EngineMemoryPages != 16384 {
		t.Fatalf("EngineMemoryPages = %d, quer 16384", EngineMemoryPages)
	}
	if ReadCapBytes != MaxFileBytes+1 {
		t.Fatalf("ReadCapBytes = %d, quer MaxFileBytes+1", ReadCapBytes)
	}
}

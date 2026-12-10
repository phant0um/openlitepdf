package ui

import (
	"image"
	"image/color"
	"testing"
)

// TestMultiplicaMantemTextoPreto: o realce não muda a cor das letras. Pixel preto continua preto,
// branco vira a cor do realce, cinza fica no meio. Negativo plantado: trocar a multiplicação por
// mistura com alfa 0x80 deixa o preto esverdeado e reprova.
func TestMultiplicaMantemTextoPreto(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 1))
	src.Set(0, 0, color.RGBA{0, 0, 0, 255})
	src.Set(1, 0, color.RGBA{255, 255, 255, 255})
	src.Set(2, 0, color.RGBA{128, 128, 128, 255})
	verde := color.NRGBA{R: 140, G: 230, B: 89, A: 255}
	got := multiplica(src, src.Bounds(), verde)
	want := []color.RGBA{{0, 0, 0, 255}, {140, 230, 89, 255}, {70, 115, 45, 255}}
	for x, w := range want {
		if g := got.RGBAAt(x, 0); g != w {
			t.Errorf("pixel %d = %v; quer %v", x, g, w)
		}
	}
}

// TestMultiplicaRecortaAosLimites: retângulo que passa da imagem não estoura o índice.
func TestMultiplicaRecortaAosLimites(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 4))
	got := multiplica(src, image.Rect(2, 2, 10, 10), color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	if got.Bounds().Dx() != 2 || got.Bounds().Dy() != 2 {
		t.Fatalf("tamanho %v; quer 2x2", got.Bounds())
	}
}

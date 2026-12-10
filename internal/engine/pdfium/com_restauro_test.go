package pdfium

import (
	"errors"
	"image"
	"testing"
)

// O restauro das bandeiras roda mesmo quando o render entra em panic (achado T407-6). WHY testar o
// panic: é o caminho que o código antigo, com a chamada depois do render, pulava.
func TestComRestauroRodaNoPanic(t *testing.T) {
	restaurou := false
	func() {
		defer func() { _ = recover() }()
		_, _ = comRestauro(func() error { restaurou = true; return nil },
			func() (*image.RGBA, error) { panic("render quebrou") })
	}()
	if !restaurou {
		t.Fatal("panic no render pulou o restauro das bandeiras")
	}
}

// Erro do render e erro do restauro aparecem os dois; imagem nunca sai com restauro falho.
func TestComRestauroJuntaErros(t *testing.T) {
	errRender, errRst := errors.New("render"), errors.New("restauro")
	_, err := comRestauro(func() error { return errRst }, func() (*image.RGBA, error) { return nil, errRender })
	if !errors.Is(err, errRender) || !errors.Is(err, errRst) {
		t.Fatalf("erro %v, quer os dois", err)
	}
	img, err := comRestauro(func() error { return errRst }, func() (*image.RGBA, error) { return image.NewRGBA(image.Rect(0, 0, 1, 1)), nil })
	if img != nil || !errors.Is(err, errRst) {
		t.Fatalf("restauro falho devolveu imagem %v, erro %v", img != nil, err)
	}
}

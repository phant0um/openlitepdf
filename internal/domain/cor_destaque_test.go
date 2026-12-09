package domain

import (
	"errors"
	"testing"
)

// TestCoresDestaqueQuatroValores confere as quatro cores e o padrão (AC17.1). WHY o teste fixa o RGB e
// não só a existência: uma troca de valor mudaria o que o PDF grava sem nenhum outro teste reclamar.
// Negativo plantado: trocar o verde por (0,0,0) reprova aqui.
func TestCoresDestaqueQuatroValores(t *testing.T) {
	esperado := map[CorDestaque]RGB{
		CorAmarelo: {R: 1, G: 1, B: 0},
		CorVerde:   {R: 0.55, G: 0.90, B: 0.35},
		CorLaranja: {R: 1, G: 0.60, B: 0.20},
		CorRosa:    {R: 1, G: 0.65, B: 0.80},
	}
	if len(CoresDestaque) != len(esperado) {
		t.Fatalf("CoresDestaque tem %d cores; esperado %d", len(CoresDestaque), len(esperado))
	}
	for _, d := range CoresDestaque {
		want, ok := esperado[d.Cor]
		if !ok {
			t.Fatalf("cor %d não esperada na lista", d.Cor)
		}
		if d.RGB != want {
			t.Errorf("cor %d = %+v; esperado %+v", d.Cor, d.RGB, want)
		}
		if d.RGB.R < 0 || d.RGB.R > 1 || d.RGB.G < 0 || d.RGB.G > 1 || d.RGB.B < 0 || d.RGB.B > 1 {
			t.Errorf("cor %d fora de 0 a 1: %+v", d.Cor, d.RGB)
		}
	}
	if CorDestaquePadrao != CorAmarelo {
		t.Fatalf("padrão = %d; esperado amarelo", CorDestaquePadrao)
	}
}

// TestCorDestaqueZeroVaiParaPadrao prova que uma Anotação pendente antiga (zero value) grava amarelo.
// Negativo plantado: devolver ok falso para zero reprova.
func TestCorDestaqueZeroVaiParaPadrao(t *testing.T) {
	c, ok := CorDestaque(0).RGB()
	if !ok || c != (RGB{R: 1, G: 1, B: 0}) {
		t.Fatalf("zero value = %+v ok=%v; esperado amarelo", c, ok)
	}
}

// TestValidaCorDestaque cobre a regra: cor só vale para realce, e precisa estar na lista.
func TestValidaCorDestaque(t *testing.T) {
	casos := []struct {
		nome string
		typ  AnnotType
		cor  CorDestaque
		err  error
	}{
		{"sem cor em realce", Highlight, 0, nil},
		{"verde em realce", Highlight, CorVerde, nil},
		{"cor fora da lista", Highlight, CorDestaque(99), ErrCorDestaque},
		{"cor em sublinhado", Underline, CorVerde, ErrCorTipo},
		{"cor em nota", Note, CorRosa, ErrCorTipo},
	}
	for _, c := range casos {
		err := ValidaCorDestaque(c.typ, c.cor)
		if c.err == nil && err != nil {
			t.Errorf("%s: erro inesperado %v", c.nome, err)
		}
		if c.err != nil && !errors.Is(err, c.err) {
			t.Errorf("%s: erro = %v; esperado %v", c.nome, err, c.err)
		}
	}
}

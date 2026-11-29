package pdfium

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// fakeSeeker simula um leitor. size é o que o Seek ao fim devolve (pode mentir);
// reads conta os bytes que o leitor entregou de fato, para provar quanto foi lido.
type fakeSeeker struct {
	size  int64
	pos   int64
	reads int64
}

func (f *fakeSeeker) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		f.pos = off
	case io.SeekEnd:
		f.pos = f.size + off
	}
	return f.pos, nil
}

// Read gera bytes sob demanda (nada alocado de antemão): um leitor de 600 MiB custa
// só o que o chamador pedir.
func (f *fakeSeeker) Read(p []byte) (int, error) {
	f.reads += int64(len(p))
	for i := range p {
		p[i] = 'x'
	}
	return len(p), nil
}

// Sem tag: o teste de tamanho roda antes de qualquer instância WASM, então não precisa
// do motor nem do PDF de teste.
func TestOpenRecusaTamanhoAcimaDoTetoAntesDeLer(t *testing.T) {
	r := &fakeSeeker{size: domain.MaxFileBytes + 1}
	var e Engine

	err := e.Open(context.Background(), r)

	if !errors.Is(err, domain.ErrFileTooLarge) {
		t.Fatalf("Open = %v, quer ErrFileTooLarge", err)
	}
	if r.reads != 0 {
		t.Fatalf("leu %d bytes antes de recusar, quer 0", r.reads)
	}
}

// O Seek pode mentir num leitor hostil. Aqui o Seek diz 10 bytes e o leitor entrega
// mais. Como readCapped usa max pequeno, o teste não aloca 600 MiB de verdade.
func TestReadCappedCortaLeitorQueMente(t *testing.T) {
	const max = 64
	r := &fakeSeeker{size: 10}

	got, err := readCapped(r, max)

	if err != nil {
		t.Fatalf("readCapped: %v", err)
	}
	if len(got) != max {
		t.Fatalf("len = %d, quer %d", len(got), max)
	}
	if r.reads > max {
		t.Fatalf("leitor entregou %d bytes, quer no máximo %d", r.reads, max)
	}
}

func TestReadCappedRespeitaFimDoArquivo(t *testing.T) {
	src := bytes.NewReader([]byte("curto"))

	got, err := readCapped(src, 1<<20)

	if err != nil {
		t.Fatalf("readCapped: %v", err)
	}
	if string(got) != "curto" {
		t.Fatalf("got %q, quer %q", got, "curto")
	}
}

// AC1.1 e AC2.4 sem WASM: a conta de pixels e o teto rodam antes do motor, então dá para
// travar aqui. A página é carta (612x792 pt).
func TestPixelSizeEChecagemDeTeto(t *testing.T) {
	carta := engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}}
	girada := carta
	girada.Rotation = 90

	cases := []struct {
		name  string
		info  engine.PageInfo
		scale float64
		w, h  int64
	}{
		{"escala 2 dobra o MediaBox", carta, 2, 1224, 1584},
		{"escala fracionária arredonda para cima", carta, 1.5, 918, 1188},
		// Rotação 90 troca largura e altura: o PDFium entrega a página já girada.
		{"rotação 90 troca w e h", girada, 2, 1584, 1224},
	}
	for _, c := range cases {
		w, h, err := pixelSize(c.info, c.scale)
		if err != nil || w != c.w || h != c.h {
			t.Errorf("%s: pixelSize = %d,%d,%v; quer %d,%d", c.name, w, h, err, c.w, c.h)
		}
	}

	for _, s := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if _, _, err := pixelSize(carta, s); !errors.Is(err, domain.ErrRenderSize) {
			t.Errorf("escala %v: err = %v; quer ErrRenderSize", s, err)
		}
	}

	// 100000/72 é a escala do AC2.4: a página passa de 64 MP e a recusa vem do teto,
	// antes de qualquer render.
	w, h, err := pixelSize(carta, 100000.0/72)
	if err != nil {
		t.Fatalf("pixelSize escala alta: %v", err)
	}
	if err := domain.CheckRenderSize(w, h); !errors.Is(err, domain.ErrPageTooLarge) {
		t.Fatalf("CheckRenderSize(%d,%d) = %v; quer ErrPageTooLarge", w, h, err)
	}
}

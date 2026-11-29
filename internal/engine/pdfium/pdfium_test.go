package pdfium

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"openlitepdf/internal/domain"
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

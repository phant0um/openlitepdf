//go:build integration

package pdfium

import (
	"bytes"
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"

	"openlitepdf/internal/engine"
	"openlitepdf/internal/worker"
)

// abreComAnotacoes abre o PDF e devolve a lista da página 1. WHY helper: os três testes abaixo
// só mudam o arquivo; o resto do caminho (abrir, listar, fechar) é o mesmo.
func abreComAnotacoes(t *testing.T, path string) (*Engine, []engine.AnnotInfo) {
	t.Helper()
	e := newEngine(t)
	t.Cleanup(func() { _ = e.Close() })
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	if err := e.Open(context.Background(), f); err != nil {
		t.Fatalf("Open %s: %v", path, err)
	}
	anots, err := e.Annotations(1)
	if err != nil {
		t.Fatalf("Annotations: %v", err)
	}
	return e, anots
}

// TestAPFixturesLidosPeloPDFium confere o que o adapter lê de /AP nos dois fixtures de duplicata.
// hidden-dup-ap tem /AP com stream vazio (chave presente, nada a desenhar); hidden-dup-oc tem /AP
// com um retângulo amarelo. Os dois têm a chave, e só o conteúdo separa os casos.
func TestAPFixturesLidosPeloPDFium(t *testing.T) {
	casos := []struct {
		arquivo      string
		hasAP        bool
		apDesenhavel bool
	}{
		{"hidden-dup-ap.pdf", true, false},
		{"hidden-dup-oc.pdf", true, true},
	}
	for _, c := range casos {
		t.Run(c.arquivo, func(t *testing.T) {
			_, anots := abreComAnotacoes(t, testdataPath(t, c.arquivo))
			if len(anots) != 1 {
				t.Fatalf("anotações = %d, quer 1", len(anots))
			}
			a := anots[0]
			if a.HasAP != c.hasAP || a.APDrawable != c.apDesenhavel {
				t.Fatalf("HasAP=%v APDrawable=%v, quer HasAP=%v APDrawable=%v", a.HasAP, a.APDrawable, c.hasAP, c.apDesenhavel)
			}
		})
	}
}

// gravaComWorker grava uma marca pelo worker real sobre basic.pdf e devolve o caminho. A marca
// sai sem /AP, como o pdfcpu grava, e é isso que a Emenda 2 precisa tratar.
func gravaComWorker(t *testing.T, tipo string, quads []float64) string {
	t.Helper()
	orig, err := os.ReadFile(testdataPath(t, "basic.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	out, err := os.Create(filepath.Join(dir, "anotado.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	req := worker.Request{Page: 1, Type: tipo, Quads: quads, Date: "D:20261117000000Z"}
	if _, err := worker.Annotate(bytes.NewReader(orig), out, req); err != nil {
		t.Fatalf("worker.Annotate: %v", err)
	}
	return out.Name()
}

// quadDeReferencia é o highlight do AC4.1, a mesma região que o fixture de duplicata usa.
var quadDeReferencia = []float64{72, 700, 200, 700, 72, 688, 200, 688}

// TestAnotacaoDoWorkerSemAPEhVisivel é o lado produção da Emenda 2: o worker grava highlight sem
// /AP (HasAP=false), e a regra de Visible o trata como visível.
func TestAnotacaoDoWorkerSemAPEhVisivel(t *testing.T) {
	_, anots := abreComAnotacoes(t, gravaComWorker(t, "highlight", quadDeReferencia))
	if len(anots) != 1 {
		t.Fatalf("anotações = %d, quer 1", len(anots))
	}
	a := anots[0]
	if a.HasAP {
		t.Fatal("HasAP = true; o pdfcpu grava sem /AP e a leitura tem de refletir isso")
	}
	if !a.Visible() {
		t.Fatal("highlight do worker sem /AP não é visível: a Emenda 2 diz que é")
	}
}

// corAmarela diz se o pixel é o amarelo do highlight (C [1 1 0]). A tolerância cobre o
// antialiasing das bordas; o centro do quad fica com cor pura.
func corAmarela(r, g, b, a uint8) bool {
	return a > 0 && r > 200 && g > 200 && b < 120
}

// contaAmarelo conta pixels amarelos dentro do retângulo de pontos x0..x1, y0..y1 (origem embaixo,
// como no PDF). A imagem tem origem no topo, então o eixo y é espelhado pela altura da página.
func contaAmarelo(img *image.RGBA, x0, y0, x1, y1, altura float64) int {
	n := 0
	for py := 0; py < img.Bounds().Dy(); py++ {
		for px := 0; px < img.Bounds().Dx(); px++ {
			x := float64(px) + 0.5
			y := altura - (float64(py) + 0.5)
			if x < x0 || x > x1 || y < y0 || y > y1 {
				continue
			}
			o := img.PixOffset(px, py)
			if corAmarela(img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3]) {
				n++
			}
		}
	}
	return n
}

// TestEmenda2HighlightSemAPDesenhaAmarelo prova com o PDFium, e não com a nossa lógica, que a
// marca sem /AP aparece: o render com anotações tem pixels amarelos dentro do quad. O negativo
// plantado é a mesma região no basic.pdf sem anotação, que não pode ter amarelo. Sem o negativo,
// um render sempre amarelo passaria a prova.
func TestEmenda2HighlightSemAPDesenhaAmarelo(t *testing.T) {
	ctx := context.Background()
	const x0, y0, x1, y1 = 72.0, 688.0, 200.0, 700.0

	render := func(path string) *image.RGBA {
		e := newEngine(t)
		t.Cleanup(func() { _ = e.Close() })
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.Close() })
		if err := e.Open(ctx, f); err != nil {
			t.Fatalf("Open: %v", err)
		}
		img, err := e.RenderPage(ctx, 1, engine.RenderOptions{Scale: 1, Annotations: true})
		if err != nil {
			t.Fatalf("RenderPage: %v", err)
		}
		return img
	}

	anotado := render(gravaComWorker(t, "highlight", quadDeReferencia))
	semMarca := render(testdataPath(t, "basic.pdf"))

	altura := float64(anotado.Bounds().Dy())
	if n := contaAmarelo(anotado, x0, y0, x1, y1, altura); n == 0 {
		t.Fatal("render do highlight sem /AP não tem pixel amarelo no quad: o PDFium não desenhou a marca")
	}
	if n := contaAmarelo(semMarca, x0, y0, x1, y1, altura); n != 0 {
		t.Fatalf("negativo plantado falhou: %d pixels amarelos sem anotação na mesma região", n)
	}
}

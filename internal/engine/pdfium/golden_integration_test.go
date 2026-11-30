//go:build integration

package pdfium

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"openlitepdf/internal/engine"
)

// updateGolden regrava testdata/golden/basic-p1.png com o render atual. WHY flag e não variável
// de ambiente: regravar golden é ato explícito e visível na linha de comando; um env var esquecido
// no shell regravaria o golden em silêncio e o teste nunca reprovaria.
var updateGolden = flag.Bool("update-golden", false, "regrava o golden PNG; exige revisão humana do diff visual")

const (
	// toleranciaCanal: diferença máxima por canal que ainda conta como "igual". WHY 2: o rasterizador
	// pode variar a última casa em antialias entre execuções; diferença maior já é mudança de desenho.
	toleranciaCanal = 2
)

// goldenDir resolve testdata/golden a partir deste pacote, igual aos outros testes de integração.
func goldenDir(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "..", "testdata", "golden"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// checkWasmPin lê o hash fixado da primeira linha (formato do shasum: "<hex>  pdfium.wasm") e
// compara com o hash calculado do binário. WHY função pura: o caminho de falha precisa de teste
// negativo sem depender do wasm real.
func checkWasmPin(gotHex string, pinFile []byte) error {
	linha, _, _ := bytes.Cut(pinFile, []byte("\n"))
	campos := strings.Fields(string(linha))
	if len(campos) != 2 || campos[1] != "pdfium.wasm" {
		return fmt.Errorf("pin malformado: quero '<64 hex>  pdfium.wasm' na primeira linha, achei %q", string(linha))
	}
	want := strings.ToLower(campos[0])
	if len(want) != 64 {
		return fmt.Errorf("pin malformado: hash com %d caracteres, quer 64", len(want))
	}
	if _, err := hex.DecodeString(want); err != nil {
		return fmt.Errorf("pin malformado: hash não é hex: %v", err)
	}
	if strings.ToLower(gotHex) != want {
		return fmt.Errorf("pdfium.wasm diverge do pin: fixado %s, calculado %s", want, gotHex)
	}
	return nil
}

// requireWasmPin falha o teste se o pdfium.wasm embutido mudou. WHY: os goldens foram gerados com
// este binário; um binário novo pode mudar o raster ou a busca sem nenhum teste de código acusar.
// Regravar o golden nesse caso é decisão humana, não automática.
func requireWasmPin(t *testing.T) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(goModDir(t), "internal", "pdfium_wasm", "pdfium.wasm"))
	if err != nil {
		t.Fatalf("ler pdfium.wasm: %v", err)
	}
	sum := sha256.Sum256(raw)
	pin, err := os.ReadFile(filepath.Join(goldenDir(t), "pdfium-wasm.sha256"))
	if err != nil {
		t.Fatalf("ler pin do wasm: %v", err)
	}
	if err := checkWasmPin(hex.EncodeToString(sum[:]), pin); err != nil {
		t.Fatalf("o binário pdfium.wasm mudou (%v). Os goldens foram gerados com o binário anterior: "+
			"regenere-os com revisão humana e só então atualize testdata/golden/pdfium-wasm.sha256", err)
	}
}

// diffRGBA compara dois RGBA pixel a pixel. Pixel divergente = algum canal com |diferença| > 2.
// Erro se os tamanhos diferem: comparar imagens de dimensões diferentes não tem sentido.
func diffRGBA(got, want *image.RGBA) (divergent, total int, err error) {
	gs, ws := got.Bounds().Size(), want.Bounds().Size()
	if gs != ws {
		return 0, 0, fmt.Errorf("tamanho diferente: obtido %v, golden %v", gs, ws)
	}
	w, h := gs.X, gs.Y
	total = w * h
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// WHY PixOffset com Min: RGBA pode ter origem não-zero; indexar Pix direto erraria.
			gi := got.PixOffset(got.Bounds().Min.X+x, got.Bounds().Min.Y+y)
			wi := want.PixOffset(want.Bounds().Min.X+x, want.Bounds().Min.Y+y)
			for c := 0; c < 4; c++ {
				d := int(got.Pix[gi+c]) - int(want.Pix[wi+c])
				if d < 0 {
					d = -d
				}
				if d > toleranciaCanal {
					divergent++
					break
				}
			}
		}
	}
	return divergent, total, nil
}

// withinTolerance aceita até 0,1% de pixels divergentes (divergent/total <= 1/1000). WHY multiplicar
// e não dividir: divergent/total em inteiro trunca para 0 e aprovaria qualquer quantidade de divergência.
func withinTolerance(divergent, total int) bool {
	return divergent*1000 <= total
}

// TestWasmHashFixado garante que o binário ainda é o que os goldens assumem.
func TestWasmHashFixado(t *testing.T) {
	requireWasmPin(t)
}

// AC1.2: PNG de basic.pdf página 1 a 144 dpi bate com o golden, dentro da tolerância.
func TestRenderBasicP1BateComGolden(t *testing.T) {
	requireWasmPin(t)
	e := newEngine(t)
	openFixture(t, e, "basic.pdf")
	got, err := e.RenderPage(context.Background(), 1, engine.RenderOptions{Scale: 2, Annotations: true})
	if err != nil {
		t.Fatalf("RenderPage: %v", err)
	}

	golden := filepath.Join(goldenDir(t), "basic-p1.png")
	if *updateGolden {
		var buf bytes.Buffer
		if err := png.Encode(&buf, got); err != nil {
			t.Fatalf("codificar PNG: %v", err)
		}
		if err := os.WriteFile(golden, buf.Bytes(), 0o644); err != nil {
			t.Fatalf("gravar golden: %v", err)
		}
		t.Logf("golden regravado em %s (%dx%d): PRECISA de revisão humana do diff visual antes de commitar", golden, got.Bounds().Dx(), got.Bounds().Dy())
		return
	}

	raw, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("ler golden: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decodificar golden: %v", err)
	}
	// WHY converter: o PNG pode vir em outro modelo de cor (ex.: NRGBA); draw normaliza para RGBA
	// antes do diff por byte.
	want := image.NewRGBA(decoded.Bounds())
	draw.Draw(want, want.Bounds(), decoded, decoded.Bounds().Min, draw.Src)

	divergent, total, err := diffRGBA(got, want)
	if err != nil {
		t.Fatal(err)
	}
	if !withinTolerance(divergent, total) {
		t.Fatalf("render diverge do golden: %d de %d pixels fora de ±%d por canal (limite 0,1%%)", divergent, total, toleranciaCanal)
	}
	t.Logf("render bate com golden: %d de %d pixels divergentes", divergent, total)
}

// Negativos plantados: provam que o pin e o diff reprovam o que deveriam, sem PDFium.
func TestCheckWasmPinPlantado(t *testing.T) {
	const certo = "e6f77e01dce34de05ad62515114152da580b64c23871e3e3e2afef3f7bb88ade"
	pin := []byte(certo + "  pdfium.wasm\n")

	if err := checkWasmPin(certo, pin); err != nil {
		t.Fatalf("hash certo reprovou: %v", err)
	}
	trocado := "f" + certo[1:]
	if err := checkWasmPin(trocado, pin); err == nil {
		t.Fatal("hash trocado passou: o pin não detecta mudança de binário")
	}
	if err := checkWasmPin(certo, []byte{}); err == nil {
		t.Fatal("arquivo de pin vazio passou")
	}
}

func TestDiffRGBAPlantado(t *testing.T) {
	base := func() *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 100, 100))
		for i := range img.Pix {
			img.Pix[i] = 100
		}
		return img
	}
	// somaCanal soma v ao canal R de n pixels, começando do pixel 0 em ordem de linha.
	somaCanal := func(img *image.RGBA, v uint8, n int) {
		for p := 0; p < n; p++ {
			img.Pix[p*4] += v
		}
	}

	t.Run("identica passa", func(t *testing.T) {
		d, tot, err := diffRGBA(base(), base())
		if err != nil || d != 0 || tot != 10000 {
			t.Fatalf("idêntica: divergent=%d total=%d err=%v", d, tot, err)
		}
	})

	t.Run("todos os pixels +2 num canal passa", func(t *testing.T) {
		a, b := base(), base()
		somaCanal(b, 2, 10000)
		d, _, err := diffRGBA(a, b)
		if err != nil || d != 0 {
			t.Fatalf("+2 em todos: divergent=%d err=%v; quer 0", d, err)
		}
		if !withinTolerance(d, 10000) {
			t.Fatal("+2 em todos reprovou na tolerância")
		}
	})

	t.Run("+3 em 11 pixels reprova", func(t *testing.T) {
		a, b := base(), base()
		somaCanal(b, 3, 11)
		d, tot, err := diffRGBA(a, b)
		if err != nil || d != 11 {
			t.Fatalf("+3 em 11: divergent=%d err=%v; quer 11", d, err)
		}
		if withinTolerance(d, tot) {
			t.Fatal("11 de 10000 (0,11%) passou; limite é 0,1%")
		}
	})

	t.Run("+3 em 10 pixels passa", func(t *testing.T) {
		a, b := base(), base()
		somaCanal(b, 3, 10)
		d, tot, err := diffRGBA(a, b)
		if err != nil || d != 10 {
			t.Fatalf("+3 em 10: divergent=%d err=%v; quer 10", d, err)
		}
		if !withinTolerance(d, tot) {
			t.Fatal("10 de 10000 (0,1%) reprovou; limite é inclusivo")
		}
	})

	t.Run("tamanho diferente devolve erro", func(t *testing.T) {
		_, _, err := diffRGBA(image.NewRGBA(image.Rect(0, 0, 100, 100)), image.NewRGBA(image.Rect(0, 0, 100, 99)))
		if err == nil {
			t.Fatal("tamanhos diferentes sem erro")
		}
	})
}

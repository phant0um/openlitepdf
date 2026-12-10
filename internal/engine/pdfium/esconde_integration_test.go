//go:build integration

package pdfium

import (
	"bytes"
	"context"
	"os"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// minimoAmarelo é quanto amarelo a marca de referência precisa ter para contar como desenhada. A
// área do quad tem 128 x 12 pontos, ~1500 pixels; 500 deixa folga para o antialiasing.
const minimoAmarelo = 500

// TestRenderEscondeMarcaGravada prova com o PDFium que esconder uma marca gravada tira o amarelo da
// tela sem tocar no documento, e que o render seguinte sem esconder volta a pintá-la. O arquivo no
// disco fica igual do início ao fim. O negativo plantado é a restauração: sem ela, o terceiro render
// reprova.
func TestRenderEscondeMarcaGravada(t *testing.T) {
	path := gravaComWorker(t, "highlight", quadDeReferencia)
	antes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	e := newEngine(t)
	t.Cleanup(func() { _ = e.Close() })
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	if err := e.Open(context.Background(), f); err != nil {
		t.Fatalf("Open: %v", err)
	}

	anots, err := e.Annotations(1)
	if err != nil || len(anots) != 1 {
		t.Fatalf("Annotations = %d (err %v), quer 1", len(anots), err)
	}
	var q domain.Quad
	copy(q[:], quadDeReferencia)
	chave := domain.AnnotKeyFields(1, domain.Highlight, []domain.Quad{q}, "")

	opt := engine.RenderOptions{Scale: 1, Annotations: true}
	ctx := context.Background()

	img, err := e.RenderPage(ctx, 1, opt)
	if err != nil {
		t.Fatalf("render normal: %v", err)
	}
	altura := float64(img.Bounds().Dy())
	if n := contaAmarelo(img, 72, 688, 200, 700, altura); n < minimoAmarelo {
		t.Fatalf("render normal tem %d pixels amarelos, quer >= %d: a marca nem aparece", n, minimoAmarelo)
	}

	opt.Esconder = []domain.KeyFields{chave}
	escondida, err := e.RenderPage(ctx, 1, opt)
	if err != nil {
		t.Fatalf("render escondido: %v", err)
	}
	if n := contaAmarelo(escondida, 72, 688, 200, 700, altura); n != 0 {
		t.Fatalf("render escondido tem %d pixels amarelos, quer 0", n)
	}

	// WHY sem Esconder de novo: a marca tem de voltar. Se a restauração falhou, a flag Hidden
	// continuou no objeto e este render sai sem a marca, que é exatamente o bug do AC19.3 ao contrário.
	opt.Esconder = nil
	volta, err := e.RenderPage(ctx, 1, opt)
	if err != nil {
		t.Fatalf("render seguinte: %v", err)
	}
	if n := contaAmarelo(volta, 72, 688, 200, 700, altura); n < minimoAmarelo {
		t.Fatalf("render seguinte tem %d pixels amarelos, quer >= %d: a restauração não devolveu a marca", n, minimoAmarelo)
	}

	depois, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(antes, depois) {
		t.Fatal("o arquivo no disco mudou com o render escondido")
	}
}

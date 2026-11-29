package pdfium

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"strconv"
	"testing"

	"github.com/klippa-app/go-pdfium/enums"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// Mapa de tipos: cada tipo do PDFium cai no ActionKind certo, e o desconhecido cai em
// Unknown (não em GoTo), para um valor novo do PDFium nunca virar ação acionável por engano.
func TestActionKindOfMapa(t *testing.T) {
	casos := []struct {
		in   enums.FPDF_ACTION_ACTION
		want domain.ActionKind
	}{
		{enums.FPDF_ACTION_ACTION_GOTO, domain.ActionGoTo},
		{enums.FPDF_ACTION_ACTION_URI, domain.ActionURI},
		{enums.FPDF_ACTION_ACTION_REMOTEGOTO, domain.ActionGoToR},
		{enums.FPDF_ACTION_ACTION_LAUNCH, domain.ActionLaunch},
		{enums.FPDF_ACTION_ACTION_EMBEDDEDGOTO, domain.ActionGoToE},
		{enums.FPDF_ACTION_ACTION_UNSUPPORTED, domain.ActionUnknown},
		{enums.FPDF_ACTION_ACTION(99), domain.ActionUnknown},
	}
	for _, c := range casos {
		if got := actionKindOf(c.in); got != c.want {
			t.Errorf("actionKindOf(%d) = %v; quer %v", c.in, got, c.want)
		}
	}
}

// Guarda de ciclo: um handle repetido não entra de novo. Negativo plantado: sem a guarda,
// o segundo admit daria true e a enumeração voltaria ao mesmo bookmark sem fim.
func TestWalkGuardCortaCiclo(t *testing.T) {
	g := newWalkGuard()
	if !g.admit("a") {
		t.Fatal("primeiro bookmark tem que entrar")
	}
	if g.admit("a") {
		t.Fatal("handle repetido entrou de novo: ciclo não cortado")
	}
	if g.truncated {
		t.Fatal("ciclo não é truncamento: não há conteúdo perdido")
	}
}

// Teto de itens: no limite o próximo bookmark é cortado e a flag de truncamento sobe.
func TestWalkGuardTetoDeItens(t *testing.T) {
	g := newWalkGuard()
	for i := 0; i < maxOutlineItems; i++ {
		if !g.admit(strconv.Itoa(i)) {
			t.Fatalf("item %d cortado antes do teto", i)
		}
	}
	if g.admit("extra") {
		t.Fatal("item acima do teto entrou")
	}
	if !g.truncated {
		t.Fatal("teto batido e truncated falso")
	}
}

// Teto de profundidade: 63 ainda desce, 64 corta.
func TestWalkGuardProfundidade(t *testing.T) {
	g := newWalkGuard()
	if g.tooDeep(maxOutlineDepth - 1) {
		t.Fatal("profundidade abaixo do teto foi cortada")
	}
	if !g.tooDeep(maxOutlineDepth) {
		t.Fatal("profundidade no teto não foi cortada")
	}
	if !g.truncated {
		t.Fatal("corte por profundidade sem truncated")
	}
}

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

// Tabela de subtipos: cada enum do PDFium vira o nome PDF do /Subtype, e o que não está na
// tabela vira "Unknown". WHY a tabela inteira: um nome trocado (ex.: "PolyLine" vs "Polyline")
// faz o painel tratar o subtipo errado sem nenhum erro visível.
func TestSubtypeNameTabela(t *testing.T) {
	casos := []struct {
		t    enums.FPDF_ANNOTATION_SUBTYPE
		want string
	}{
		{enums.FPDF_ANNOT_SUBTYPE_UNKNOWN, "Unknown"},
		{enums.FPDF_ANNOT_SUBTYPE_TEXT, "Text"},
		{enums.FPDF_ANNOT_SUBTYPE_LINK, "Link"},
		{enums.FPDF_ANNOT_SUBTYPE_FREETEXT, "FreeText"},
		{enums.FPDF_ANNOT_SUBTYPE_LINE, "Line"},
		{enums.FPDF_ANNOT_SUBTYPE_SQUARE, "Square"},
		{enums.FPDF_ANNOT_SUBTYPE_CIRCLE, "Circle"},
		{enums.FPDF_ANNOT_SUBTYPE_POLYGON, "Polygon"},
		{enums.FPDF_ANNOT_SUBTYPE_POLYLINE, "PolyLine"},
		{enums.FPDF_ANNOT_SUBTYPE_HIGHLIGHT, "Highlight"},
		{enums.FPDF_ANNOT_SUBTYPE_UNDERLINE, "Underline"},
		{enums.FPDF_ANNOT_SUBTYPE_SQUIGGLY, "Squiggly"},
		{enums.FPDF_ANNOT_SUBTYPE_STRIKEOUT, "StrikeOut"},
		{enums.FPDF_ANNOT_SUBTYPE_STAMP, "Stamp"},
		{enums.FPDF_ANNOT_SUBTYPE_CARET, "Caret"},
		{enums.FPDF_ANNOT_SUBTYPE_INK, "Ink"},
		{enums.FPDF_ANNOT_SUBTYPE_POPUP, "Popup"},
		{enums.FPDF_ANNOT_SUBTYPE_FILEATTACHMENT, "FileAttachment"},
		{enums.FPDF_ANNOT_SUBTYPE_SOUND, "Sound"},
		{enums.FPDF_ANNOT_SUBTYPE_MOVIE, "Movie"},
		{enums.FPDF_ANNOT_SUBTYPE_WIDGET, "Widget"},
		{enums.FPDF_ANNOT_SUBTYPE_SCREEN, "Screen"},
		{enums.FPDF_ANNOT_SUBTYPE_PRINTERMARK, "PrinterMark"},
		{enums.FPDF_ANNOT_SUBTYPE_TRAPNET, "TrapNet"},
		{enums.FPDF_ANNOT_SUBTYPE_WATERMARK, "Watermark"},
		{enums.FPDF_ANNOT_SUBTYPE_THREED, "3D"},
		{enums.FPDF_ANNOT_SUBTYPE_RICHMEDIA, "RichMedia"},
		{enums.FPDF_ANNOT_SUBTYPE_XFAWIDGET, "XFAWidget"},
		{enums.FPDF_ANNOT_SUBTYPE_REDACT, "Redact"},
		{enums.FPDF_ANNOTATION_SUBTYPE(999), "Unknown"},
		{enums.FPDF_ANNOTATION_SUBTYPE(-1), "Unknown"},
	}
	for _, c := range casos {
		if got := subtypeName(c.t); got != c.want {
			t.Errorf("subtypeName(%d) = %q; quer %q", int(c.t), got, c.want)
		}
	}
}

// normalizeCA: ausente vale 1 (padrão do PDF); NaN, negativo e acima de 1 viram 0 (hostil,
// invisível pelo lado seguro da Emenda 1); os valores válidos passam sem mudança.
func TestNormalizeCATabela(t *testing.T) {
	casos := []struct {
		name string
		v    float64
		has  bool
		want float64
	}{
		{"ausente vale 1", 0, false, 1},
		{"ausente ignora valor lixo", 0.3, false, 1},
		{"1 passa", 1, true, 1},
		{"0,5 passa", 0.5, true, 0.5},
		{"0 passa", 0, true, 0},
		{"negativo vira 0", -0.5, true, 0},
		{"acima de 1 vira 0", 1.5, true, 0},
		{"+Inf vira 0", math.Inf(1), true, 0},
		{"-Inf vira 0", math.Inf(-1), true, 0},
		{"NaN vira 0", math.NaN(), true, 0},
	}
	for _, c := range casos {
		if got := normalizeCA(c.v, c.has); got != c.want {
			t.Errorf("%s: normalizeCA(%v, %v) = %v; quer %v", c.name, c.v, c.has, got, c.want)
		}
	}
}

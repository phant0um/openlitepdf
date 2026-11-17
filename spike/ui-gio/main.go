// Spike DESCARTÁVEL (F3 onda 3a): testa se Gio aguenta o núcleo da UI do OpenLitePDF.
// Não é código de produção. Não há testes: a validação é visual (checklist em docs/spike/f3-ui.md).
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"os"
	"path/filepath"

	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/x/explorer"
)

const (
	pageWpt  = 612.0 // largura carta em pt; a página é desenhada em dp, então escala com o zoom
	pageHpt  = 792.0
	numPages = 50 // simula 50 páginas: a rolagem é o teste principal
	minZoom  = 0.5
	maxZoom  = 3.0
	pageGap  = 16 // dp entre páginas
)

// selection guarda o retângulo arrastado, em pixels locais da página que o originou.
type selection struct {
	page           int
	active         bool
	x0, y0, x1, y1 float32
}

type state struct {
	scale   float32
	imgOp   paint.ImageOp
	tags    []int // um tag por página: o ponteiro é o endereço da fatia, estável entre frames
	rootTag int   // tag do teclado; atalhos Cmd+ chegam aqui porque têm o foco
	sel     selection
	drag    bool
	exp     *explorer.Explorer
	w       *app.Window
}

func main() {
	go func() {
		if err := run(); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

func run() error {
	w := new(app.Window)
	w.Option(app.Title("OpenLitePDF spike (Gio)"), app.Size(unit.Dp(1000), unit.Dp(800)))
	st := &state{
		scale: 1.0,
		tags:  make([]int, numPages),
		exp:   explorer.NewExplorer(w),
		w:     w,
	}
	st.imgOp = paint.NewImageOp(loadPage())

	var ops op.Ops
	for {
		evt := w.Event()
		// DIÁLOGO: o explorer precisa ver todo evento do window para casar a resposta do picker.
		st.exp.ListenEvents(evt)
		switch e := evt.(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			st.layout(gtx, e.Source)
			e.Frame(gtx.Ops)
		}
	}
}

// loadPage usa testdata/page.png se existir; senão desenha página sintética
// (branca com faixas cinza) — o próprio spike do motor não grava PNG.
func loadPage() image.Image {
	if f, err := os.Open(filepath.Join("testdata", "page.png")); err == nil {
		defer f.Close()
		if img, err := png.Decode(f); err == nil {
			return img
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, 1224, 1584))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	gray := color.RGBA{0x55, 0x55, 0x55, 0xff}
	for y := 180; y < 1500; y += 40 {
		for yy := y; yy < y+14; yy++ {
			for x := 150; x < 1074; x++ {
				img.SetRGBA(x, yy, gray)
			}
		}
	}
	return img
}

func (st *state) layout(gtx layout.Context, src input.Source) layout.Dimensions {
	st.handleKeys(gtx, src)

	// FOCO: o tag raiz precisa de foco para receber key.Filter; sem FocusOp o Cmd+ não chega.
	event.Op(gtx.Ops, &st.rootTag)
	// FOCO: Execute é comando do Source (não op); pedir foco todo frame é barato e cobre perda de foco.
	src.Execute(key.FocusCmd{Tag: &st.rootTag})

	// Rolagem: layout.List só cria os itens visíveis, então 50 páginas grandes não pesam por frame.
	list := layout.List{Axis: layout.Vertical}
	return list.Layout(gtx, numPages, func(gtx layout.Context, i int) layout.Dimensions {
		return st.layoutPage(gtx, src, i)
	})
}

func (st *state) layoutPage(gtx layout.Context, src input.Source, i int) layout.Dimensions {
	wPx := gtx.Dp(unit.Dp(pageWpt * st.scale))
	hPx := gtx.Dp(unit.Dp(pageHpt * st.scale))
	gapPx := gtx.Dp(unit.Dp(pageGap))
	x := (gtx.Constraints.Max.X - wPx) / 2
	if x < 0 {
		x = 0
	}
	tag := &st.tags[i]

	// Eventos de ponteiro desta página: coordenadas são locais ao clip da página.
	for {
		ev, ok := src.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Drag | pointer.Release})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Press:
			// OVERLAY: começa um retângulo novo; o anterior some ao começar outro.
			st.sel = selection{page: i, active: true, x0: pe.Position.X, y0: pe.Position.Y, x1: pe.Position.X, y1: pe.Position.Y}
			st.drag = true
		case pointer.Drag:
			if st.drag && st.sel.page == i {
				st.sel.x1, st.sel.y1 = pe.Position.X, pe.Position.Y
			}
		case pointer.Release:
			// Soltar mantém o retângulo: só o drag para de atualizar.
			st.drag = false
			if st.sel.page == i {
				st.sel.x1, st.sel.y1 = pe.Position.X, pe.Position.Y
			}
		}
		st.w.Invalidate()
	}

	off := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
	pageStack := clip.Rect(image.Rect(0, 0, wPx, hPx)).Push(gtx.Ops)

	// IMAGEM: ImageOp preenche o clip; a página ocupa wPx×hPx, então o zoom é só o clip.
	st.imgOp.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)

	// OVERLAY: retângulo amarelo semitransparente desenhado por cima da página.
	if st.sel.active && st.sel.page == i {
		r := image.Rect(int(st.sel.x0), int(st.sel.y0), int(st.sel.x1), int(st.sel.y1))
		rs := clip.Rect(r).Push(gtx.Ops)
		paint.ColorOp{Color: color.NRGBA{R: 255, G: 220, B: 0, A: 110}}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		rs.Pop()
	}

	// INPUT: o InputOp registra o tag da página na área dela para receber arraste.
	event.Op(gtx.Ops, tag)
	pageStack.Pop()
	off.Pop()

	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, hPx+gapPx)}
}

// handleKeys trata Cmd+=, Cmd+-, Cmd+O. O foco fica no tag raiz (ver layout).
func (st *state) handleKeys(gtx layout.Context, src input.Source) {
	for {
		ev, ok := src.Event(key.Filter{Focus: &st.rootTag, Name: "=", Required: key.ModCommand})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			st.setZoom(st.scale * 1.25)
		}
	}
	for {
		ev, ok := src.Event(key.Filter{Focus: &st.rootTag, Name: "-", Required: key.ModCommand})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			st.setZoom(st.scale / 1.25)
		}
	}
	for {
		ev, ok := src.Event(key.Filter{Focus: &st.rootTag, Name: "O", Required: key.ModCommand})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			go st.openFile()
		}
	}
}

func (st *state) setZoom(z float32) {
	if z < minZoom {
		z = minZoom
	}
	if z > maxZoom {
		z = maxZoom
	}
	st.scale = z
	// ZOOM: a escala mudou; o próximo frame redesenha com o novo tamanho em dp.
	st.w.Invalidate()
}

// openFile abre o picker nativo do macOS. ChooseFile devolve um ReadCloser; se for
// *os.File, o caminho sai de Name(). Se o explorer trocar o tipo, imprime o tipo.
func (st *state) openFile() {
	rc, err := st.exp.ChooseFile("pdf")
	if err != nil {
		log.Printf("abrir arquivo: %v", err)
		return
	}
	defer rc.Close()
	if f, ok := rc.(*os.File); ok {
		os.Stderr.WriteString("arquivo escolhido: " + f.Name() + "\n")
	} else {
		os.Stderr.WriteString("arquivo escolhido (caminho indisponível, tipo " + typeName(rc) + ")\n")
	}
	_, _ = io.Copy(io.Discard, rc)
	st.w.Invalidate()
}

func typeName(v any) string {
	return fmt.Sprintf("%T", v)
}

// DROP: não suportado nesta versão. Gio v0.10.3 tem io/transfer (DataEvent),
// mas é transferência entre apps dentro do Gio, não drop de arquivo do Finder no macOS;
// não há registro de tipos arrastáveis (NSFilenamesPboardType) em app/. Por isso não há código aqui.

// MENU: não suportado. Gio v0.10.3 não expõe barra de menu nativa do macOS.
// Os atalhos Cmd+ acima são o substituto.

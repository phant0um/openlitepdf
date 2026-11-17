// Spike DESCARTÁVEL da onda 3b (F3): UI com Fyne, espelho da onda 3a (Gio).
// Não é código de produção. Objetivo: medir o que o Fyne v2.8.2 entrega no macOS
// para imagem grande + rolagem, zoom, overlay, diálogo, drop, menu e atalhos.
package main

import (
	"fmt"
	"image"
	"image/color"
	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
)

const (
	// Mesmas dimensões da página simulada do spike Gio: 1224x1584 px.
	pageW = 1224
	pageH = 1584
	// Tamanho lógico em dp a 1x. Fyne escala pelo fator de tela (HiDPI automático).
	// Proporção 1224:1584 mantida: 612 x 792 dp.
	baseW float32 = 612
	baseH float32 = 792

	pageCount = 50
	zoomMin   = 0.5
	zoomMax   = 3.0
	zoomStep  = 0.25
)

// makePage gera a página uma vez; as 50 cópias compartilham o mesmo buffer
// para não multiplicar memória. Branca com faixas cinza, igual ao spike Gio.
func makePage() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, pageW, pageH))
	for i := range img.Pix {
		img.Pix[i] = 255 // branco opaco em todos os canais
	}
	gray := color.RGBA{R: 128, G: 128, B: 128, A: 255}
	for y := 100; y+24 < pageH-100; y += 60 {
		for dy := 0; dy < 24; dy++ {
			for x := 100; x < pageW-100; x++ {
				img.SetRGBA(x, y+dy, gray)
			}
		}
	}
	return img
}

// pageWidget é uma página que também funciona como área de seleção.
// Implementa desktop.Mouseable e fyne.Draggable: o arrasto desenha um retângulo
// amarelo semitransparente que permanece após soltar o botão.
type pageWidget struct {
	widget.BaseWidget
	img    *canvas.Image
	sel    *canvas.Rectangle
	scale  float32
	start  fyne.Position
	end    fyne.Position
	hasSel bool
}

func newPageWidget(src *image.RGBA) *pageWidget {
	img := canvas.NewImageFromImage(src)
	// Contain: a imagem preenche o widget mantendo proporção, sem cortar.
	img.FillMode = canvas.ImageFillContain
	img.ScaleMode = canvas.ImageScaleSmooth

	sel := canvas.NewRectangle(color.NRGBA{R: 255, G: 220, B: 0, A: 110})
	sel.Hide()

	p := &pageWidget{img: img, sel: sel, scale: 1}
	// ExtendBaseWidget liga o widget à sua própria implementação de CreateRenderer.
	// Sem isso, o BaseWidget não chama o renderer desta struct.
	p.ExtendBaseWidget(p)
	return p
}

func (p *pageWidget) pageSize() fyne.Size {
	return fyne.NewSize(baseW*p.scale, baseH*p.scale)
}

func (p *pageWidget) CreateRenderer() fyne.WidgetRenderer {
	return &pageRenderer{p: p}
}

// MouseDown inicia a seleção só com botão primário; posição vem relativa ao widget.
func (p *pageWidget) MouseDown(ev *desktop.MouseEvent) {
	if ev.Button != desktop.MouseButtonPrimary {
		return
	}
	p.start = ev.Position
	p.end = ev.Position
	p.hasSel = true
	p.updateSel()
}

func (p *pageWidget) MouseUp(_ *desktop.MouseEvent) {}

// Dragged atualiza a ponta da seleção; o retângulo segue o ponteiro.
func (p *pageWidget) Dragged(ev *fyne.DragEvent) {
	if !p.hasSel {
		return
	}
	p.end = ev.Position
	p.updateSel()
}

// DragEnd não limpa a seleção: a spec pede que o retângulo fique após soltar.
func (p *pageWidget) DragEnd() {}

// updateSel converte o par início/fim em retângulo normalizado (x0,y0 sempre no canto superior esquerdo).
func (p *pageWidget) updateSel() {
	if !p.hasSel {
		p.sel.Hide()
		return
	}
	x0, y0 := min(p.start.X, p.end.X), min(p.start.Y, p.end.Y)
	x1, y1 := max(p.start.X, p.end.X), max(p.start.Y, p.end.Y)
	p.sel.Move(fyne.NewPos(x0, y0))
	p.sel.Resize(fyne.NewSize(x1-x0, y1-y0))
	p.sel.Show()
	p.sel.Refresh()
}

type pageRenderer struct {
	p *pageWidget
}

func (r *pageRenderer) Layout(size fyne.Size) {
	r.p.img.Resize(size)
	r.p.updateSel()
}

func (r *pageRenderer) MinSize() fyne.Size {
	return r.p.pageSize()
}

func (r *pageRenderer) Refresh() {
	r.p.img.Refresh()
	r.p.sel.Refresh()
}

func (r *pageRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.p.img, r.p.sel}
}

func (r *pageRenderer) Destroy() {}

// viewer guarda o estado de zoom e as páginas para redimensionar tudo junto.
type viewer struct {
	box   *fyne.Container
	pages []*pageWidget
	zoom  float32
}

func (v *viewer) setZoom(z float32) {
	z = max(zoomMin, min(zoomMax, z))
	if z == v.zoom {
		return
	}
	v.zoom = z
	for _, p := range v.pages {
		p.scale = z
		p.Refresh()
	}
	// MinSize mudou: o VBox precisa refazer o layout para o scroll recalcular o conteúdo.
	v.box.Refresh()
	fmt.Fprintf(os.Stderr, "zoom: %.2fx\n", z)
}

// openPDF abre o seletor de arquivos com filtro .pdf e imprime o URI escolhido.
// Em macOS o Fyne 2.8.2 não tem override nativo (file_xdg_notflatpak.go devolve false),
// então o diálogo é o desenhado pelo próprio Fyne.
func openPDF(w fyne.Window) {
	d := dialog.NewFileOpen(func(rc fyne.URIReadCloser, err error) {
		if err != nil {
			fmt.Fprintln(os.Stderr, "open erro:", err)
			return
		}
		if rc == nil {
			return // cancelado
		}
		defer rc.Close()
		fmt.Fprintln(os.Stderr, "open uri:", rc.URI().String())
	}, w)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".pdf"}))
	d.Resize(fyne.NewSize(800, 600))
	d.Show()
}

func main() {
	a := app.New()
	w := a.NewWindow("OpenLitePDF spike (Fyne)")
	w.Resize(fyne.NewSize(1000, 800))

	src := makePage()
	v := &viewer{zoom: 1}
	objs := make([]fyne.CanvasObject, 0, pageCount)
	for i := 0; i < pageCount; i++ {
		p := newPageWidget(src)
		v.pages = append(v.pages, p)
		objs = append(objs, p)
	}
	v.box = container.NewVBox(objs...)
	w.SetContent(container.NewVScroll(v.box))

	// Atalhos Cmd via CustomShortcut. KeyEqual é "=", KeyMinus é "-" (key.go do Fyne).
	c := w.Canvas()
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyEqual, Modifier: fyne.KeyModifierSuper},
		func(fyne.Shortcut) { v.setZoom(v.zoom + zoomStep) })
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyMinus, Modifier: fyne.KeyModifierSuper},
		func(fyne.Shortcut) { v.setZoom(v.zoom - zoomStep) })
	c.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyO, Modifier: fyne.KeyModifierSuper},
		func(fyne.Shortcut) { openPDF(w) })

	// Drop do Finder: Fyne entrega URIs de arquivos arrastados para a janela.
	w.SetOnDropped(func(pos fyne.Position, uris []fyne.URI) {
		for _, u := range uris {
			fmt.Fprintln(os.Stderr, "drop uri:", u.String())
		}
	})

	// Menu nativo: Fyne mapeia para a barra de menus do macOS.
	w.SetMainMenu(fyne.NewMainMenu(
		fyne.NewMenu("Arquivo",
			fyne.NewMenuItem("Abrir…", func() { openPDF(w) }),
		),
	))

	w.ShowAndRun()
}

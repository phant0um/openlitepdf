package ui

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"openlitepdf/internal/ui/edicao"
)

// multiplica devolve o trecho r de src com cada pixel multiplicado pela cor c (canal a canal,
// c/255). WHY multiplicar e não pintar por cima com alfa: um marca-texto de verdade só escurece o
// papel. Com a camada translúcida, o preto das letras virava metade da cor do realce, e o texto
// aparecia pintado. Na multiplicação o preto (0) continua 0 e o branco (255) vira a própria cor,
// igual ao /BM Multiply que os leitores de PDF usam para realce. HOW: r é recortado aos limites de
// src; o resultado começa em (0,0), do tamanho do recorte.
func multiplica(src *image.RGBA, r image.Rectangle, c color.NRGBA) *image.RGBA {
	r = r.Intersect(src.Bounds())
	dst := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		si := src.PixOffset(r.Min.X, r.Min.Y+y)
		di := dst.PixOffset(0, y)
		for x := 0; x < r.Dx(); x++ {
			p := src.Pix[si : si+4 : si+4]
			q := dst.Pix[di : di+4 : di+4]
			// +127 arredonda a divisão inteira; sem ele 255*255/255 daria certo, mas 200*128 perderia meio ponto.
			q[0] = uint8((uint32(p[0])*uint32(c.R) + 127) / 255)
			q[1] = uint8((uint32(p[1])*uint32(c.G) + 127) / 255)
			q[2] = uint8((uint32(p[2])*uint32(c.B) + 127) / 255)
			q[3] = p[3]
			si += 4
			di += 4
		}
	}
	return dst
}

// pintaRealce desenha o realce pendente multiplicando o pixel da página já renderizada. img cobre a
// página inteira em wPx de largura na tela, então a razão img/wPx leva o retângulo da tela para o
// pixel da imagem, e a escala inversa traz o trecho multiplicado de volta. Sem imagem (página
// carregando) cai na camada translúcida, que é melhor que realce nenhum.
func pintaRealce(gtx layout.Context, img *image.RGBA, wPx int, f edicao.Forma) {
	if img == nil || wPx <= 0 {
		preencheForma(gtx, f)
		return
	}
	r := image.Rect(gtx.Dp(unit.Dp(f.R.X0)), gtx.Dp(unit.Dp(f.R.Y0)), gtx.Dp(unit.Dp(f.R.X1)), gtx.Dp(unit.Dp(f.R.Y1)))
	k := float32(img.Bounds().Dx()) / float32(wPx)
	ri := image.Rect(int(float32(r.Min.X)*k), int(float32(r.Min.Y)*k), int(float32(r.Max.X)*k+0.999), int(float32(r.Max.Y)*k+0.999))
	ri = ri.Intersect(img.Bounds())
	if ri.Empty() {
		return
	}
	c := corDaFormaCor(f)
	c.A = 0xff
	trecho := multiplica(img, ri, c)
	// HOW: posiciona no canto do trecho em px de tela e escala 1/k, para o trecho ocupar o mesmo
	// lugar que ocupa na página desenhada.
	t := f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(1/k, 1/k)).Offset(f32.Pt(float32(ri.Min.X)/k, float32(ri.Min.Y)/k))
	defer op.Affine(t).Push(gtx.Ops).Pop()
	paint.NewImageOp(trecho).Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

package engine

import (
	"math"
	"testing"

	"openlitepdf/internal/domain"
)

// FuzzAnnotVisible prova a decisão de visibilidade da duplicata (ADR 0005, Emendas 1 e 2) contra
// as regras que ela mesma declara: bits de ocultação, /OC, /CA, área do Rect e /AP. WHY: uma
// anotação oculta contada como visível faz o app suprimir uma marca nova por causa de uma
// duplicata que o leitor nem mostra; e o contrário apaga o aviso de duplicata real.
func FuzzAnnotVisible(f *testing.F) {
	f.Add(uint32(0), "Highlight", 1.0, false, false, false, 0.0, 0.0, 10.0, 10.0)
	f.Add(uint32(FlagHidden), "Highlight", 1.0, false, false, false, 0.0, 0.0, 10.0, 10.0)
	f.Add(uint32(FlagInvisible), "Highlight", 1.0, false, false, false, 0.0, 0.0, 10.0, 10.0)
	f.Add(uint32(FlagNoView), "Text", 1.0, false, false, false, 0.0, 0.0, 10.0, 10.0)
	f.Add(uint32(FlagPrint), "Text", 1.0, false, false, false, 0.0, 0.0, 10.0, 10.0)
	f.Add(uint32(0), "Highlight", 1.0, true, false, false, 0.0, 0.0, 10.0, 10.0)   // /OC
	f.Add(uint32(0), "Highlight", 0.09, false, false, false, 0.0, 0.0, 10.0, 10.0) // /CA abaixo do limiar
	f.Add(uint32(0), "Highlight", 0.1, false, false, false, 0.0, 0.0, 10.0, 10.0)  // /CA no limiar
	f.Add(uint32(0), "Highlight", math.NaN(), false, false, false, 0.0, 0.0, 10.0, 10.0)
	f.Add(uint32(0), "Highlight", 1.0, false, false, false, math.NaN(), 0.0, 10.0, 10.0) // Rect NaN
	f.Add(uint32(0), "Square", 1.0, false, false, false, 0.0, 0.0, 10.0, 10.0)           // sem /AP e fora da lista
	f.Add(uint32(0), "Square", 1.0, false, true, false, 0.0, 0.0, 10.0, 10.0)            // /AP vazio
	f.Add(uint32(0), "Square", 1.0, false, true, true, 0.0, 0.0, 10.0, 10.0)             // /AP desenhável
	f.Add(uint32(0), "Highlight", 1.0, false, false, false, 5.0, 5.0, 5.0, 9.0)          // área zero
	f.Add(uint32(0), "Highlight", 1.0, false, false, false, 10.0, 10.0, 0.0, 0.0)        // Rect invertido
	f.Fuzz(func(t *testing.T, flags uint32, subtype string, ca float64, hasOC, hasAP, apDrawable bool, x0, y0, x1, y1 float64) {
		a := AnnotInfo{
			Subtype:    subtype,
			Flags:      AnnotFlags(flags),
			CA:         ca,
			HasOC:      hasOC,
			HasAP:      hasAP,
			APDrawable: apDrawable,
			Rect:       domain.Rect{X0: x0, Y0: y0, X1: x1, Y1: y1},
		}
		vis := a.Visible()
		if vis != a.Visible() {
			t.Fatalf("Visible não é determinístico: %+v", a)
		}
		// Cada regra de exclusão precisa valer por si: nenhuma depende de outra para barrar.
		if flags&uint32(FlagInvisible|FlagHidden|FlagNoView) != 0 && vis {
			t.Fatalf("anotação oculta por bit de /F contou como visível: flags=%#x", flags)
		}
		if hasOC && vis {
			t.Fatalf("anotação com /OC contou como visível")
		}
		// !(ca >= limiar) em vez de ca < limiar: NaN falha no >= e portanto é tratado como invisível.
		if !(ca >= minVisibleCA) && vis {
			t.Fatalf("/CA %v (abaixo do limiar ou NaN) contou como visível", ca)
		}
		if !(rectArea(a.Rect) > 0) && vis {
			t.Fatalf("Rect de área não positiva (%v) contou como visível: %+v", rectArea(a.Rect), a.Rect)
		}
		if vis && !a.aparenciaVisivel() {
			t.Fatalf("Visible true sem aparência visível: %+v", a)
		}
	})
}

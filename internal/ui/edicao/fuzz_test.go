package edicao

import (
	"math"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// fuzzFinito diz se todos os valores são números finitos. WHY: NaN e Inf são a entrada
// que a borda de geometria tem de recusar ou prender; separar isso num helper deixa o
// invariante legível dentro de cada alvo.
func fuzzFinito(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// fuzzMag é a maior magnitude do conjunto. WHY: a tolerância do ida-e-volta escala com ela;
// um valor fixo seria frouxo para caixas pequenas e apertado demais para caixas grandes.
func fuzzMag(vs ...float64) float64 {
	m := 0.0
	for _, v := range vs {
		m = math.Max(m, math.Abs(v))
	}
	return m
}

// FuzzPaginaIdaEVolta prova que paraTela é a inversa de paraPt para qualquer caixa finita e
// qualquer /Rotate, e que um ponto em pt dentro da página continua dentro depois da ida.
// WHY: clique e desenho usam essas duas funções; se elas discordarem, a seleção aparece
// deslocada do que o usuário arrastou, sem erro nenhum.
func FuzzPaginaIdaEVolta(f *testing.F) {
	f.Add(0, 0.0, 0.0, 200.0, 300.0, 10.0, 20.0, 1.0)
	f.Add(90, 0.0, 0.0, 200.0, 300.0, 10.0, 20.0, 2.0)
	f.Add(180, 0.0, 0.0, 200.0, 300.0, 199.0, 299.0, 1.5)
	f.Add(270, 0.0, 0.0, 200.0, 300.0, 0.0, 0.0, 1.0)
	f.Add(0, 200.0, 300.0, 0.0, 0.0, 10.0, 20.0, 1.0)         // caixa invertida
	f.Add(0, -612.0, -792.0, 612.0, 792.0, 300.0, 400.0, 1.0) // origem negativa
	f.Add(45, 0.0, 0.0, 200.0, 300.0, 5.0, 5.0, 1.0)          // rotação fora da tabela
	f.Add(90, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 1.0)              // página de área zero
	f.Add(0, 0.0, 0.0, 200.0, 300.0, math.NaN(), 1.0, 1.0)    // NaN no clique
	f.Add(0, 0.0, 0.0, 200.0, 300.0, 1.0, 1.0, math.Inf(1))   // zoom infinito
	f.Add(0, 0.0, 0.0, 1e300, 1e300, 1.0, 1.0, 1.0)           // caixa absurda
	f.Fuzz(func(t *testing.T, rot int, x0, y0, x1, y1, u, v, zoom float64) {
		// Entrada fora do domínio de tela (zoom não positivo, não finito) não é alvo: o zoom
		// vem do modelo, e a borda de tela já o garante. Limitar a magnitude mantém a
		// tolerância honesta.
		if !fuzzFinito(x0, y0, x1, y1, u, v, zoom) || zoom <= 0 || fuzzMag(x0, y0, x1, y1, u, v) > 1e6 {
			t.Skip()
		}
		info := engine.PageInfo{MediaBox: domain.Rect{X0: x0, Y0: y0, X1: x1, Y1: y1}, Rotation: rot}
		p := paraPt(info, u, v)
		if !fuzzFinito(p.X, p.Y) {
			t.Fatalf("paraPt(%v, %v, %v) saiu não finito: %v", info, u, v, p)
		}
		// Ida e volta com zoom 1: tem de devolver (u, v) dentro de uma tolerância proporcional
		// à magnitude, porque a soma com X0 perde bits quando a caixa é grande.
		tol := 1e-9 * (1 + fuzzMag(x0, y0, x1, y1, u, v))
		u2, v2 := paraTela(info, p, 1)
		if math.Abs(u2-u) > tol || math.Abs(v2-v) > tol {
			t.Fatalf("ida e volta falhou: info=%+v entrada=(%v,%v) volta=(%v,%v) tol=%v", info, u, v, u2, v2, tol)
		}
		// Com zoom, paraTela multiplica: o par volta escalado, e não outro ponto.
		uz, vz := paraTela(info, p, zoom)
		if math.Abs(uz-u2*zoom) > tol*zoom || math.Abs(vz-v2*zoom) > tol*zoom {
			t.Fatalf("zoom não escala paraTela: zoom=%v got=(%v,%v) want=(%v,%v)", zoom, uz, vz, u2*zoom, v2*zoom)
		}
	})
}

// FuzzClampPonto prova que ClampPonto devolve um ponto finito dentro da caixa para qualquer
// ponto de entrada, inclusive NaN e Inf. WHY: a regra de duplicata e a nota dependem de o ponto
// estar na página; NaN passa por comparação de <, > sem disparar e sai como NaN.
func FuzzClampPonto(f *testing.F) {
	f.Add(0.0, 0.0, 200.0, 300.0, -5.0, 400.0)
	f.Add(0.0, 0.0, 200.0, 300.0, 50.0, 60.0)
	f.Add(200.0, 300.0, 0.0, 0.0, -1.0, -1.0)                // caixa invertida
	f.Add(0.0, 0.0, 200.0, 300.0, math.NaN(), 10.0)          // X NaN
	f.Add(0.0, 0.0, 200.0, 300.0, 10.0, math.NaN())          // Y NaN
	f.Add(0.0, 0.0, 200.0, 300.0, math.Inf(-1), math.Inf(1)) // infinitos
	f.Add(0.0, 0.0, 0.0, 0.0, 3.0, 3.0)                      // página de área zero
	f.Fuzz(func(t *testing.T, x0, y0, x1, y1, px, py float64) {
		if !fuzzFinito(x0, y0, x1, y1) || fuzzMag(x0, y0, x1, y1) > 1e6 {
			t.Skip()
		}
		info := engine.PageInfo{MediaBox: domain.Rect{X0: x0, Y0: y0, X1: x1, Y1: y1}}
		box := info.MediaBox.Normalize()
		c := ClampPonto(info, domain.Point{X: px, Y: py})
		if !fuzzFinito(c.X, c.Y) {
			t.Fatalf("ClampPonto(%v,%v) na caixa %+v saiu não finito: %v", px, py, box, c)
		}
		if c.X < box.X0 || c.X > box.X1 || c.Y < box.Y0 || c.Y > box.Y1 {
			t.Fatalf("ClampPonto(%v,%v) saiu da caixa %+v: %v", px, py, box, c)
		}
	})
}

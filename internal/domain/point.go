package domain

import "math"

// Point é um ponto em coordenadas de página, em pontos, com origem embaixo à esquerda, como
// Rect e Quad. WHY existir no domínio: a UI converte o clique em ponto de página e o motor
// recebe o arrasto; os dois precisam do mesmo tipo, sem o motor depender da UI.
type Point struct{ X, Y float64 }

// Finito diz se as duas coordenadas são números reais. WHY uma função e não checagem solta em
// cada motor: NaN passa por qualquer comparação, então sem este teste um ponto NaN viraria uma
// seleção vazia em silêncio, e o usuário não saberia que o clique foi descartado.
func (p Point) Finito() bool {
	return !math.IsNaN(p.X) && !math.IsInf(p.X, 0) && !math.IsNaN(p.Y) && !math.IsInf(p.Y, 0)
}

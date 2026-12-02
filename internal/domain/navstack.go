package domain

import "math"

// Limites de zoom da leitura. WHY 25% a 400%: abaixo de 25% a página vira um borrão sem leitura;
// acima de 400% um letter ultrapassa o teto de 64 MP já em páginas comuns. A tela usa estes
// mesmos valores (viewer.MinZoom/MaxZoom), para que nenhuma posição guardada seja um zoom que a
// tela não alcança.
const (
	MinZoom = 0.25
	MaxZoom = 4.0
)

// MaxNavDepth é o teto de voltas guardadas. Sem ele, uma sessão longa com muitos
// saltos cresceria sem limite; ao passar do teto, a entrada mais antiga sai.
const MaxNavDepth = 100

// Position é onde o leitor está. ScrollY é o deslocamento em pontos PDF a partir do
// topo da Página (não em pixels), porque pontos não mudam quando o zoom muda; o
// mesmo ponto do documento continua sendo o mesmo com qualquer zoom.
type Position struct {
	Page    int
	ScrollY float64
	Zoom    float64
}

// Valid recusa posição que a UI não consegue restaurar: página fora de 1, rolagem
// negativa ou NaN, zoom fora da faixa. NaN passa em comparação com < ou >, por isso
// a checagem usa math.IsNaN/IsInf: sem ela, NaN seria aceito como válido.
func (p Position) Valid() bool {
	if p.Page < 1 {
		return false
	}
	if math.IsNaN(p.ScrollY) || math.IsInf(p.ScrollY, 0) || p.ScrollY < 0 {
		return false
	}
	if math.IsNaN(p.Zoom) || math.IsInf(p.Zoom, 0) {
		return false
	}
	return p.Zoom >= MinZoom && p.Zoom <= MaxZoom
}

// NavStack guarda o histórico de voltar e avançar como duas pilhas. Voltar move uma
// posição de back para forward; um salto novo limpa forward, porque a história
// alternativa deixa de existir a partir do momento em que o leitor navega para outro lugar.
type NavStack struct {
	back    []Position
	forward []Position
}

// Jump empilha a posição de origem antes de um salto (sumário, busca ou link).
// Posição inválida é ignorada: ela nunca deveria ter chegado aqui, e guardá-la faria
// um Back devolver algo que a UI não sabe restaurar.
func (s *NavStack) Jump(from Position) {
	if !from.Valid() {
		return
	}
	s.back = append(s.back, from)
	// Corta a mais antiga quando passa do teto. O slice é recopiado para o início
	// para não segurar o array antigo e crescer em memória sem uso.
	if len(s.back) > MaxNavDepth {
		s.back = append([]Position(nil), s.back[len(s.back)-MaxNavDepth:]...)
	}
	s.forward = nil
}

// Back volta uma posição. A posição atual vai para forward para o Forward desfazer o
// Back. Se a pilha está vazia, devolve false e não mexe em nada.
func (s *NavStack) Back(current Position) (Position, bool) {
	if len(s.back) == 0 {
		return Position{}, false
	}
	p := s.back[len(s.back)-1]
	s.back = s.back[:len(s.back)-1]
	if current.Valid() {
		s.forward = append(s.forward, current)
	}
	return p, true
}

// Forward refaz um Back. Simétrico ao Back: a posição atual vai para back.
func (s *NavStack) Forward(current Position) (Position, bool) {
	if len(s.forward) == 0 {
		return Position{}, false
	}
	p := s.forward[len(s.forward)-1]
	s.forward = s.forward[:len(s.forward)-1]
	if current.Valid() {
		s.back = append(s.back, current)
	}
	return p, true
}

// CanBack diz se a UI deve habilitar Cmd+[.
func (s *NavStack) CanBack() bool { return len(s.back) > 0 }

// CanForward diz se a UI deve habilitar Cmd+].
func (s *NavStack) CanForward() bool { return len(s.forward) > 0 }

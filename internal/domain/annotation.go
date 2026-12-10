package domain

import (
	"errors"
	"fmt"
	"math"
	"unicode/utf8"
)

// Erros sentinela. São comparáveis com errors.Is porque a CLI precisa mapear cada
// um para o exit code do AC4.9; uma string de erro não daria essa garantia.
var (
	ErrAnnotType       = errors.New("tipo de anotação desconhecido")
	ErrQuadEmpty       = errors.New("quad ausente")
	ErrQuadCount       = errors.New("valores de quad não são múltiplo de 8")
	ErrQuadTooMany     = errors.New("quads acima do teto")
	ErrQuadNonFinite   = errors.New("coordenada de quad não é finita")
	ErrQuadOutOfBounds = errors.New("quad fora do MediaBox")
	ErrTextTooLong     = errors.New("texto acima do limite em bytes")
	ErrTextEncoding    = errors.New("texto não é UTF-8 válido")
	ErrTextEmpty       = errors.New("nota sem texto")
	ErrPageRange       = errors.New("página fora do intervalo do documento")
)

// MaxQuads e MaxTextBytes são tetos de entrada. Ficam no domínio, e não na CLI,
// porque a regra vale para qualquer origem da anotação, não só para flags.
const (
	MaxQuads     = 1024
	MaxTextBytes = 4096
)

// AnnotType é o tipo de anotação. Começa em 1 de propósito: o zero value
// (AnnotType{}) vira um tipo inválido, então um struct esquecido por engano
// não passa por Highlight silenciosamente.
type AnnotType int

const (
	Highlight AnnotType = iota + 1
	Underline
	Note
)

func (t AnnotType) String() string {
	switch t {
	case Highlight:
		return "highlight"
	case Underline:
		return "underline"
	case Note:
		return "note"
	}
	return fmt.Sprintf("AnnotType(%d)", int(t))
}

// ParseAnnotType é case-sensitive de propósito: o nome vem de flag da CLI e um
// contrato único evita dois jeitos de escrever a mesma coisa.
func ParseAnnotType(s string) (AnnotType, error) {
	switch s {
	case "highlight":
		return Highlight, nil
	case "underline":
		return Underline, nil
	case "note":
		return Note, nil
	}
	return 0, fmt.Errorf("%w: %q", ErrAnnotType, s)
}

// Rect é uma caixa retangular em coordenadas PDF (pontos, origem embaixo à esquerda).
type Rect struct{ X0, Y0, X1, Y1 float64 }

// Normalize troca os pares invertidos. PDF permite MediaBox com X0>X1 ou Y0>Y1;
// normalizar uma vez deixa Contains simples, sem tratar o caso invertido em cada uso.
func (r Rect) Normalize() Rect {
	if r.X0 > r.X1 {
		r.X0, r.X1 = r.X1, r.X0
	}
	if r.Y0 > r.Y1 {
		r.Y0, r.Y1 = r.Y1, r.Y0
	}
	return r
}

// Contains é inclusivo nas bordas: anotação encostada na margem do MediaBox é
// legítima, e rejeitá-la na borda perderia um caso real de highlight de título.
// Espera a caixa já normalizada.
func (r Rect) Contains(x, y float64) bool {
	return x >= r.X0 && x <= r.X1 && y >= r.Y0 && y <= r.Y1
}

// Quad são 4 pontos (x1,y1 ... x4,y4) na ordem do QuadPoints do PDF.
type Quad [8]float64

// ParseQuads converte os valores crus da CLI em quads validados.
// A ordem das checagens importa e é intencional: contagem primeiro, porque é O(1)
// e barra entrada gigante antes de qualquer iteração.
func ParseQuads(vals []float64, media Rect) ([]Quad, error) {
	if len(vals) == 0 {
		return nil, ErrQuadEmpty
	}
	if len(vals)%8 != 0 {
		return nil, fmt.Errorf("%w: %d valores", ErrQuadCount, len(vals))
	}
	if len(vals)/8 > MaxQuads {
		return nil, fmt.Errorf("%w: %d quads, máximo %d", ErrQuadTooMany, len(vals)/8, MaxQuads)
	}
	qs := make([]Quad, len(vals)/8)
	for i := range qs {
		copy(qs[i][:], vals[i*8:i*8+8])
	}
	if err := checkQuads(qs, media); err != nil {
		return nil, err
	}
	return qs, nil
}

// checkQuads é o único lugar que valida coordenadas. ParseQuads e Annotation.Validate
// usam esta função, então a regra não pode divergir entre a CLI e a anotação.
// São duas passadas de propósito: finitude de todos os valores antes de qualquer
// limite, para que um NaN seja sempre o erro reportado, mesmo que um ponto
// anterior também esteja fora da caixa.
func checkQuads(qs []Quad, media Rect) error {
	for i, q := range qs {
		for k, v := range q {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("%w: valor %d", ErrQuadNonFinite, i*8+k)
			}
		}
	}
	box := media.Normalize()
	for i, q := range qs {
		for k := 0; k < 8; k += 2 {
			if !box.Contains(q[k], q[k+1]) {
				return fmt.Errorf("%w: valor %d", ErrQuadOutOfBounds, i*8+k)
			}
		}
	}
	return nil
}

// ValidateText checa o tamanho antes da codificação: contar bytes é O(1), enquanto
// utf8.ValidString varre a string inteira. O limite é em bytes porque é o que vai
// para o PDF, e não em runes.
func ValidateText(s string) error {
	if len(s) > MaxTextBytes {
		return fmt.Errorf("%w: %d bytes, máximo %d", ErrTextTooLong, len(s), MaxTextBytes)
	}
	if !utf8.ValidString(s) {
		return ErrTextEncoding
	}
	return nil
}

// Annotation é a anotação de domínio já montada, antes de virar objeto PDF.
type Annotation struct {
	Page  int
	Type  AnnotType
	Quads []Quad
	Text  string
	// Cor é a cor do realce. Zero é "sem cor": vale o padrão, e é o que sublinhado e nota levam.
	// WHY fora da chave canônica: AnnotKeyFields recebe os campos um a um e não lê esta struct. A cor
	// não entra no /NM, então duas marcas da mesma área com cores diferentes continuam duplicata. É
	// a regra que quer o usuário: a mesma marca na mesma área é a mesma anotação, em qualquer cor.
	Cor CorDestaque
	// Excluir marca a pendência como exclusão de uma anotação que já está no arquivo. WHY um campo
	// e não um tipo novo: a pilha de desfazer guarda só Annotation, e a exclusão precisa entrar nela
	// para o Cmd+Z cobri-la (AC19.4) sem mudar a API da pilha. A chave (página, tipo, quads, texto)
	// é a mesma da criação, então o pedido de exclusão sai dos mesmos campos.
	Excluir bool
}

// Validate aplica as regras de forma e conteúdo. Um tipo desconhecido é erro, e
// não um pulo silencioso, porque uma anotação sem regra não pode ser escrita com segurança.
func (a Annotation) Validate(pageCount int, media Rect) error {
	if a.Page < 1 || a.Page > pageCount {
		return fmt.Errorf("%w: página %d de %d", ErrPageRange, a.Page, pageCount)
	}
	switch a.Type {
	case Highlight, Underline:
		if len(a.Quads) == 0 {
			return ErrQuadEmpty
		}
	case Note:
		if a.Text == "" {
			return ErrTextEmpty
		}
	default:
		return fmt.Errorf("%w: %v", ErrAnnotType, a.Type)
	}
	if len(a.Quads) > MaxQuads {
		return fmt.Errorf("%w: %d quads, máximo %d", ErrQuadTooMany, len(a.Quads), MaxQuads)
	}
	if err := ValidaCorDestaque(a.Type, a.Cor); err != nil {
		return err
	}
	if err := ValidateText(a.Text); err != nil {
		return err
	}
	return checkQuads(a.Quads, media)
}

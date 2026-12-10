package worker

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"time"

	"openlitepdf/internal/domain"
)

// Request é o pedido que o pai manda pelo stdin. Não tem caminho de arquivo de propósito:
// o worker só enxerga o que chega pelos fds herdados (AC7.4, ADR 0002).
type Request struct {
	Page  int       `json:"page"`
	Type  string    `json:"type"`
	Quads []float64 `json:"quads"`
	Text  string    `json:"text"`
	Date  string    `json:"date"`
	// Rewrite autoriza reescrever o PDF inteiro quando ele é anterior a 1.4 (sem incremento).
	// WHY campo do pedido e não decisão do worker: reescrever perde o original como prefixo,
	// então só acontece com consentimento explícito do usuário, vindo do pai.
	// Cor é o índice de domain.CorDestaque do realce. Zero é "sem cor" e vira o amarelo padrão, para
	// que um pedido antigo, sem o campo, grave a mesma cor de sempre.
	Cor     int  `json:"cor"`
	Rewrite bool `json:"rewrite"`
	// Force autoriza reescrever mesmo um PDF assinado, que a reescrita invalida. Sem Rewrite
	// não tem efeito, porque o worker só checa Force dentro do ramo de reescrita.
	Force bool `json:"force"`
	// Excluir pede a exclusão da anotação que casa com a chave (página, tipo, quads, texto), em vez
	// de gravar uma nova. WHY campo do mesmo pedido: o pai já manda este JSON, e o DisallowUnknownFields
	// faria um pedido novo de outro formato ser recusado de cara. Com Excluir, Date é só validado.
	Excluir bool `json:"excluir"`
}

// maxRequestBytes é o teto do stdin. WHY 1 MiB: o pedido real cabe em pouco mais de 1 KB
// (1.024 quads de 8 floats + texto de 4 KB); 1 MiB dá folga e ainda barra um stdin gigante.
const maxRequestBytes = 1 << 20

// ErrRequestTooLarge é o erro quando o stdin passa de maxRequestBytes.
var ErrRequestTooLarge = errors.New("pedido acima de 1 MiB")

// dateRe confere o formato PDF D:YYYYMMDDHHmmSSZ. A data vem do pai e não do relógio do
// worker: assim a mesma entrada gera o mesmo PDF byte a byte (determinismo).
var dateRe = regexp.MustCompile(`^D:[0-9]{14}Z$`)

// DecodeRequest lê o pedido do stdin com teto e rejeita campo desconhecido.
//
// WHY DisallowUnknownFields: um campo que o filho ignora em silêncio (por exemplo "path")
// daria a falsa impressão de que foi usado. Rejeitar deixa o contrato explícito.
func DecodeRequest(r io.Reader) (Request, error) {
	// Lê um byte além do teto: se chegar a ler esse byte, o pedido é grande demais, sem
	// precisar carregar stdin inteiro na memória.
	raw, err := io.ReadAll(io.LimitReader(r, maxRequestBytes+1))
	if err != nil {
		return Request{}, fmt.Errorf("ler pedido: %w", err)
	}
	if len(raw) > maxRequestBytes {
		return Request{}, ErrRequestTooLarge
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var req Request
	if err := dec.Decode(&req); err != nil {
		return Request{}, fmt.Errorf("pedido inválido: %w", err)
	}
	// Token devolve io.EOF só quando não sobra nada. Um segundo objeto colado depois do
	// primeiro seria ignorado pelo Decode, e isso esconderia um pedido malformado.
	if _, err := dec.Token(); err != io.EOF {
		return Request{}, errors.New("pedido inválido: dados depois do objeto JSON")
	}

	norm, _, err := req.normalize()
	if err != nil {
		return Request{}, err
	}
	return norm, nil
}

// Normalize é a porta pública de normalize. WHY existir: a CLI valida o pedido com a mesma
// regra do worker, sem copiá-la. Uma cópia na CLI poderia aceitar um pedido que o worker recusa,
// e o erro sairia só depois de o backup já estar gravado.
func Normalize(req Request) (Request, domain.AnnotType, error) {
	return req.normalize()
}

// normalize valida a forma do pedido: tudo que dá para checar sem abrir o PDF. Devolve o
// pedido com o texto já sanitizado e o tipo do domínio. Idempotente: Annotate chama de novo
// para quem constrói Request direto, sem passar pelo DecodeRequest.
func (req Request) normalize() (Request, domain.AnnotType, error) {
	typ, err := domain.ParseAnnotType(req.Type)
	if err != nil {
		return Request{}, 0, err
	}
	if req.Page < 1 {
		return Request{}, 0, fmt.Errorf("%w: página %d", domain.ErrPageRange, req.Page)
	}
	if err := checkDate(req.Date); err != nil {
		return Request{}, 0, err
	}
	// Quads vazios barrados já aqui, sem PDF: ParseQuads faria o mesmo só depois de abrir o
	// arquivo. A contagem múltipla de 8 e os limites finos continuam em ParseQuads.
	if len(req.Quads) == 0 {
		return Request{}, 0, domain.ErrQuadEmpty
	}

	// Sanitizar antes do teto: o limite de 4 KB vale para o texto que vai para o PDF, e
	// controle removido não conta. MultiLine mantém quebra, porque o texto da nota é multilinha.
	text := domain.Sanitize(req.Text, domain.MultiLine)
	if err := domain.ValidateText(text); err != nil {
		return Request{}, 0, err
	}

	// WHY validar a cor aqui e não no PDF: a recusa vem antes de o arquivo ser aberto, como as
	// outras da forma do pedido. Cor desconhecida ou em tipo que não é realce falha sem gravar nada.
	if err := domain.ValidaCorDestaque(typ, domain.CorDestaque(req.Cor)); err != nil {
		return Request{}, 0, err
	}

	switch typ {
	case domain.Note:
		if text == "" {
			return Request{}, 0, domain.ErrTextEmpty
		}
	case domain.Highlight, domain.Underline:
		// WHY recusar: o texto não tem lugar no highlight/underline. Aceitar e descartar
		// em silêncio faria o usuário achar que a nota foi gravada com o texto.
		if text != "" {
			return Request{}, 0, errors.New("texto só vale para nota (note)")
		}
	}
	req.Text = text
	return req, typ, nil
}

// checkDate valida o formato e também se a data existe no calendário. A regex sozinha
// aceitaria D:20261340000000Z (mês 13); o time.Parse pega isso.
func checkDate(d string) error {
	if !dateRe.MatchString(d) {
		return fmt.Errorf("data malformada: %q, esperado D:YYYYMMDDHHmmSSZ", d)
	}
	if _, err := time.Parse("20060102150405", d[2:16]); err != nil {
		return fmt.Errorf("data inexistente: %q", d)
	}
	return nil
}

package worker

import (
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
)

// ErrHandshake é o único erro do handshake. Um sentinela só, porque quem chama reage
// igual a todas as causas: o processo sai com exit 2 e não tenta nenhum pedido.
var ErrHandshake = errors.New("handshake do worker inválido")

// handshakeTimeout limita a espera pelo nonce. WHY: se o pai travar antes de escrever,
// o filho ficaria preso para sempre no read. Dois segundos sobram para escrever 65 bytes.
const handshakeTimeout = 2 * time.Second

// nonceLimit é 64 hex mais o "\n" opcional. Lê-se no máximo isso: um pai hostil que
// mandar um stream longo não consegue fazer o filho ler além do teto.
const nonceLimit = 65

// nonceRe aceita só hex minúsculo. WHY minúsculo: o pai gera com hex.EncodeToString, que
// já é minúsculo; aceitar maiúscula daria duas grafias para o mesmo nonce no eco.
var nonceRe = regexp.MustCompile(`^[0-9a-f]{64}\n?$`)

// ReadNonce lê o nonce do pipe herdado no fd 3 e devolve os 64 hex sem o "\n".
//
// HOW: primeiro confere com fstat que o fd é um FIFO. Um arquivo regular passaria no
// read, mas o pai só entrega pipe; aceitar arquivo abriria caminho para um nonce
// plantado em disco. Depois lê com teto de 65 bytes numa goroutine com prazo.
//
// WHY goroutine e não SetReadDeadline: o fd chega por os.NewFile, que não entra no
// poller do runtime; nele SetReadDeadline devolve ErrNoDeadline. A goroutine vale em
// qualquer fd, e o processo sai logo depois, então a goroutine presa não vaza.
func ReadNonce(f *os.File) (string, error) {
	if f == nil {
		return "", ErrHandshake
	}
	fi, err := f.Stat()
	if err != nil || fi.Mode()&os.ModeNamedPipe == 0 {
		return "", ErrHandshake
	}

	type leitura struct {
		b   []byte
		err error
	}
	// Buffer de 1 para a goroutine nunca bloquear ao enviar, mesmo depois do prazo.
	ch := make(chan leitura, 1)
	go func() {
		b, err := io.ReadAll(io.LimitReader(f, nonceLimit))
		ch <- leitura{b, err}
	}()

	var r leitura
	select {
	case r = <-ch:
	case <-time.After(handshakeTimeout):
		return "", ErrHandshake
	}
	if r.err != nil {
		return "", ErrHandshake
	}
	s := string(r.b)
	if !nonceRe.MatchString(s) {
		return "", ErrHandshake
	}
	return strings.TrimSuffix(s, "\n"), nil
}

package writer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/worker"
)

// Tetos de captura dos fds de saída do filho. WHY 64 KiB e 16 KiB: a resposta JSON tem
// poucos bytes; qualquer coisa além disso é lixo ou ataque, e o pai não precisa guardar.
const (
	maxStdout = 64 << 10
	maxStderr = 16 << 10
)

// boundedBuf guarda só os primeiros max bytes e descarta o resto.
//
// WHY devolver sempre len(p): um Write curto faria exec devolver erro e o filho morreria
// por EPIPE, mascarando a causa real. Descartar em silêncio preserva o processo até o fim.
type boundedBuf struct {
	max int
	buf bytes.Buffer
}

func (b *boundedBuf) Write(p []byte) (int, error) {
	if room := b.max - b.buf.Len(); room > 0 {
		if len(p) < room {
			room = len(p)
		}
		b.buf.Write(p[:room])
	}
	return len(p), nil
}

func (b *boundedBuf) Bytes() []byte { return b.buf.Bytes() }

func (b *boundedBuf) String() string { return b.buf.String() }

// workerResponse espelha a resposta do worker. Tipo local porque o do pacote worker é privado.
type workerResponse struct {
	OK        bool   `json:"ok"`
	Nonce     string `json:"nonce"`
	Error     string `json:"error"`
	Code      string `json:"code"`
	Rewritten bool   `json:"rewritten"`
	Removidas int    `json:"removidas"`
}

// checkResponse decide se a execução do filho foi um sucesso. Função pura para o teste
// cobrir cada ramo sem processo. Sucesso exige exit 0, ok=true e o nonce deste pedido.
// Devolve o Outcome do worker (reescrita ou não) junto com o erro.
//
// HOW: o exit code vem antes do JSON porque exit 2 é handshake recusado e nada foi tentado.
// O nonce vem antes do ok: uma resposta com outro nonce não é deste pedido, então nem a
// mensagem de erro dela é confiável.
func checkResponse(raw []byte, nonce string, exitCode int) (worker.Outcome, error) {
	switch exitCode {
	case 2:
		return worker.Outcome{}, fmt.Errorf("handshake recusado pelo worker: %w", worker.ErrHandshake)
	case 0, 1:
	default:
		return worker.Outcome{}, fmt.Errorf("exit %d fora de 0, 1 e 2: %w", exitCode, domain.ErrWorkerProtocol)
	}

	var resp workerResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return worker.Outcome{}, fmt.Errorf("resposta sem JSON válido: %w", domain.ErrWorkerProtocol)
	}
	if resp.Nonce != nonce {
		return worker.Outcome{}, fmt.Errorf("nonce de outro pedido: %w", domain.ErrWorkerProtocol)
	}

	if exitCode == 0 {
		if resp.OK {
			return worker.Outcome{Rewritten: resp.Rewritten, Removidas: resp.Removidas}, nil
		}
		return worker.Outcome{}, fmt.Errorf("exit 0 com ok=false: %w", domain.ErrWorkerProtocol)
	}

	// exit 1: o worker recusou o pedido e disse por quê. A mensagem vem de parser hostil,
	// então passa por Sanitize: ESC e bidi não chegam ao terminal do usuário.
	if resp.OK {
		return worker.Outcome{}, fmt.Errorf("exit 1 com ok=true: %w", domain.ErrWorkerProtocol)
	}
	// WHY truncar depois de sanitizar: o corte não deve deixar sobrar ESC ou bidi no final.
	msg := truncaDetalhe(domain.Sanitize(resp.Error, domain.SingleLine))

	// WHY código antes da mensagem genérica: um código conhecido diz qual sentinela é, e o
	// errors.Is do chamador (e o Classify) passam a funcionar. Código desconhecido cai no
	// caminho antigo abaixo, e o sentinela continua sendo a única coisa que decide o exit.
	if sent, ok := domain.SentinelForCode(resp.Code); ok {
		return worker.Outcome{}, comSentinela(sent, msg)
	}
	if msg == "" {
		return worker.Outcome{}, fmt.Errorf("exit 1 sem causa: %w", domain.ErrWorkerProtocol)
	}
	return worker.Outcome{}, fmt.Errorf("worker recusou o pedido: %s", msg)
}

// comSentinela embrulha o sentinela com o detalhe da mensagem do filho (ex.: "página 5 de 2").
//
// WHY tirar o prefixo: a mensagem do worker já começa com o texto do sentinela, porque o worker
// embrulha com %w. Repetir esse texto faria Classify tomar a frase inteira como detalhe.
func comSentinela(sent error, msg string) error {
	detalhe := strings.TrimLeft(strings.TrimPrefix(msg, sent.Error()), ": ")
	if detalhe == "" {
		return sent
	}
	return fmt.Errorf("%w: %s", sent, detalhe)
}

// workerEnvPermitidas é a lista de variáveis que o filho herda do pai. Todo o resto some.
//
// WHY lista e não bloqueio: o ambiente do pai pode trazer credencial, PATH, DYLD_* e outras
// variáveis que mudam como o parser hostil roda. Lista de permitidas falha fechada: uma
// variável nova do sistema não chega ao worker sem alguém decidir isso aqui.
// PATH e HOME ficam porque o teste commitado TestWorkerEnv_UmSoGOMEMLIMIT exige os dois (não
// editado aqui). HOME é onde o pdfcpu procura config; a escrita fica negada pelo sandbox de
// qualquer forma. TMPDIR fica porque o runtime Go usa o diretório temporário do usuário.
// PWD e __CF_USER_TEXT_ENCODING ficam por medida: com só PATH/HOME/TMPDIR o worker morre sob o
// sandbox (SIGKILL). Eliminação gulosa sobre o ambiente de teste deixou exatamente estas duas
// (PWD pelo Getwd do runtime; a outra pelo CoreFoundation do macOS).
// Pendência: tirar PATH e HOME exige mudar TestWorkerEnv_UmSoGOMEMLIMIT (sentinela humano).
var workerEnvPermitidas = []string{"PATH", "HOME", "TMPDIR", "PWD", "__CF_USER_TEXT_ENCODING"}

// workerEnv devolve o ambiente do filho: só as variáveis de workerEnvPermitidas que o pai tem,
// mais um único GOMEMLIMIT, o do worker.
//
// WHY GOMEMLIMIT sempre no fim e sem herdar: o ambiente do pai pode trazer um GOMEMLIMIT próprio.
// Duas entradas iguais, o Go usaria a última e o teto do filho deixaria de ser 768 MiB sem aviso.
func workerEnv(base []string) []string {
	out := make([]string, 0, len(workerEnvPermitidas)+2)
	for _, kv := range base {
		for _, p := range workerEnvPermitidas {
			if strings.HasPrefix(kv, p+"=") {
				out = append(out, kv)
			}
		}
		// HOW: em produção o prefixo é "" e o if inteiro não roda; HasPrefix com "" casaria tudo.
		if pre := prefixoEnvDeTeste(); pre != "" && strings.HasPrefix(kv, pre) {
			out = append(out, kv)
		}
	}
	// OS_ACTIVITY_MODE=disable fixo, como o GOMEMLIMIT, e nunca herdado (não está na lista de
	// permitidas). WHY: com o log do sistema ligado, a libsystem lê
	// /Library/Preferences/Logging/com.apple.diagnosticd.filter.plist na partida quando o
	// arquivo existe, e a allowlist de leitura do sandbox mata o worker. O log não serve ao
	// worker: mach-lookup com.apple.logd já é negado. O literal do plist no perfil fica como
	// segunda camada, porque esta variável é comportamento não documentado da Apple.
	return append(out, "GOMEMLIMIT="+workerGoMemLimit, "OS_ACTIVITY_MODE=disable")
}

// maxDetalheRunes limita o texto que o filho devolve no erro. WHY 200: o detalhe vai para o
// usuário, e 64 KiB de texto hostil viraria parede de erro; 200 runas cabem numa linha de terminal.
const maxDetalheRunes = 200

// truncaDetalhe corta a mensagem do filho em maxDetalheRunes runas, sem quebrar um caractere
// UTF-8 no meio. WHY runas e não bytes: corte em byte pode deixar sequência inválida no terminal.
func truncaDetalhe(s string) string {
	r := []rune(s)
	if len(r) <= maxDetalheRunes {
		return s
	}
	return string(r[:maxDetalheRunes]) + "…"
}

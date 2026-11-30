//go:build integration

package worker

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// Variáveis de ambiente que só o binário compilado com -tags integration lê. O teste do
// supervisor (internal/writer) as usa para tornar os gates determinísticos:
//
//   - envAllocMB: aloca e toca N MiB depois da cópia. Faz o RSS passar do teto reduzido
//     enquanto o filho ainda vive, para o AMOSTRADOR do pai matar (AC6.4). Sem isto, a bomba
//     de testdata pica em ~15 MB e o kill só viria do ru_maxrss pós-saída.
//   - envPauseMS: dorme N ms depois da cópia. O temporário já tem bytes e o filho segue vivo,
//     então o kill por tamanho do pai acontece no meio do annotate (AC4.11). Sem a pausa o
//     filho às vezes terminava antes do primeiro tick de 10 ms e o kill não disparava.
//
// WHY depois da cópia e não antes: o AC4.11 pede o kill "após N bytes gravados".
//   - envRead, envNet, envWrite, envExec: sondas do sandbox (ADR 0006, AC6.8). Cada uma tenta
//     uma operação proibida. O sandbox deve negar; se a operação passar, o worker grita
//     SANDBOX_BREACH e sai com exit 97, que o teste reprova. Sem a sonda o "negado" seria
//     verde de graça: o gancho nem rodaria.
const (
	envAllocMB = "OLP_TEST_WORKER_ALLOC_MB"
	envPauseMS = "OLP_TEST_WORKER_PAUSE_MS"
	envRead    = "OLP_TEST_WORKER_READ"
	envNet     = "OLP_TEST_WORKER_NET"
	envWrite   = "OLP_TEST_WORKER_WRITE"
	envExec    = "OLP_TEST_WORKER_EXEC"
)

// codigoBreach é o exit do worker quando uma sonda passa pelo sandbox. WHY 97: fora de 0, 1 e 2,
// então o pai nunca confunde a violação com um resultado legítimo do worker.
const codigoBreach = 97

// ballast segura a memória alocada; numa variável de pacote o GC não a solta antes da pausa.
var ballast []byte

func afterCopyHook() {
	sondasDoSandbox()
	if mb, err := strconv.Atoi(os.Getenv(envAllocMB)); err == nil && mb > 0 {
		ballast = make([]byte, mb<<20)
		// Tocar uma vez por página de 4 KiB: memória só alocada não entra no RSS.
		for i := 0; i < len(ballast); i += 4096 {
			ballast[i] = 1
		}
	}
	if ms, err := strconv.Atoi(os.Getenv(envPauseMS)); err == nil && ms > 0 {
		time.Sleep(time.Duration(ms) * time.Millisecond)
	}
}

// sondasDoSandbox roda as sondas de confinamento. HOW: cada sonda é uma operação que o perfil
// deve negar. Leitura só dispara SIGKILL, então não tem breach: ler e ser morto é o resultado
// esperado. As outras três, se passarem, são violação e saem com codigoBreach.
func sondasDoSandbox() {
	if p := os.Getenv(envRead); p != "" {
		// WHY ignorar o erro: sob o perfil a leitura mata o processo antes de voltar aqui.
		_, _ = os.ReadFile(p)
	}
	if addr := os.Getenv(envNet); addr != "" {
		// WHY 1 s: um connect negado volta na hora; o prazo só evita pendurar se a rede responder devagar.
		if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			_ = c.Close()
			breach("net")
		}
	}
	if p := os.Getenv(envWrite); p != "" {
		if err := os.WriteFile(p, []byte("sonda"), 0o600); err == nil {
			breach("write")
		}
	}
	if p := os.Getenv(envExec); p != "" {
		// WHY Start e não Run: o que importa é o processo existir. Se o exec passa, o alvo nasce
		// e o breach conta. Se a regra nega, Start volta erro antes de nascer nada. Run daria
		// falso negativo: /usr/bin/true nasce, mas o deny de leitura o mata com SIGKILL e o
		// código de saída ficaria parecido com falha, sem dizer qual regra barrou.
		cmd := exec.Command(p)
		// fds já abertos em vez do padrão do os/exec. WHY (medido na revisão da T032): com
		// stdin/stdout nil o os/exec abre /dev/null para escrita, o deny de file-write* nega
		// esse open e o Start falha ANTES do fork. A sonda reprovava pela regra de escrita e a
		// regra de processo nunca era testada. Com fds herdados, só fork/exec podem barrar.
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stderr, os.Stderr
		if err := cmd.Start(); err == nil {
			_ = cmd.Wait()
			breach("exec")
		}
	}
}

// breach grita no stderr e sai com codigoBreach. Sai no meio do gancho de propósito: a violação
// não pode seguir para a resposta JSON, senão o pai leria um resultado válido.
func breach(kind string) {
	fmt.Fprintf(os.Stderr, "SANDBOX_BREACH %s\n", kind)
	os.Exit(codigoBreach)
}

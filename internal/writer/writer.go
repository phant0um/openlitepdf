// Package writer é o lado pai do save. Cria o processo worker, entrega o nonce e os fds,
// vigia memória e prazo e confere a resposta. Não importa pdfcpu: o parser hostil fica só
// no processo filho (depguard pdfcpu-so-no-worker).
package writer

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/worker"
	"openlitepdf/internal/writer/sandbox"
)

// AnnotWriter é o contrato que o store usa para gravar a anotação. Existe como interface
// para o store testar sem processo real: o fake de internal/writer/fake implementa isto.
type AnnotWriter interface {
	// Outcome vem junto com o erro: o store precisa saber se o temporário é reescrita para decidir
	// se a prova de prefixo se aplica (save.go, passo 7).
	Write(ctx context.Context, in, tmp *os.File, req worker.Request) (worker.Outcome, error)
}

// Supervisor é a implementação real: roda o worker como processo filho. Exe vazio usa o
// próprio binário, que é onde o subcomando __worker existe.
type Supervisor struct {
	Exe string
}

// Compilação falha se Supervisor deixar de cumprir a interface.
var _ AnnotWriter = Supervisor{}

// workerGoMemLimit é o limite mole de heap do filho. WHY 768 MiB: fica abaixo do teto duro
// de 1 GiB (o kill do pai), então o runtime do Go colhe lixo antes de o processo ser morto.
const workerGoMemLimit = "768MiB"

// sampleEvery é o intervalo do amostrador de RSS. WHY 10 ms: filho de vida curta some entre
// amostras mais longas; o pico exato é conferido depois pelo ru_maxrss.
const sampleEvery = 10 * time.Millisecond

// Write roda o worker sob sandbox-exec sobre in e grava a anotação em tmp. Retorna erro nil só com exit 0,
// ok=true e nonce igual ao enviado; o Outcome diz se o worker reescreveu o PDF. Em qualquer erro o grupo
// do filho já foi morto e reaped.
//
// HOW: o nonce vai pelo pipe do fd 3, não por argumento, porque argv aparece em `ps` para
// qualquer usuário local. O pai fecha o lado de escrita do pipe para o filho ler até EOF.
func (s Supervisor) Write(ctx context.Context, in, tmp *os.File, req worker.Request) (worker.Outcome, error) {
	// WHY antes de tudo: com contexto já cancelado não vale gastar um processo.
	if err := ctx.Err(); err != nil {
		return worker.Outcome{}, err
	}

	// WHY 32 bytes: 256 bits de entropia impedem que um processo estranho adivinhe o eco.
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return worker.Outcome{}, fmt.Errorf("gerar nonce: %w", err)
	}
	nonce := hex.EncodeToString(raw)

	body, err := json.Marshal(req)
	if err != nil {
		return worker.Outcome{}, fmt.Errorf("codificar pedido: %w", err)
	}

	exe := s.Exe
	if exe == "" {
		if exe, err = os.Executable(); err != nil {
			return worker.Outcome{}, fmt.Errorf("localizar binário: %w", err)
		}
	}

	// WHY antes do pipe e do Start: sem sandbox-exec o save recusa com ErrSandboxMissing sem
	// criar processo nem abrir nada, então o temporário fica intacto (ADR 0006, exit 3).
	cmd, err := sandbox.Command(exe, worker.Subcommand)
	if err != nil {
		return worker.Outcome{}, err
	}

	hr, hw, err := os.Pipe()
	if err != nil {
		return worker.Outcome{}, fmt.Errorf("criar pipe do handshake: %w", err)
	}

	// WHY grupo próprio (Setpgid): o kill precisa pegar o filho e qualquer neto dele com um
	// só sinal (kill(-pgid)). Sem isso um processo filho sobreviveria ao kill do pai.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Env = workerEnv(os.Environ())
	// fd 3 é o handshake, fd 4 o original, fd 5 o temporário. A ordem é o contrato do worker.
	cmd.ExtraFiles = []*os.File{hr, in, tmp}
	cmd.Stdin = bytes.NewReader(body)
	stdout := &boundedBuf{max: maxStdout}
	stderr := &boundedBuf{max: maxStderr}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		_ = hr.Close()
		_ = hw.Close()
		return worker.Outcome{}, fmt.Errorf("iniciar worker: %w", err)
	}
	// WHY fechar hr: o filho já tem a cópia do fd 3; o lado de leitura no pai não serve.
	_ = hr.Close()
	pid := cmd.Process.Pid
	onSpawn(pid)
	// WHY o tamanho do original antes do laço: o teto do temporário é função dele (F-14). Stat
	// não move o cursor, então a leitura do fd pelo worker não é afetada.
	origLen := fileSize(in)

	// WHY goroutine: Wait bloqueia até o fim do filho, e o laço precisa seguir amostrando e
	// ouvindo ctx e prazo. O buffer 1 deixa a goroutine sair mesmo sem ninguém lendo.
	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()

	// stop é o único caminho em que o pai mata. Mata o grupo e espera o reaping antes de
	// devolver, então nenhum erro deixa filho órfão.
	var cause error
	var waitErr error
	stop := func(c error) {
		cause = c
		killGroup(pid)
		waitErr = <-waitCh
	}

	if _, err := hw.WriteString(nonce + "\n"); err != nil {
		_ = hw.Close()
		stop(fmt.Errorf("entregar nonce: %w", err))
		return worker.Outcome{}, cause
	}
	_ = hw.Close()

	limit := rssCap()
	timeout := time.NewTimer(workerTimeout())
	defer timeout.Stop()
	tick := time.NewTicker(sampleEvery)
	defer tick.Stop()

loop:
	for {
		select {
		case waitErr = <-waitCh:
			break loop
		case <-tick.C:
			if kb, ok := readRSSKB(pid); ok && kb*1024 > limit {
				stop(domain.ErrWorkerRSS)
				break loop
			}
			// Seam de teste: mata por fora, sem causa do pai. O pós-Wait vê o sinal e devolve
			// ErrWorkerKilled, que é o caminho que o T032 (sandbox) vai exercer de verdade.
			if n := limiteTemporario(origLen); n > 0 && fileSize(tmp) >= n {
				killGroup(pid)
				waitErr = <-waitCh
				break loop
			}
		case <-timeout.C:
			stop(domain.ErrWorkerTimeout)
			break loop
		case <-ctx.Done():
			stop(ctx.Err())
			break loop
		}
	}

	// WHY matar o grupo também no caminho normal: neto que sobreviveu ao filho não pode
	// sobreviver ao save. Sem neto, o kill devolve ESRCH e não faz mal.
	killGroup(pid)
	if cause != nil {
		return worker.Outcome{}, cause
	}

	exitCode := 0
	if waitErr != nil {
		var ee *exec.ExitError
		if !errors.As(waitErr, &ee) {
			return worker.Outcome{}, fmt.Errorf("aguardar worker: %w", waitErr)
		}
		// WHY sinal é checado antes do exit code: com morte por sinal, ExitCode() devolve -1 e
		// o erro cairia como protocolo, escondendo que o processo foi morto por fora.
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return worker.Outcome{}, fmt.Errorf("worker morto pelo sinal %v: %w", ws.Signal(), domain.ErrWorkerKilled)
		}
		exitCode = ee.ExitCode()
	}

	// WHY ru_maxrss depois de qualquer saída normal: o amostrador perde picos curtos entre
	// duas leituras. O pico real do processo vem do kernel, então um filho que estourou o
	// teto é reprovado por memória mesmo que tenha saído com 0 ou com erro próprio (exit 1),
	// e a causa reportada é a verdadeira.
	if maxRSSBytes(cmd.ProcessState) > limit {
		return worker.Outcome{}, domain.ErrWorkerRSS
	}
	return checkResponse(stdout.Bytes(), nonce, exitCode)
}

// killGroup mata o grupo inteiro do filho. Erro ignorado de propósito: ESRCH (grupo já
// vazio) é o resultado normal depois do Wait.
func killGroup(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}

// psBinario é o caminho absoluto do ps. WHY absoluto: exec.Command com nome nu procura no PATH, e
// o PATH do pai pode trazer um ps trocado; o pai roda com o próprio usuário e não deve confiar nisso.
const psBinario = "/bin/ps"

// tetoTemporarioExtra é a folga fixa que o temporário pode ganhar além do dobro do original.
// WHY 64 MiB: uma anotação e o trailer de incremento cabem folgados; reescrita de PDF legítimo
// costuma ficar abaixo do dobro, e a folga cobre PDF pequeno em que o dobro seria apertado.
const tetoTemporarioExtra = 64 << 20

// limiteTemporario devolve o tamanho do temporário a partir do qual o pai mata o worker. Com o
// gancho de teste ligado, o gancho manda; em produção o gancho é 0 e vale o teto por tamanho.
//
// WHY teto: um worker que gravasse sem parar encheria o disco do usuário em poucos segundos, e o
// teto de RSS não vê arquivo em disco. Dobro do original mais folga é folgado para incremento
// legítimo e barra crescimento sem limite.
func limiteTemporario(origLen int64) int64 {
	if h := killAfterBytes(); h > 0 {
		return h
	}
	return origLen*2 + tetoTemporarioExtra
}

// readRSSKB lê o RSS do processo em KB com `ps`. WHY ps e não /proc: macOS não tem /proc, e
// o spike validado no macOS usou esta mesma leitura. Devolve false quando o processo já saiu.
func readRSSKB(pid int) (int64, bool) {
	out, err := exec.Command(psBinario, "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// fileSize devolve o tamanho atual do temporário. Erro vira 0: sem tamanho, o seam de
// killAfterBytes não dispara, e o caso normal segue.
func fileSize(f *os.File) int64 {
	fi, err := f.Stat()
	if err != nil {
		return 0
	}
	return fi.Size()
}

// maxRSSBytes lê ru_maxrss do filho e converte para bytes. WHY a diferença por SO: macOS
// reporta em bytes e Linux em KB; sem a conversão, o teto de 1 GiB valeria 1024 vezes mais no Linux.
func maxRSSBytes(ps *os.ProcessState) int64 {
	if ps == nil {
		return 0
	}
	ru, ok := ps.SysUsage().(*syscall.Rusage)
	if !ok {
		return 0
	}
	if runtime.GOOS == "darwin" {
		return int64(ru.Maxrss)
	}
	return int64(ru.Maxrss) * 1024
}

//go:build integration

package store

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/writer"
)

// Variáveis que ligam o processo helper. WHY env e não argumento: o helper é o próprio binário de
// teste, relançado com -test.run; o env é o único canal que não muda o argv do go test.
const (
	sigDocEnv       = "OLP_TEST_SAVE_HELPER"            // caminho do Documento; presença liga o helper
	sigBinEnv       = "OLP_TEST_SAVE_BIN"               // openlitepdf com a tag integration (o worker)
	sigRootEnv      = "OLP_TEST_SAVE_ROOT"              // raiz do backup do helper
	sigSemSinaisEnv = "OLP_TEST_SAVE_HELPER_SEM_SINAIS" // "1": helper roda sem WithSignals (negativo)
	// sigPausa é quanto tempo o worker dorme depois de copiar o original. WHY 5 s: é a janela em
	// que o temporário já tem bytes e o worker ainda vive; o SIGTERM cai nela.
	sigPausa = "5000"
)

// TestSignalsHelperProcesso não é um teste de verdade: é o processo que o teste de sinal lança.
// Sem OLP_TEST_SAVE_HELPER ele pula, então o go test normal não o executa. WHY processo separado:
// o SIGTERM precisa cair num processo que é só o save, nunca no próprio go test.
func TestSignalsHelperProcesso(t *testing.T) {
	doc := os.Getenv(sigDocEnv)
	if doc == "" {
		t.Skip("helper: só roda como subprocesso do teste de sinal")
	}
	ctx := context.Background()
	stop := func() {}
	// WHY o negativo tem o caminho sem WithSignals: prova que o SIGTERM mata o processo e deixa o
	// temporário, o que o handler existe para evitar.
	if os.Getenv(sigSemSinaisEnv) != "1" {
		ctx, stop = WithSignals(ctx)
	}
	sha, err := FileSHA256(doc)
	if err == nil {
		s := Saver{Writer: writer.Supervisor{Exe: os.Getenv(sigBinEnv)}, Root: os.Getenv(sigRootEnv), Now: time.Now}
		_, err = s.Save(ctx, doc, sha, integPedido(0))
	}
	// WHY stop antes do os.Exit: os.Exit não roda defer, e o handler precisa sair antes do processo.
	stop()
	if err != nil {
		ue := domain.Classify(err)
		fmt.Fprintf(os.Stderr, "helper-save: code=%s causa=%s\n", ue.Code, ue.Cause)
		os.Exit(1)
	}
	os.Exit(0)
}

// sinalRodada é o que sobrou de uma rodada: saída do helper, temporários, sha e o worker.
type sinalRodada struct {
	status    syscall.WaitStatus
	code      int
	stderr    string
	tmps      []string
	shaAntes  string
	shaDepois string
	worker    int
	duracao   time.Duration
}

// sinalRoda lança o helper, espera o worker com o temporário populado, manda o sinal e devolve o
// que sobrou. Limpeza: o t.Cleanup mata o grupo do worker e o helper se ainda vivos, e remove o
// temporário; sem isso um teste que falha deixa processo e arquivo para trás.
func sinalRoda(t *testing.T, bin string, sinal syscall.Signal, semSinais bool) sinalRodada {
	t.Helper()
	doc := integCopia(t, integBasicPDF)
	dir := filepath.Dir(doc)
	orig, err := os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	r := sinalRodada{shaAntes: svSHA(t, doc)}

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "-test.run=^TestSignalsHelperProcesso$")
	// WHY append e não t.Setenv: o env vai só para o filho. Com t.Setenv o pai herdaria a pausa e
	// outros testes do pacote a veriam.
	cmd.Env = append(os.Environ(),
		sigDocEnv+"="+doc,
		sigBinEnv+"="+bin,
		sigRootEnv+"="+t.TempDir(),
		"OLP_TEST_WORKER_PAUSE_MS="+sigPausa,
	)
	if semSinais {
		cmd.Env = append(cmd.Env, sigSemSinaisEnv+"=1")
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	t.Cleanup(func() {
		if r.worker > 0 {
			_ = syscall.Kill(-r.worker, syscall.SIGKILL)
		}
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		for _, p := range svTemporarios(t, dir) {
			_ = os.Remove(p)
		}
	})

	inicio := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatalf("iniciar helper: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	if !sinalEsperaTemporario(t, dir, len(orig)) {
		t.Fatal("o temporário com o original copiado não apareceu em 10 s")
	}
	r.worker = sinalPidDoWorker(t, cmd.Process.Pid)
	if r.worker == 0 {
		t.Fatal("o worker não apareceu como filho do helper")
	}

	if err := syscall.Kill(cmd.Process.Pid, sinal); err != nil {
		t.Fatalf("mandar %v ao helper: %v", sinal, err)
	}
	select {
	case <-done:
		r.duracao = time.Since(inicio)
	case <-time.After(10 * time.Second):
		t.Fatal("o helper não saiu em 10 s depois do sinal")
	}
	ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
	if !ok {
		t.Fatal("WaitStatus indisponível")
	}
	r.status = ws
	r.code = cmd.ProcessState.ExitCode()
	r.stderr = stderr.String()
	r.tmps = svTemporarios(t, dir)
	r.shaDepois = svSHA(t, doc)
	return r
}

// sinalEsperaTemporario espera um temporário do save com pelo menos n bytes. WHY o tamanho: o
// worker só copiou o original quando o temporário já tem n bytes; antes disso o SIGTERM cairia
// fora da janela da pausa.
func sinalEsperaTemporario(t *testing.T, dir string, n int) bool {
	t.Helper()
	for i := 0; i < 500; i++ {
		for _, p := range svTemporarios(t, dir) {
			if fi, err := os.Stat(p); err == nil && fi.Size() >= int64(n) {
				return true
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// sinalPidDoWorker devolve o pid do worker, filho direto do helper. WHY filho direto: o
// sandbox-exec faz exec do binário, então o pid do worker é o mesmo do filho que o helper lançou.
func sinalPidDoWorker(t *testing.T, helper int) int {
	t.Helper()
	out, err := exec.Command("pgrep", "-P", strconv.Itoa(helper)).Output()
	if err != nil {
		return 0
	}
	linhas := strings.Fields(string(out))
	if len(linhas) == 0 {
		return 0
	}
	pid, err := strconv.Atoi(linhas[0])
	if err != nil {
		t.Fatalf("pid do worker: %v", err)
	}
	return pid
}

// sinalWorkerMorreu espera o worker sair em até 2 s. kill(pid, 0) devolve ESRCH quando o processo
// não existe; sem o poll, um worker recém-morto ainda apareceria vivo por uma fração de segundo.
func sinalWorkerMorreu(pid int) bool {
	for i := 0; i < 100; i++ {
		if err := syscall.Kill(pid, 0); err == syscall.ESRCH {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// TestSignalsIntegracaoSaveInterrompido é o AC4.12 de verdade: SIGINT ou SIGTERM no meio do
// annotate, com processo separado. O helper sai com 1 e code "interrupted"; não sobra temporário,
// o original fica igual e o worker morre antes da pausa acabar.
// Negativo plantado: o mesmo teste sem handler (ver TestSignalsIntegracaoNegativoSemHandler).
func TestSignalsIntegracaoSaveInterrompido(t *testing.T) {
	bin := integBuildBinario(t)
	for _, c := range sinaisDoTeste {
		t.Run(c.nome, func(t *testing.T) {
			r := sinalRoda(t, bin, c.sig, false)
			if r.code != 1 {
				t.Fatalf("exit do helper = %d, quer 1; stderr: %s", r.code, r.stderr)
			}
			if !strings.Contains(r.stderr, "code=interrupted") {
				t.Fatalf("stderr sem code=interrupted: %s", r.stderr)
			}
			if len(r.tmps) != 0 {
				t.Fatalf("AC4.12: temporário sobrou: %v", r.tmps)
			}
			if r.shaDepois != r.shaAntes {
				t.Fatal("AC4.12: sha do original mudou")
			}
			if !sinalWorkerMorreu(r.worker) {
				t.Fatalf("worker %d continuou vivo 2 s depois do helper sair (é o órfão do bug)", r.worker)
			}
			if r.duracao >= 5*time.Second {
				t.Fatalf("o helper saiu em %s, depois da pausa; o sinal não cortou o annotate", r.duracao)
			}
		})
	}
}

// TestSignalsIntegracaoNegativoSemHandler é a prova de que o teste acima discrimina. Sem
// WithSignals, o SIGTERM mata o helper pelo padrão do SO: o defer não roda, o temporário FICA e o
// worker continua vivo. O teste exige exatamente isso; se o helper saísse limpo, o gate estaria cego.
func TestSignalsIntegracaoNegativoSemHandler(t *testing.T) {
	bin := integBuildBinario(t)
	r := sinalRoda(t, bin, syscall.SIGTERM, true)
	if !r.status.Signaled() || r.status.Signal() != syscall.SIGTERM {
		t.Fatalf("sem handler, o helper devia morrer por SIGTERM; status=%v stderr=%s", r.status, r.stderr)
	}
	if len(r.tmps) == 0 {
		t.Fatal("sem handler, o temporário devia ficar no diretório e não ficou: o gate não discrimina")
	}
	// WHY kill(pid, 0) logo depois e não poll: o worker dorme 5 s, então ainda está vivo aqui.
	if err := syscall.Kill(r.worker, 0); err != nil {
		t.Fatalf("sem handler, o worker devia continuar vivo; kill(0): %v", err)
	}
}

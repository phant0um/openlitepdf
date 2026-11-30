//go:build integration

package writer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/worker"
)

const (
	basicPDF    = "../../testdata/basic.pdf"
	circularPDF = "../../testdata/hostile-circular.pdf"
)

// buildBinario compila o binário real, como o teste do worker faz. WHY processo real: o
// supervisor precisa exercer o caminho de fork/exec, fds herdados e kill de grupo.
func buildBinario(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "openlitepdf")
	// -tags integration: o binário de teste precisa dos ganchos do worker (pausa e alocação,
	// internal/worker/testhook_integration.go). TestGanchoForaDaProducao prova que o build
	// sem a tag não os contém.
	cmd := exec.Command("go", "build", "-tags", "integration", "-o", bin, "./cmd/openlitepdf")
	cmd.Dir = "../.."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// tmpVazio cria o temporário que o pai abriria com O_EXCL. Quem limpa é o t.TempDir do teste;
// a limpeza do temporário em produção é da T034.
func tmpVazio(t *testing.T) *os.File {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(t.TempDir(), "tmp.pdf"), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// abreOriginal abre o PDF só para leitura, como o fd 4 do pai.
func abreOriginal(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func pedidoHighlight() worker.Request {
	return worker.Request{
		Page:  1,
		Type:  "highlight",
		Quads: []float64{72, 700, 200, 700, 72, 688, 200, 688},
		Date:  "D:20261117000000Z",
	}
}

// trocaSeam troca um seam por t.Cleanup. Restaurar sempre: um seam trocado vazaria para os
// outros testes do pacote.
func trocaRSSCap(t *testing.T, n int64) {
	t.Helper()
	old := rssCapHook
	rssCapHook = func() int64 { return n }
	t.Cleanup(func() { rssCapHook = old })
}

func trocaTimeout(t *testing.T, d time.Duration) {
	t.Helper()
	old := workerTimeoutHook
	workerTimeoutHook = func() time.Duration { return d }
	t.Cleanup(func() { workerTimeoutHook = old })
}

func trocaKillAfter(t *testing.T, n int64) {
	t.Helper()
	old := killAfterBytesHook
	killAfterBytesHook = func() int64 { return n }
	t.Cleanup(func() { killAfterBytesHook = old })
}

func trocaOnSpawn(t *testing.T, f func(int)) {
	t.Helper()
	old := onSpawnHook
	onSpawnHook = f
	t.Cleanup(func() { onSpawnHook = old })
}

// AC4.1: o caso feliz grava a anotação como incremento sobre o original.
func TestSupervisor_Feliz(t *testing.T) {
	bin := buildBinario(t)
	orig, err := os.ReadFile(basicPDF)
	if err != nil {
		t.Fatal(err)
	}
	tmp := tmpVazio(t)
	ini := time.Now()
	_, err = Supervisor{Exe: bin}.Write(context.Background(), abreOriginal(t, basicPDF), tmp, pedidoHighlight())
	t.Logf("caso feliz: %s", time.Since(ini))
	if err != nil {
		t.Fatalf("feliz: %v", err)
	}
	after, err := os.ReadFile(tmp.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(after, orig) {
		t.Fatal("AC4.3: original não é prefixo do temporário")
	}
	if got, want := bytes.Count(after, []byte("%%EOF")), bytes.Count(orig, []byte("%%EOF"))+1; got != want {
		t.Fatalf("AC4.3: %%EOF: got %d, want %d", got, want)
	}
}

// AC6.4: o amostrador do pai mata o filho acima do teto. Medido em 2026-11-29: a bomba de
// testdata pica em ~15 MB (ru_maxrss), longe de 1 GiB e até de 128 MiB, então ela não prova
// o kill. O gancho de teste do worker aloca 256 MiB e pausa 2 s depois da cópia: o filho fica
// vivo acima do teto de 64 MiB e só o amostrador pode matá-lo antes do fim. WHY conferir o
// tempo: o caminho do ru_maxrss também devolveria ErrWorkerRSS, mas só depois da pausa de 2 s.
func TestSupervisor_RSSEstourado(t *testing.T) {
	bin := buildBinario(t)
	trocaRSSCap(t, 64<<20)
	t.Setenv("OLP_TEST_WORKER_ALLOC_MB", "256")
	t.Setenv("OLP_TEST_WORKER_PAUSE_MS", "2000")
	ini := time.Now()
	_, err := Supervisor{Exe: bin}.Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight())
	dur := time.Since(ini)
	if !errors.Is(err, domain.ErrWorkerRSS) {
		t.Fatalf("AC6.4: quer ErrWorkerRSS com teto de 64 MiB, veio %v", err)
	}
	if dur >= 2*time.Second {
		t.Fatalf("AC6.4: levou %s; o amostrador não matou durante a pausa", dur)
	}
}

// O caminho do ru_maxrss (pico que o amostrador perdeu) não tem teste de processo estável:
// não há como cegar só o amostrador. A conversão fica em maxRSSBytes e a checagem é
// exercida pela mutação registrada no progress.md da T031.

// AC6.11: prazo de 1 ms. O filho não termina em 1 ms, então o pai mata e devolve o timeout.
func TestSupervisor_Timeout(t *testing.T) {
	bin := buildBinario(t)
	trocaTimeout(t, time.Millisecond)
	_, err := Supervisor{Exe: bin}.Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight())
	if !errors.Is(err, domain.ErrWorkerTimeout) {
		t.Fatalf("AC6.11: quer ErrWorkerTimeout, veio %v", err)
	}
}

// AC4.11: o pai mata o worker depois de N bytes gravados no temporário, no meio do
// annotate. O gancho do worker pausa 3 s depois da cópia, então o temporário já tem bytes e o
// filho ainda vive no tick seguinte: o kill é determinístico (antes, sem a pausa, 8 de 10
// rodadas devolviam nil porque o filho terminava antes do primeiro tick). Fixture de
// referência circular, como pede o AC. O original sai intacto: o worker só o lê pelo fd 4.
// Nenhum temporário sobrando é responsabilidade do store (T034); aqui o tmp é do teste.
func TestSupervisor_KillPorTamanho(t *testing.T) {
	bin := buildBinario(t)
	trocaKillAfter(t, 1)
	t.Setenv("OLP_TEST_WORKER_PAUSE_MS", "3000")
	orig, err := os.ReadFile(circularPDF)
	if err != nil {
		t.Fatal(err)
	}
	antes := sha256.Sum256(orig)
	ini := time.Now()
	_, err = Supervisor{Exe: bin}.Write(context.Background(), abreOriginal(t, circularPDF), tmpVazio(t), pedidoHighlight())
	if !errors.Is(err, domain.ErrWorkerKilled) {
		t.Fatalf("AC4.11: quer ErrWorkerKilled, veio %v", err)
	}
	if d := time.Since(ini); d >= 3*time.Second {
		t.Fatalf("AC4.11: levou %s; o kill não aconteceu durante a pausa", d)
	}
	depois, err := os.ReadFile(circularPDF)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(depois) != antes {
		t.Fatal("AC4.11: sha256 do original mudou")
	}
}

// Os ganchos do worker não podem existir no binário de produção (AC4.11). HOW: compila sem a
// tag e procura os nomes das variáveis de ambiente nos bytes; compila com a tag e exige que
// apareçam. O segundo build é o negativo plantado: prova que a busca enxerga a string quando
// ela está lá, senão "ausente" seria verde de graça.
func TestGanchoForaDaProducao(t *testing.T) {
	dir := t.TempDir()
	build := func(nome string, tags ...string) []byte {
		bin := filepath.Join(dir, nome)
		args := append([]string{"build"}, tags...)
		args = append(args, "-o", bin, "./cmd/openlitepdf")
		cmd := exec.Command("go", args...)
		cmd.Dir = "../.."
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build %v: %v\n%s", tags, err, out)
		}
		raw, err := os.ReadFile(bin)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	prod := build("prod")
	teste := build("teste", "-tags", "integration")
	for _, nome := range []string{"OLP_TEST_WORKER_ALLOC_MB", "OLP_TEST_WORKER_PAUSE_MS", "OLP_TEST_WORKER_READ", "OLP_TEST_WORKER_NET", "OLP_TEST_WORKER_WRITE", "OLP_TEST_WORKER_EXEC"} {
		if bytes.Contains(prod, []byte(nome)) {
			t.Errorf("binário de produção contém o gancho %s", nome)
		}
		if !bytes.Contains(teste, []byte(nome)) {
			t.Errorf("negativo plantado: o binário com -tags integration não contém %s; a busca é cega", nome)
		}
	}
}

// ctx cancelado em voo: o pai devolve ctx.Err() e nenhum processo do grupo sobrevive.
// O cancelamento é disparado no onSpawn, logo depois do Start, para o filho ainda não ter
// terminado: o caminho é o do laço, não o do fim normal.
func TestSupervisor_CancelamentoNaoDeixaFilho(t *testing.T) {
	bin := buildBinario(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pgid := 0
	trocaOnSpawn(t, func(pid int) {
		pgid = pid
		cancel()
	})
	_, err := Supervisor{Exe: bin}.Write(ctx, abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("quer context.Canceled, veio %v", err)
	}
	if pgid == 0 {
		t.Fatal("onSpawn não foi chamado: sem pgid não há o que conferir")
	}
	if e := syscall.Kill(-pgid, 0); !errors.Is(e, syscall.ESRCH) {
		t.Fatalf("grupo %d ainda vivo depois do Write: %v", pgid, e)
	}
}

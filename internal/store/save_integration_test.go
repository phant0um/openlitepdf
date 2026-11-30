//go:build integration

package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine/pdfium"
	"openlitepdf/internal/worker"
	"openlitepdf/internal/writer"
)

const (
	integBasicPDF    = "../../testdata/basic.pdf"
	integCircularPDF = "../../testdata/hostile-circular.pdf"
)

// integBuildBinario compila o binário real com a tag integration, como o teste do writer faz.
// WHY processo real: o save precisa exercer fork/exec, fds herdados e o kill de grupo de verdade;
// um fake não prova nada disso.
func integBuildBinario(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "openlitepdf")
	cmd := exec.Command("go", "build", "-tags", "integration", "-o", bin, "./cmd/openlitepdf")
	cmd.Dir = "../.."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// integCopia põe uma cópia do fixture num diretório do teste. O original nunca é tocado.
func integCopia(t *testing.T, fixture string) string {
	t.Helper()
	dados, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	return svDoc(t, t.TempDir(), "doc.pdf", dados)
}

// integAnotacoes abre o arquivo pelo motor pdfium e conta as anotações da página 1. É a
// leitura independente do save: o que o app vê ao reabrir, não o que o store acha que gravou.
func integAnotacoes(t *testing.T, path string) int {
	t.Helper()
	ctx := context.Background()
	e, err := pdfium.New(ctx, pdfium.Options{})
	if err != nil {
		t.Fatalf("pdfium.New: %v", err)
	}
	defer func() { _ = e.Close() }()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := e.Open(ctx, f); err != nil {
		t.Fatalf("reabrir pelo motor: %v", err)
	}
	anns, err := e.Annotations(1)
	if err != nil {
		t.Fatalf("Annotations(1): %v", err)
	}
	return len(anns)
}

func integPedido(deslocamento float64) worker.Request {
	return worker.Request{
		Page:  1,
		Type:  "highlight",
		Quads: []float64{72 + deslocamento, 700, 200 + deslocamento, 700, 72 + deslocamento, 688, 200 + deslocamento, 688},
		Date:  "D:20261117000000Z",
	}
}

// AC4.3 e AC4.16e no motor real: um save grava um highlight que o pdfium lista ao reabrir, e
// um segundo save com o sha devolvido pelo primeiro passa e soma mais uma. Negativo plantado:
// se o save não gravasse nada, a contagem não sairia de base.
func TestSaveIntegracaoDoisSavesReaberturaPeloMotor(t *testing.T) {
	bin := integBuildBinario(t)
	p := integCopia(t, integBasicPDF)
	orig, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	s := Saver{Writer: writer.Supervisor{Exe: bin}, Root: t.TempDir(), Now: time.Now}
	base := integAnotacoes(t, p)

	res1, err := s.Save(context.Background(), p, svSHA(t, p), integPedido(0))
	if err != nil {
		t.Fatalf("primeiro save: %v", err)
	}
	if n := integAnotacoes(t, p); n != base+1 {
		t.Fatalf("depois do primeiro save: %d anotações, quer %d", n, base+1)
	}
	novo, _ := os.ReadFile(p)
	if !bytes.HasPrefix(novo, orig) {
		t.Fatal("AC4.3: o original não é prefixo do arquivo salvo")
	}

	if _, err := s.Save(context.Background(), p, res1.SHA256, integPedido(300)); err != nil {
		t.Fatalf("segundo save com o sha novo: %v", err)
	}
	if n := integAnotacoes(t, p); n != base+2 {
		t.Fatalf("depois do segundo save: %d anotações, quer %d", n, base+2)
	}
}

// AC4.11, parte do store: o worker morre no meio do annotate. O kill vem de fora, pelo grupo
// do filho, no momento em que o temporário já tem bytes. O teste confere que o kill caiu
// durante a pausa (não no fim normal), que o original ficou com o mesmo sha e que o
// temporário não sobrou. Sem a remoção do temporário no save, a última asserção reprova.
//
// O gancho de kill por tamanho (killAfterBytesHook) fica no pacote writer e não é acessível
// daqui. Por isso o kill é externo: o pai do worker é este processo de teste.
func TestSaveIntegracaoWorkerMortoNoMeio(t *testing.T) {
	bin := integBuildBinario(t)
	p := integCopia(t, integCircularPDF)
	dir := filepath.Dir(p)
	orig, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	antes := svSHA(t, p)
	// O worker copia o original e depois dorme: é a janela em que o temporário tem bytes e o
	// filho ainda vive. WHY o nome da variável: o gancho só existe no build de teste.
	t.Setenv("OLP_TEST_WORKER_PAUSE_MS", "3000")

	s := Saver{Writer: writer.Supervisor{Exe: bin}, Root: t.TempDir(), Now: time.Now}
	feito := make(chan error, 1)
	inicio := time.Now()
	go func() {
		_, err := s.Save(context.Background(), p, antes, integPedido(0))
		feito <- err
	}()

	// Espera o filho aparecer e o temporário ter pelo menos o original copiado.
	var filho int
	for i := 0; i < 250 && filho == 0; i++ {
		time.Sleep(20 * time.Millisecond)
		if filho = integFilhoComTemporario(t, dir, len(orig)); filho != 0 {
			break
		}
	}
	if filho == 0 {
		t.Fatal("o filho do worker não apareceu com o temporário populado")
	}
	if err := syscall.Kill(-filho, syscall.SIGKILL); err != nil {
		t.Fatalf("matar grupo %d: %v", filho, err)
	}

	err = <-feito
	if !errors.Is(err, domain.ErrWorkerKilled) {
		t.Fatalf("quer ErrWorkerKilled, veio %v", err)
	}
	if d := time.Since(inicio); d >= 3*time.Second {
		t.Fatalf("o kill caiu depois da pausa (%s), não no meio do annotate", d)
	}
	if svSHA(t, p) != antes {
		t.Fatal("AC4.11: sha do original mudou")
	}
	if tmps := svTemporarios(t, dir); len(tmps) != 0 {
		t.Fatalf("AC4.11: temporário sobrando: %v", tmps)
	}
}

// integFilhoComTemporario devolve o pid de um filho deste processo que já tem um temporário do
// save com pelo menos n bytes; zero quando ainda não há. Filhos diretos deste teste são só o
// worker, porque o go test não lança outros.
func integFilhoComTemporario(t *testing.T, dir string, n int) int {
	t.Helper()
	tmps, err := filepath.Glob(filepath.Join(dir, ".*.tmp"))
	if err != nil || len(tmps) == 0 {
		return 0
	}
	fi, err := os.Stat(tmps[0])
	if err != nil || fi.Size() < int64(n) {
		return 0
	}
	out, err := exec.Command("pgrep", "-P", strconv.Itoa(os.Getpid())).Output()
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(string(bytes.TrimSpace(bytes.Split(out, []byte("\n"))[0])))
	if err != nil {
		return 0
	}
	return pid
}

//go:build integration

package worker

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// buildBinario compila o binário real num diretório temporário. WHY processo real: o teste
// precisa provar o caminho que o pai usa, com fds herdados via ExtraFiles, e não só a
// função Main chamada em memória.
func buildBinario(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "openlitepdf")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/openlitepdf")
	cmd.Dir = "../.." // raiz do módulo, a partir de internal/worker
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// rodarWorker executa o worker com os fds dados. extra vai para ExtraFiles, em ordem: fd 3,
// fd 4, fd 5. Devolve stdout, stderr e o exit code; exit diferente de erro de execução é falha
// do teste. O stderr entra porque exit 2 sozinho não distingue "handshake recusado" de "subcomando
// desconhecido": sem o case __worker na CLI, o usage também sai com 2 e o teste passaria cego.
func rodarWorker(t *testing.T, bin string, stdin string, extra []*os.File) (string, string, int) {
	t.Helper()
	cmd := exec.Command(bin, Subcommand)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.ExtraFiles = extra
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.String(), stderr.String(), 0
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("worker não rodou: %v", err)
	}
	return stdout.String(), stderr.String(), ee.ExitCode()
}

// nonceEmPipe cria um pipe com o nonce escrito e o lado de escrita fechado. Devolve o lado de
// leitura, que vai para o fd 3 do filho.
func nonceEmPipe(t *testing.T, nonce string) *os.File {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	if _, err := w.WriteString(nonce + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return r
}

// temporarioVazio cria o temporário RDWR que o pai abriria com O_EXCL. O teste faz o papel do pai.
func temporarioVazio(t *testing.T) *os.File {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "tmp.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// entradaBasic abre o PDF original só para leitura, como o fd 4 do pai.
func entradaBasic(t *testing.T) *os.File {
	t.Helper()
	f, err := os.Open(basicPDF)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestWorkerProcesso_SemFdsSai2(t *testing.T) {
	// AC7.4: chamado direto, sem handshake, o worker sai com 2 e não processa nada.
	bin := buildBinario(t)
	_, stderr, code := rodarWorker(t, bin, `{"page":1,"type":"highlight"}`, nil)
	if code != 2 {
		t.Fatalf("sem fds: exit %d, want 2", code)
	}
	if !strings.Contains(stderr, "worker:") {
		t.Fatalf("sem fds: stderr %q não vem do worker", stderr)
	}
}

func TestWorkerProcesso_Feliz(t *testing.T) {
	// Pipe com nonce no fd 3, original no fd 4, temporário no fd 5. O pedido não tem caminho:
	// o worker grava só no fd 5. O confinamento por SBPL (nega escrita por caminho) é a T032.
	bin := buildBinario(t)
	nonce := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	orig, err := os.ReadFile(basicPDF)
	if err != nil {
		t.Fatal(err)
	}
	tmp := temporarioVazio(t)
	pedido := `{"page":1,"type":"highlight","quads":[72,700,200,700,72,688,200,688],"date":"D:20261117000000Z"}`

	stdout, _, code := rodarWorker(t, bin, pedido, []*os.File{nonceEmPipe(t, nonce), entradaBasic(t), tmp})
	if code != 0 {
		t.Fatalf("feliz: exit %d, stdout %q", code, stdout)
	}
	var resp struct {
		OK    bool   `json:"ok"`
		Nonce string `json:"nonce"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("resposta não é JSON: %v (%q)", err, stdout)
	}
	if !resp.OK || resp.Nonce != nonce {
		t.Fatalf("resposta: %+v, want ok e eco do nonce", resp)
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

func TestWorkerProcesso_ArquivoRegularNoFd3Sai2(t *testing.T) {
	// Arquivo regular com nonce válido no fd 3: o fstat reprova antes de ler.
	bin := buildBinario(t)
	f, err := os.Create(filepath.Join(t.TempDir(), "nonce"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	if _, err := f.WriteString("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n"); err != nil {
		t.Fatal(err)
	}
	// Volta ao início: sem isto o cursor fica no fim do que foi escrito, a leitura do nonce
	// devolve vazio e o teste reprova pelo formato, não pelo fstat (negativo cego, achado na
	// mutação que desliga o teste de FIFO).
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	pedido := `{"page":1,"type":"highlight","quads":[72,700,200,700,72,688,200,688],"date":"D:20261117000000Z"}`
	_, stderr, code := rodarWorker(t, bin, pedido, []*os.File{f, entradaBasic(t), temporarioVazio(t)})
	if code != 2 {
		t.Fatalf("fd 3 regular: exit %d, want 2", code)
	}
	if !strings.Contains(stderr, "worker:") {
		t.Fatalf("fd 3 regular: stderr %q não vem do worker", stderr)
	}
}

func TestWorkerProcesso_NonceMalformadoSai2(t *testing.T) {
	// "Nonce errado" aqui é nonce malformado (63 hex). O worker não conhece o nonce do pai,
	// só valida o formato; quem confere o eco é o pai (T031).
	bin := buildBinario(t)
	curto := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcde"
	pedido := `{"page":1,"type":"highlight","quads":[72,700,200,700,72,688,200,688],"date":"D:20261117000000Z"}`
	_, stderr, code := rodarWorker(t, bin, pedido, []*os.File{nonceEmPipe(t, curto), entradaBasic(t), temporarioVazio(t)})
	if code != 2 {
		t.Fatalf("nonce malformado: exit %d, want 2", code)
	}
	if !strings.Contains(stderr, "worker:") {
		t.Fatalf("nonce malformado: stderr %q não vem do worker", stderr)
	}
}

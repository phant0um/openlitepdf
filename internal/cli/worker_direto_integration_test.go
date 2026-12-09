//go:build integration

package cli

import (
	"bytes"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestWorkerDiretoBinarioReal cobre AC7.4 no binário real: "__worker" executado direto, sem o
// supervisor (sem fd 3, 4 e 5 herdados e sem nonce), sai com 2, stdout vazio e a causa no stderr.
//
// WHY binário e não dispatch: o teste unitário TestWorkerDiretoSemHandshake troca o registro
// por um fake e não passa pelo Run real. Aqui o exec não repassa os ExtraFiles, então o fd 3 é
// realmente inválido e o handshake falha do jeito que falharia em produção.
//
// Negativo plantado: tornar o erro de handshake em worker.Main um exit 0 faz este teste
// reprovar, porque o código de saída deixa de ser 2.
func TestWorkerDiretoBinarioReal(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "openlitepdf")
	build := exec.Command("go", "build", "-tags", "integration", "-o", bin, "./cmd/openlitepdf")
	build.Dir = filepath.Join("..", "..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	cmd := exec.Command(bin, "__worker")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()

	var ee *exec.ExitError
	if err == nil {
		t.Fatalf("__worker sem handshake saiu com 0; quero 2")
	}
	if !errors.As(err, &ee) {
		t.Fatalf("exec: %v", err)
	}
	if code := ee.ExitCode(); code != 2 {
		t.Fatalf("exit = %d, quero 2 (stderr=%q)", code, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout com handshake ausente: %q (nada pode sair sem o pedido)", stdout.String())
	}
	if !strings.Contains(stderr.String(), "worker:") {
		t.Fatalf("stderr sem a causa do worker: %q", stderr.String())
	}
}

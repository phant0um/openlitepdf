//go:build !integration

package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Gate de caminho nu (Emenda 1, negativo plantado com diretório de nome hostil). O texto do
// perfil não pode conter o caminho do worker; o caminho viaja só em -D. O negativo plantado
// é o próprio assert: um perfil que concatenasse o caminho passaria a conter o diretório.
func TestPerfilNaoContemCaminho(t *testing.T) {
	dir := filepath.Join(t.TempDir(), `a"b)c`)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "worker")
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(Profile(), dir) || strings.Contains(Profile(), "a\"b)c") {
		t.Fatal("o texto do perfil contém caminho ou o nome hostil")
	}
	if !strings.Contains(Profile(), `(param "SELF")`) {
		t.Fatal(`o perfil não usa (param "SELF")`)
	}
	cmd, err := Command(exe, "__worker")
	if err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(exe)
	if err != nil {
		t.Fatal(err)
	}
	if !containsPair(cmd.Args, "-D", "SELF="+real) {
		t.Fatalf("args sem -D SELF=<real>: %q", cmd.Args)
	}
	if cmd.Args[len(cmd.Args)-2] != real || cmd.Args[len(cmd.Args)-1] != "__worker" {
		t.Fatalf("o caminho real e os args não ficaram no fim: %q", cmd.Args)
	}
}

func containsPair(args []string, k, v string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == k && args[i+1] == v {
			return true
		}
	}
	return false
}

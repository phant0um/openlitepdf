//go:build unix

package ui

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// TestGravaAtomicoRespeitaUmask: com umask 077 o export novo sai 0600, como qualquer arquivo que o
// processo criaria. WHY: o Chmod fixo em 0644 ignorava a umask; este teste reprova esse valor.
// A umask do processo é global: o teste não roda em paralelo e restaura a antiga no defer.
func TestGravaAtomicoRespeitaUmask(t *testing.T) {
	antiga := syscall.Umask(0o077)
	defer syscall.Umask(antiga)
	dst := filepath.Join(t.TempDir(), "novo.md")
	if err := gravaAtomico(dst, "x"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if p := info.Mode().Perm(); p != 0o600 {
		t.Fatalf("permissão = %o; quer 600 com umask 077", p)
	}
}

// TestGravaAtomicoUsaPermissaoDoDestino: se o destino já existe, a substituição mantém a permissão
// dele, mesmo com umask 077. WHY: o usuário já escolheu o modo daquele arquivo.
func TestGravaAtomicoUsaPermissaoDoDestino(t *testing.T) {
	antiga := syscall.Umask(0o077)
	defer syscall.Umask(antiga)
	dst := filepath.Join(t.TempDir(), "existente.md")
	if err := os.WriteFile(dst, []byte("velho"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dst, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := gravaAtomico(dst, "novo"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if p := info.Mode().Perm(); p != 0o640 {
		t.Fatalf("permissão = %o; quer 640 do destino existente", p)
	}
}

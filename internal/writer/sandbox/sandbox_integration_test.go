//go:build integration

package sandbox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"openlitepdf/internal/domain"
)

// Caminho do sandbox-exec ausente: Command devolve a sentinela sem montar comando. O
// seam troca o caminho por um inexistente; sem a tag o caso não compila, e isso é de propósito.
func TestCommandSandboxAusente(t *testing.T) {
	restore := SetSandboxExecPathForTest(filepath.Join(t.TempDir(), "nao-existe"))
	defer restore()
	_, err := Command("/bin/sh")
	if !errors.Is(err, domain.ErrSandboxMissing) {
		t.Fatalf("quer ErrSandboxMissing, veio %v", err)
	}
}

// Arquivo existe mas não é executável (e diretório no lugar do binário): a mesma sentinela.
// WHY: o caso "não existe" sozinho deixava viva a mutação que apaga a checagem do bit x
// (achado da revisão T032); sem ela, um sandbox-exec trocado por arquivo comum viraria erro
// opaco no Start em vez do exit 3 de ErrSandboxMissing.
func TestCommandSandboxNaoExecutavel(t *testing.T) {
	dir := t.TempDir()
	semX := filepath.Join(dir, "sandbox-exec")
	if err := os.WriteFile(semX, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for nome, caminho := range map[string]string{"sem bit x": semX, "diretório": dir} {
		t.Run(nome, func(t *testing.T) {
			restore := SetSandboxExecPathForTest(caminho)
			defer restore()
			if _, err := Command("/bin/sh"); !errors.Is(err, domain.ErrSandboxMissing) {
				t.Fatalf("quer ErrSandboxMissing, veio %v", err)
			}
		})
	}
}

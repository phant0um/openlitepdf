package cli

import (
	"errors"
	"os"
	"testing"

	"openlitepdf/internal/domain"
)

// FuzzOpenRegular prova a borda de abertura da CLI: o que sai como arquivo aberto é sempre arquivo
// comum, e pasta ou caminho inexistente sai como erro de usuário com o código certo, nunca como
// descritor aberto. WHY: sem essa checagem, um FIFO ou uma pasta chegaria ao motor e travaria o
// processo ou falharia de forma confusa.
//
// O caminho fuzzado roda dentro de um diretório temporário (t.Chdir). Nada fora dele é aberto.
func FuzzOpenRegular(f *testing.F) {
	f.Add("doc.pdf")
	f.Add("pasta")
	f.Add("")
	f.Add("missing.pdf")
	f.Add("doc.pdf/")
	f.Add("doc.pdf\x00")
	f.Add("../doc.pdf")
	f.Fuzz(func(t *testing.T, name string) {
		dir := t.TempDir()
		t.Chdir(dir)
		if err := os.WriteFile("doc.pdf", []byte("%PDF-1.4\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir("pasta", 0o700); err != nil {
			t.Fatal(err)
		}
		f, err := openRegular(name)
		if err != nil {
			var ue domain.UserError
			if errors.As(err, &ue) && ue.Exit != domain.ExitUsage {
				t.Fatalf("erro de usuário %q saiu com exit %v, esperado ExitUsage", ue.Code, ue.Exit)
			}
			return
		}
		defer func() { _ = f.Close() }()
		fi, err := f.Stat()
		if err != nil || !fi.Mode().IsRegular() {
			t.Fatalf("abriu %q, mas não é arquivo regular: %v", name, err)
		}
	})
}

package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzCanonical prova o caminho que identifica o Documento: absoluto, arquivo regular, sem
// symlink no resultado, idempotente, e nunca um caminho com NUL. WHY: duas grafias do mesmo
// PDF caem em backups diferentes se a canonização não for idempotente, e um symlink no resultado
// faria o backup seguir o atalho e não o arquivo real.
//
// O fuzz roda dentro de um diretório temporário (t.Chdir), com um PDF e um atalho criados por
// ele. Nada fora de t.TempDir é tocado, mesmo que o caminho fuzzado seja hostil.
func FuzzCanonical(f *testing.F) {
	f.Add("doc.pdf")
	f.Add("link.pdf")
	f.Add("pasta")
	f.Add("")
	f.Add("/")
	f.Add("./doc.pdf")
	f.Add("../doc.pdf")
	f.Add("doc.pdf/")
	f.Add("link.pdf/..")
	f.Add("missing.pdf")
	f.Add("doc.pdf\x00")
	f.Add("\xff\xfe")
	f.Fuzz(func(t *testing.T, name string) {
		dir := t.TempDir()
		t.Chdir(dir)
		if err := os.WriteFile("doc.pdf", []byte("%PDF-1.4\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir("pasta", 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("doc.pdf", "link.pdf"); err != nil {
			t.Fatal(err)
		}
		got, err := Canonical(name)
		if err != nil {
			if got != "" {
				t.Fatalf("erro %v, mas devolveu caminho %q", err, got)
			}
			return
		}
		if strings.ContainsRune(name, 0) || strings.ContainsRune(got, 0) {
			t.Fatalf("aceitou NUL: entrada %q saída %q", name, got)
		}
		if !filepath.IsAbs(got) {
			t.Fatalf("resultado não absoluto: %q", got)
		}
		fi, err := os.Stat(got)
		if err != nil || !fi.Mode().IsRegular() {
			t.Fatalf("resultado não é arquivo regular: %q (%v)", got, err)
		}
		// Sem symlink no resultado: o nome que vai para a chave de backup é o arquivo real.
		real, err := filepath.EvalSymlinks(got)
		if err != nil || real != got {
			t.Fatalf("resultado ainda tem symlink: %q -> %q (%v)", got, real, err)
		}
		// Idempotência: canonizar o resultado não muda nada.
		again, err := Canonical(got)
		if err != nil || again != got {
			t.Fatalf("não idempotente: %q -> %q (%v)", got, again, err)
		}
	})
}

package ui

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFinalizaExportNaoSobrescreveComExtensaoAusente cobre o caso em que o diálogo devolveu o nome
// sem extensão e o ".md" correspondente já existe. WHY: o NSSavePanel só checou "notas"; sem esta
// checagem o rename trocaria "notas.md" em silêncio. Negativo: sem o Lstat, o conteúdo antigo some.
func TestFinalizaExportNaoSobrescreveComExtensaoAusente(t *testing.T) {
	dir := t.TempDir()
	antigo := filepath.Join(dir, "notas.md")
	if err := os.WriteFile(antigo, []byte("antigo"), 0o644); err != nil {
		t.Fatal(err)
	}
	pede := func(string) (string, bool) { return filepath.Join(dir, "notas"), true }
	ok, err := finalizaExport(pede, "qualquer", "novo", gravaAtomico)
	if err == nil || ok {
		t.Fatalf("ok=%v err=%v; quer nada gravado e erro", ok, err)
	}
	got, readErr := os.ReadFile(antigo)
	if readErr != nil || string(got) != "antigo" {
		t.Fatalf("notas.md = %q, %v; quer conteúdo antigo intacto", got, readErr)
	}
	if nomes := listaDir(t, dir); len(nomes) != 1 {
		t.Fatalf("diretório = %v; quer só notas.md", nomes)
	}
}

// TestFinalizaExportGravaComExtensaoAusenteSemDestino garante que a checagem não bloqueia o caso
// comum: nome sem extensão e nenhum arquivo de mesmo nome. Sem este teste, uma checagem que sempre
// recusa passaria no teste acima.
func TestFinalizaExportGravaComExtensaoAusenteSemDestino(t *testing.T) {
	dir := t.TempDir()
	pede := func(string) (string, bool) { return filepath.Join(dir, "novo"), true }
	ok, err := finalizaExport(pede, "qualquer", "conteúdo", gravaAtomico)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v; quer gravado", ok, err)
	}
	got, readErr := os.ReadFile(filepath.Join(dir, "novo.md"))
	if readErr != nil || string(got) != "conteúdo" {
		t.Fatalf("novo.md = %q, %v", got, readErr)
	}
}

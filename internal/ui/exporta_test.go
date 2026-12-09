package ui

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// AC11.7: o nome sugerido, a extensão, a gravação atômica e o cancelar. O diálogo real é manual; os
// testes cobrem a regra com funções puras e diretório temporário.

// TestNomePadraoExport cobre o nome que o diálogo sugere. WHY os casos hostis: o nome vem do disco e
// pode trazer ":" ou quebra de linha; um nome só de extensão não pode virar arquivo oculto sem nome.
func TestNomePadraoExport(t *testing.T) {
	cases := []struct {
		name, pdf, want string
	}{
		{"comum", "/a/Apostila.pdf", "Apostila - anotações.md"},
		{"sem extensão", "/a/semext", "semext - anotações.md"},
		{"dois pontos e quebra de linha", "/a/x:y\nz.pdf", "x_y_z - anotações.md"},
		{"só extensão", "/a/.pdf", "Documento - anotações.md"},
		{"espaço nas pontas", "/a/   .pdf", "Documento - anotações.md"},
		{"ponto no meio do nome", "/a/v1.2.pdf", "v1.2 - anotações.md"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := nomePadraoExport(c.pdf); got != c.want {
				t.Fatalf("nomePadraoExport(%q) = %q; quer %q", c.pdf, got, c.want)
			}
		})
	}
}

// TestNomePadraoExportCorta: nome longo não pode passar do limite do sistema de arquivos. 200 runas
// de "a" mais o sufixo; o teste confere o corte, não o número exato de bytes.
func TestNomePadraoExportCorta(t *testing.T) {
	longo := strings.Repeat("a", 300) + ".pdf"
	got := nomePadraoExport("/x/" + longo)
	if !strings.HasPrefix(got, strings.Repeat("a", 200)+" - anotações") || strings.Contains(got, strings.Repeat("a", 201)) {
		t.Fatalf("nome longo não foi cortado em 200 runas: %d bytes", len(got))
	}
}

// TestGarantiaMd: o .md entra quando falta e não duplica quando já está lá, em qualquer caixa.
func TestGarantiaMd(t *testing.T) {
	cases := map[string]string{
		"nota":     "nota.md",
		"nota.md":  "nota.md",
		"nota.MD":  "nota.MD",
		"nota.txt": "nota.txt.md",
		"v1.2":     "v1.2.md",
	}
	for in, want := range cases {
		if got := garantiaMd(in); got != want {
			t.Fatalf("garantiaMd(%q) = %q; quer %q", in, got, want)
		}
	}
}

// listaDir devolve os nomes do diretório. Usado para provar que nenhum temporário sobrou.
func listaDir(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var nomes []string
	for _, e := range ents {
		nomes = append(nomes, e.Name())
	}
	return nomes
}

// TestGravaAtomicoCriaArquivo: o conteúdo chega no destino e o diretório fica só com ele, sem temporário.
func TestGravaAtomicoCriaArquivo(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "saida.md")
	if err := gravaAtomico(dst, "conteúdo"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "conteúdo" {
		t.Fatalf("destino = %q, %v; quer %q", got, err, "conteúdo")
	}
	if nomes := listaDir(t, dir); len(nomes) != 1 {
		t.Fatalf("diretório tem %v; quer só saida.md", nomes)
	}
}

// TestGravaAtomicoFalhaNoMeioNaoDeixaParcial: a escrita escreve um pedaço e falha. O destino não pode
// existir e o temporário precisa ter sido removido. Negativo: gravar direto no destino deixaria o
// pedaço no arquivo final, e este teste reprova.
func TestGravaAtomicoFalhaNoMeioNaoDeixaParcial(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "saida.md")
	falha := errors.New("disco cheio no meio")
	err := gravaAtomicoCom(dst, func(w io.Writer) error {
		_, _ = w.Write([]byte("parcial"))
		return falha
	})
	if !errors.Is(err, falha) {
		t.Fatalf("erro = %v; quer o da escrita", err)
	}
	if _, statErr := os.Stat(dst); !os.IsNotExist(statErr) {
		t.Fatalf("destino existe após falha no meio: %v", statErr)
	}
	if nomes := listaDir(t, dir); len(nomes) != 0 {
		t.Fatalf("sobrou arquivo após falha: %v", nomes)
	}
}

// TestFinalizaExportCancelaNaoGrava: cancelar no diálogo não chama grava e não cria arquivo. O grava
// aqui falha o teste se for chamado.
func TestFinalizaExportCancelaNaoGrava(t *testing.T) {
	dir := t.TempDir()
	cancela := func(string) (string, bool) { return "", false }
	grava := func(string, string) error {
		t.Fatal("cancelar chamou a gravação")
		return nil
	}
	gravou, err := finalizaExport(cancela, "nome", "texto", grava)
	if err != nil || gravou {
		t.Fatalf("finalizaExport cancelado = (%v, %v); quer (false, nil)", gravou, err)
	}
	if nomes := listaDir(t, dir); len(nomes) != 0 {
		t.Fatalf("cancelar criou arquivo: %v", nomes)
	}
}

// TestFinalizaExportGravaComExtensao: a escolha sem .md ganha a extensão antes de gravar, e o texto
// chega inteiro ao caminho escolhido.
func TestFinalizaExportGravaComExtensao(t *testing.T) {
	dir := t.TempDir()
	escolhe := func(string) (string, bool) { return filepath.Join(dir, "minha-nota"), true }
	gravou, err := finalizaExport(escolhe, "nome", "corpo", gravaAtomico)
	if err != nil || !gravou {
		t.Fatalf("finalizaExport = (%v, %v); quer (true, nil)", gravou, err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "minha-nota.md"))
	if err != nil || string(got) != "corpo" {
		t.Fatalf("minha-nota.md = %q, %v; quer %q", got, err, "corpo")
	}
}

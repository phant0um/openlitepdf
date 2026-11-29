package main

import (
	"os"
	"path/filepath"
	"testing"
)

// bidiList é a lista esperada escrita à mão, sem chamar isBidiControl: se a função de
// produção perder uma rune, o teste reprova em vez de concordar com ela.
var bidiList = []rune{
	0x061C, 0x200E, 0x200F,
	0x202A, 0x202B, 0x202C, 0x202D, 0x202E,
	0x2066, 0x2067, 0x2068, 0x2069,
}

// Negativo plantado: cada rune da lista, crua num fonte, tem que ser achada na posição certa.
func TestAchaCadaBidi(t *testing.T) {
	for _, r := range bidiList {
		src := "package x\n// ab" + string(r) + "cd\n"
		got := scanBytes("x.go", []byte(src))
		if len(got) != 1 || got[0].Rune != r || got[0].Line != 2 || got[0].Col != 6 {
			t.Errorf("%U: achados %+v, quero 1 na linha 2 coluna 6", r, got)
		}
	}
}

// Controle positivo: vizinhos da faixa e Cf legítimos (ZWJ de emoji, hífen suave) passam.
func TestIgnoraVizinhosELegitimos(t *testing.T) {
	for _, r := range []rune{0x2029, 0x202F, 0x2065, 0x206A, 0x200D, 0x00AD, 0x200B} {
		if got := scanBytes("x.go", []byte("a"+string(r)+"b")); len(got) != 0 {
			t.Errorf("%U não é controle bidi, mas foi achado: %+v", r, got)
		}
	}
	if got := scanBytes("x.go", []byte(`s := "\u202E" // escape é permitido`)); len(got) != 0 {
		t.Errorf("escape textual não pode reprovar: %+v", got)
	}
}

func TestPulaBinario(t *testing.T) {
	data := []byte("\x00bin" + string(rune(0x202E)))
	if got := scanBytes("x.bin", data); len(got) != 0 {
		t.Errorf("binário com NUL deve ser pulado: %+v", got)
	}
}

// Varredura de diretório: plantado em .go reprova; o mesmo conteúdo em .pdf e dentro de
// .git não conta. Diretório temporário, sem tocar a árvore real.
func TestScanDiretorio(t *testing.T) {
	dir := t.TempDir()
	evil := "x" + string(rune(0x202E)) + "y\n"
	must := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must(filepath.Join(dir, "limpo.go"), "package x\n")
	must(filepath.Join(dir, "fixture.pdf"), evil)
	must(filepath.Join(dir, ".git", "HEAD"), evil)

	got, err := scan(dir)
	if err != nil || len(got) != 0 {
		t.Fatalf("árvore limpa: achados %+v, erro %v", got, err)
	}

	must(filepath.Join(dir, "sub", "plantado.md"), evil)
	got, err = scan(dir)
	if err != nil || len(got) != 1 || filepath.Base(got[0].Path) != "plantado.md" {
		t.Fatalf("plantado: achados %+v, erro %v; quero só plantado.md", got, err)
	}
}

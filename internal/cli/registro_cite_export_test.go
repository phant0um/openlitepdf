package cli

import (
	"bytes"
	"strings"
	"testing"
)

// runBinario passa pela mesma porta que o main usa (Run), com writers em memória. WHY Run e não
// dispatch com um registro montado à mão: o teste tem de pegar um comando que falte no registro
// de produção, e só o defaultRegistry mostra isso.
func runBinario(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	return code, out.String(), errb.String()
}

// T107: o --help global tem de listar cite e export-annots. WHY a linha com dois espaços antes do
// nome: é o formato de globalUsage, e casa só com o nome do comando, não com um trecho do Usage.
// Negativo plantado: tirar citeCommand de commands() faz este teste reprovar.
func TestHelpGlobalListaCiteEExportAnnots(t *testing.T) {
	code, out, errs := runBinario("--help")
	if code != 0 {
		t.Fatalf("--help: exit = %d, quer 0; stderr = %q", code, errs)
	}
	for _, nome := range []string{"cite", "export-annots"} {
		if !strings.Contains(out, "\n  "+nome+"  ") {
			t.Fatalf("--help não lista %q:\n%s", nome, out)
		}
	}
}

// T107: sem argumentos posicionais, cite e export-annots são uso inválido (exit 2) e não tocam
// no stdout. WHY stdout vazio: a saída de citação ou de export nunca pode sair antes de haver PDF.
// Os dois erros saem pelo catálogo (usageError), com código de uso.
func TestCiteEExportAnnotsSemArgsDaoExit2(t *testing.T) {
	for _, nome := range []string{"cite", "export-annots"} {
		t.Run(nome, func(t *testing.T) {
			code, out, errs := runBinario(nome)
			if code != 2 {
				t.Fatalf("exit = %d, quer 2; stderr = %q", code, errs)
			}
			if out != "" {
				t.Fatalf("stdout não vazio em erro de uso: %q", out)
			}
			if !strings.Contains(errs, "informe um PDF") {
				t.Fatalf("stderr sem a causa de uso: %q", errs)
			}
		})
	}
}

// T107: --help do próprio subcomando sai com exit 0 e mostra o nome dele, como os outros comandos.
func TestCiteEExportAnnotsHelpProprioSaiComZero(t *testing.T) {
	for _, nome := range []string{"cite", "export-annots"} {
		t.Run(nome, func(t *testing.T) {
			code, out, errs := runBinario(nome, "--help")
			if code != 0 {
				t.Fatalf("exit = %d, quer 0; stderr = %q", code, errs)
			}
			if !strings.Contains(out, "uso: openlitepdf "+nome) {
				t.Fatalf("--help do %s sem o uso: %q", nome, out)
			}
		})
	}
}

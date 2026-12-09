//go:build integration

package cli

import (
	"strings"
	"testing"
)

// AC6.10 na mensagem: com o teto de memória do motor reduzido, o render sai com exit 1 e a
// mensagem do catálogo para memória do motor, não "Erro interno inesperado". WHY um teste
// separado do de exit code: aquele só exige código 1, e o erro sem tradução também sai com 1,
// então o código sozinho não distingue o caminho certo do errado.
// WHY checar o texto do catálogo: é o que o usuário lê. Se a recusa do wazero perder o
// sentinela no caminho até domain.Classify, a mensagem cai em "internal" e este teste reprova.
func TestIntegAC610TetoDeMemoriaMensagemDoCatalogo(t *testing.T) {
	bin, home := anConstroiBin(t), t.TempDir()
	doc := anCopia(t, "basic.pdf")
	code, _, errb := anRoda(t, bin, home, []string{"OLP_TEST_ENGINE_MEM_PAGES=32"}, "render", doc, "--page", "1")
	if code != 1 {
		t.Fatalf("AC6.10: exit %d, quer 1; stderr %q", code, errb)
	}
	const quer = "O motor PDF estourou o limite de 1 GiB de memória."
	if !strings.Contains(errb, quer) {
		t.Fatalf("AC6.10: stderr sem a mensagem do catálogo %q; veio %q", quer, errb)
	}
	if strings.Contains(errb, "Erro interno inesperado") {
		t.Fatalf("AC6.10: erro de memória do motor caiu em internal: %q", errb)
	}
}

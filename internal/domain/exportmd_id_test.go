package domain

import (
	"strings"
	"testing"
)

// linhaComChave monta uma linha com a chave canônica real, para o ID sair do Key e não de um valor
// escolhido à mão. WHY: o export tem de imprimir o ID da chave que o cite vai comparar.
func linhaComChave(pag int, chave string) PanelRow {
	r := linhaBase(pag, "Highlight", "trecho "+chave, "")
	r.Key = chave
	return r
}

// TestExportaTemIDDeCadaLinha cobre AC11.8: cada seção leva "ID: " com o IDCurto da própria chave.
// Negativo plantado: export sem a linha ID tem contagem 0 e reprova; ID de outra linha reprova o
// casamento por seção.
func TestExportaTemIDDeCadaLinha(t *testing.T) {
	c1, c2 := "1|Highlight|a|x", "2|Underline|b|y"
	out := ExportaAnotacoes(metaBase(), []PanelRow{linhaComChave(1, c1), linhaComChave(2, c2)}, false)

	for _, chave := range []string{c1, c2} {
		linha := "ID: " + IDCurto(chave) + "\n"
		if n := strings.Count(out, linha); n != 1 {
			t.Fatalf("ID de %q aparece %d vezes, quer 1; saída:\n%s", chave, n, out)
		}
	}
	if n := strings.Count(out, "\nID: "); n != 2 {
		t.Fatalf("seções com linha ID = %d, quer 2 (uma por Anotação)", n)
	}
}

// TestExportaIDLogoDepoisDaReferencia prova a posição: a linha ID vem na seção, logo depois de
// "Referência:" e antes da citação. WHY essa ordem: a pessoa lê a Referência e o ID juntos como
// cabeçalho da Anotação, e o trecho em citação continua sendo o corpo.
func TestExportaIDLogoDepoisDaReferencia(t *testing.T) {
	chave := "1|Highlight|a|x"
	out := ExportaAnotacoes(metaBase(), []PanelRow{linhaComChave(1, chave)}, false)
	want := "Referência: basic.pdf, p. 1\nID: " + IDCurto(chave) + "\n\n> "
	if !strings.Contains(out, want) {
		t.Fatalf("ID fora da posição: falta %q na saída:\n%s", want, out)
	}
}

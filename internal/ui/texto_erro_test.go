package ui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"openlitepdf/internal/domain"
)

// TestTextoErroSanitizaCaminho monta o nome do arquivo com runes de propósito: U+202E
// (inverte a ordem visual, o "Trojan Source") e uma quebra de linha, que abriria uma
// segunda linha no alerta. Um literal \u202e escrito à mão em Write/Edit chega como a rune
// crua e some do teste, por isso o caminho sai de []rune.
// Negativo plantado: sem o Sanitize em textoErro, o U+202E e o '\n' voltam e o teste reprova.
func TestTextoErroSanitizaCaminho(t *testing.T) {
	caminho := string([]rune{'/', 'd', 'o', 'c', 's', '/', 'a', 'b', 'c', 0x202E, 't', 'x', 't', '\n', 'x', '.', 'p', 'd', 'f'})
	err := domain.UserError{
		Cause: "Não foi possível abrir " + caminho,
		Next:  "Confira o arquivo.",
	}
	got := textoErro(err)

	if strings.ContainsRune(got, 0x202E) {
		t.Fatalf("textoErro manteve U+202E: %q", got)
	}
	if strings.ContainsRune(got, '\n') {
		t.Fatalf("textoErro manteve quebra de linha: %q", got)
	}
	if !strings.Contains(got, "Confira o arquivo.") {
		t.Fatalf("textoErro perdeu o próximo passo: %q", got)
	}
}

// TestTextoErroLimitaTamanho confere o teto de 300 runes: o caminho longo é cortado, a
// reticências marcam o corte, e o corte não quebra um caractere multibyte no meio.
// Negativo plantado: sem limitaErro, a saída passa de 300 runes e o teste reprova.
func TestTextoErroLimitaTamanho(t *testing.T) {
	// 'ç' ocupa dois bytes: se o corte fosse por byte, sairia UTF-8 inválido.
	longo := strings.Repeat("ç", 1000)
	got := textoErro(domain.UserError{Cause: longo, Next: "Próximo passo."})

	if n := utf8.RuneCountInString(got); n != limiteTextoErro {
		t.Fatalf("tamanho em runes = %d; quer %d", n, limiteTextoErro)
	}
	if !utf8.ValidString(got) {
		t.Fatalf("saída com UTF-8 inválido após o corte")
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("corte sem reticências: fim = %q", got[len(got)-10:])
	}
}

// TestLimitaErroCurtoNaoMexe garante que mensagem dentro do teto volta idêntica.
func TestLimitaErroCurtoNaoMexe(t *testing.T) {
	const s = "arquivo curto. Tente de novo."
	if got := limitaErro(s); got != s {
		t.Fatalf("limitaErro(%q) = %q; quer o texto intacto", s, got)
	}
}

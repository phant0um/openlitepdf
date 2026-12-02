package domain

import "testing"

// s monta a string a partir de runes. Literal \uXXXX escrito à mão em Write/Edit chega
// como a rune crua e some do teste; com []rune o valor do caractere fica explícito.
func s(rs ...rune) string { return string(rs) }

// TestSanitizeSeparadoresDeLinha cobre U+2028 e U+2029 (F-19). Em SingleLine viram espaço,
// como a quebra comum; em MultiLine viram '\n', para o clipboard manter a separação.
// Negativo plantado: sem o case dos separadores, a saída perde a separação e o teste reprova.
func TestSanitizeSeparadoresDeLinha(t *testing.T) {
	casos := []struct {
		nome string
		in   string
		mode SanitizeMode
		want string
	}{
		{"2028 vira espaço em SingleLine", s('a', 0x2028, 'b'), SingleLine, "a b"},
		{"2029 vira espaço em SingleLine", s('a', 0x2029, 'b'), SingleLine, "a b"},
		{"2028 vira quebra em MultiLine", s('a', 0x2028, 'b'), MultiLine, "a\nb"},
		{"2029 vira quebra em MultiLine", s('a', 0x2029, 'b'), MultiLine, "a\nb"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := Sanitize(c.in, c.mode); got != c.want {
				t.Fatalf("Sanitize(%q) = %q; quer %q", c.in, got, c.want)
			}
		})
	}
}

// TestSanitizeInvisiveisSaem cobre os caracteres de largura zero, as marcas de
// formatação de FFF9-FFFB e as tags E0000-E007F. Todos saem nos dois modos: são invisíveis
// e nenhum deles vira separador. Os limites (200A, FFF8, E0080) ficam de fora de propósito
// e devem continuar no texto, para o teste pegar um intervalo largo demais.
// Negativo plantado: sem isInvisivel na guarda, a rune aparece na saída e o teste reprova.
func TestSanitizeInvisiveisSaem(t *testing.T) {
	invisiveis := []rune{0x200B, 0x200C, 0x2060, 0xFEFF, 0xFFF9, 0xFFFA, 0xFFFB, 0xE0001, 0xE0041, 0xE007F}
	for _, r := range invisiveis {
		for _, mode := range []SanitizeMode{SingleLine, MultiLine} {
			in := s('a', r, 'b')
			if got := Sanitize(in, mode); got != "ab" {
				t.Fatalf("U+%04X modo %d: Sanitize(%q) = %q; quer \"ab\"", r, mode, in, got)
			}
		}
	}
}

// TestSanitizeZWJPreservado trava a exceção: U+200D fica no texto porque é o ZWJ do emoji,
// e o teste committed já exige isso. Se alguém incluir 200D na guarda, este teste acusa.
func TestSanitizeZWJPreservado(t *testing.T) {
	in := s(0x1F468, 0x200D, 0x1F469)
	if got := Sanitize(in, SingleLine); got != in {
		t.Fatalf("ZWJ removido: %q", got)
	}
}

// TestSanitizeLimitesDeIntervalo mantém no texto o que está fora dos intervalos novos:
// U+200A (logo antes de 200B), U+2061 (logo após 2060), U+FFF8 (antes de FFF9) e U+E0080
// (depois de E007F). Se a guarda crescesse para um intervalo mais largo, estes caracteres
// sumiriam sem que nenhum outro teste reclamasse.
func TestSanitizeLimitesDeIntervalo(t *testing.T) {
	fora := []rune{0x200A, 0x2061, 0xFFF8, 0xE0080}
	for _, r := range fora {
		in := s('a', r, 'b')
		if got := Sanitize(in, MultiLine); got != in {
			t.Fatalf("U+%04X saiu indevidamente: %q", r, got)
		}
	}
}

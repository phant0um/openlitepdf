package domain

import (
	"testing"
)

// Os casos de Sanitize cobrem AC7.4 (título de bookmark sem C0/C1), AC9.4 (trecho
// do painel) e AC9.8 (texto copiado). Cada linha diz o porquê no nome.
func TestSanitize(t *testing.T) {
	cases := []struct {
		name string
		in   string
		mode SanitizeMode
		want string
	}{
		// ESC some, o resto da sequência fica: não interpretamos ANSI, só tiramos o controle.
		{"ESC removido, texto da sequência fica", "Cap\x1b[31m1", SingleLine, "Cap[31m1"},
		{"ESC removido em multi", "Cap\x1b[31m1", MultiLine, "Cap[31m1"},
		// C0, DEL e C1 somem nos dois modos.
		{"C0, DEL e C1 somem em single", "a\x00b\x7fc\u0085d\u009be", SingleLine, "abcde"},
		{"C0, DEL e C1 somem em multi", "a\x00b\x7fc\u0085d\u009be", MultiLine, "abcde"},
		// Quebra e tab: multi mantém (\r\n e \r viram \n), single troca cada sequência por um espaço.
		{"quebras e tab em multi", "linha1\r\nlinha2\rlinha3\tx", MultiLine, "linha1\nlinha2\nlinha3\tx"},
		{"quebras e tab em single", "linha1\r\nlinha2\rlinha3\tx", SingleLine, "linha1 linha2 linha3 x"},
		// Sequência de separadores vira UM espaço; sem isso o título ganha buracos no meio.
		{"sequência de quebras vira um espaço", "a\n\n\tb", SingleLine, "a b"},
		{"espaço original preservado", "a  b", SingleLine, "a  b"},
		{"\\r sozinho em multi vira \\n", "a\rb", MultiLine, "a\nb"},
		{"\\r\\n conta como uma quebra só", "a\r\nb", SingleLine, "a b"},
		// Trim só em single; em multi o espaço das pontas é texto e fica.
		{"trim das pontas em single", "\n\n  título \t\n", SingleLine, "título"},
		{"multi não faz trim", "  x  ", MultiLine, "  x  "},
		{"espaço normal fica", "a b", SingleLine, "a b"},
		// Bidi e byte inválido.
		{"exemplo Trojan Source", "abc\u202etxt.exe", SingleLine, "abctxt.exe"},
		{"byte UTF-8 inválido vira U+FFFD", "ok\xffok", SingleLine, "ok�ok"},
		// Fora da lista: ZWJ e soft hyphen são texto legítimo, não podem sumir.
		{"ZWJ de emoji preservado", "👨\u200d👩", SingleLine, "👨\u200d👩"},
		{"soft hyphen preservado", "a\u00adb", MultiLine, "a\u00adb"},
		{"vazio em single", "", SingleLine, ""},
		{"vazio em multi", "", MultiLine, ""},
		{"acentos e CJK inalterados", "São Paulo 日本語 çãé", SingleLine, "São Paulo 日本語 çãé"},
		{"acentos e CJK inalterados em multi", "São Paulo 日本語 çãé", MultiLine, "São Paulo 日本語 çãé"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Sanitize(tc.in, tc.mode); got != tc.want {
				t.Fatalf("Sanitize(%q, %d) = %q, quer %q", tc.in, tc.mode, got, tc.want)
			}
		})
	}
}

// Cada rune da lista bidi é removida sozinha. Lista escrita aqui à mão, e não copiada
// de sanitize.go, para o teste pegar se alguém encolher a lista de produção.
func TestSanitizeRemoveCadaBidi(t *testing.T) {
	bidi := []rune{0x061C, 0x200E, 0x200F, 0x202A, 0x202B, 0x202C, 0x202D, 0x202E,
		0x2066, 0x2067, 0x2068, 0x2069}
	for _, r := range bidi {
		for _, mode := range []SanitizeMode{SingleLine, MultiLine} {
			in := "a" + string(r) + "b"
			if got := Sanitize(in, mode); got != "ab" {
				t.Fatalf("bidi U+%04X modo %d: Sanitize(%q) = %q, quer \"ab\"", r, mode, in, got)
			}
		}
	}
}

// Propriedade: aplicar duas vezes dá o mesmo que aplicar uma vez, e a saída nunca traz
// rune proibida. A checagem usa ranges escritos no teste, sem chamar a produção.
func TestSanitizeIdempotenteESemProibidas(t *testing.T) {
	entradas := []string{
		"",
		"ok\xffok",
		"Cap\x1b[31m1",
		"a\x00b\x7fc\u0085d\u009be",
		"linha1\r\nlinha2\rlinha3\tx",
		"\n\n  título \t\n",
		"abc\u202etxt.exe",
		"x\r\n\r\ny\t\u2066z\u200f",
		"  \u0085 \u200e\n\x1b ",
		"👨\u200d👩 e\u00ad f",
		"日本語\x07\u061c\u2069",
		"a\n\nb",
	}
	modos := []SanitizeMode{SingleLine, MultiLine}
	for _, mode := range modos {
		for _, in := range entradas {
			primeira := Sanitize(in, mode)
			if segunda := Sanitize(primeira, mode); segunda != primeira {
				t.Errorf("não idempotente modo %d: %q -> %q -> %q", mode, in, primeira, segunda)
			}
			if r, ruim := runeProibida(primeira, mode); ruim {
				t.Errorf("modo %d, entrada %q: saída %q traz rune proibida U+%04X", mode, in, primeira, r)
			}
		}
	}
}

// runeProibida devolve a primeira rune que não pode sobreviver. Os ranges vêm da
// especificação, não de Sanitize. Em multi, \n e \t são permitidos; \r nunca.
func runeProibida(s string, mode SanitizeMode) (rune, bool) {
	for _, r := range s {
		if r == '\r' {
			return r, true
		}
		if r == '\n' || r == '\t' {
			if mode == SingleLine {
				return r, true
			}
			continue
		}
		if r < 0x20 || r == 0x7F || (r >= 0x80 && r <= 0x9F) {
			return r, true
		}
		if r == 0x061C || r == 0x200E || r == 0x200F ||
			(r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) {
			return r, true
		}
	}
	return 0, false
}

// Sanity do helper de teste: se a checagem de proibida não detecta um negativo plantado,
// o teste de propriedade acima seria verde de graça.
func TestRuneProibidaDetectaNegativo(t *testing.T) {
	if _, ruim := runeProibida("a\u202eb", SingleLine); !ruim {
		t.Fatal("runeProibida não viu bidi plantado")
	}
	if _, ruim := runeProibida("a\nb", MultiLine); ruim {
		t.Fatal("runeProibida acusou \\n em multi, que é permitido")
	}
}

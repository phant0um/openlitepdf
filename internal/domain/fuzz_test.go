package domain

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// fuzzCodifica empacota floats como bits little-endian, 8 bytes cada. WHY: o fuzz entrega
// []byte, e assim o corpus alcança NaN, Inf e -0 pelos bits, que um float literal não cobriria.
func fuzzCodifica(vs ...float64) []byte {
	b := make([]byte, 8*len(vs))
	for i, v := range vs {
		binary.LittleEndian.PutUint64(b[i*8:], math.Float64bits(v))
	}
	return b
}

// FuzzURIAllowed prova a allowlist de esquemas: só http, https e mailto passam, nunca com
// controle, espaço, byte inválido ou truque de caixa/percent que disfarce javascript: ou file:.
// Também prova que DisplayURL nunca devolve caractere invisível ou bidi cru, porque é isso que
// o usuário lê antes de confirmar o link.
func FuzzURIAllowed(f *testing.F) {
	f.Add("https://example.com/a?b=c#d")
	f.Add("HTTPS://EXAMPLE.com")
	f.Add("mailto:a@b.c?subject=x@y")
	f.Add("javascript:alert(1)")
	f.Add("JaVaScRiPt:alert(1)")
	f.Add("java\tscript:alert(1)")
	f.Add(" javascript:alert(1)")
	f.Add("javascript%3Aalert(1)")
	f.Add("file:///etc/passwd")
	f.Add("ms-msdt:/id PCWDiagnostic")
	f.Add("https:/sem-autoridade")
	f.Add("https://a@b@evil.com/")
	f.Add("https://[::1:80/")
	f.Add("https://\xe2\x80\xae" + "moc.elgoog") // U+202E no host (Trojan Source)
	f.Add("https://b\xc3\xbccher.example")       // homógrafo em label não ASCII
	f.Add("https://x\xc2\x85y")                  // C1 NEL
	f.Add("https://x\x7fy")                      // DEL
	f.Add("https://x\xff")                       // byte UTF-8 inválido
	f.Add("")
	f.Add(":")
	f.Fuzz(func(t *testing.T, raw string) {
		ok := URIAllowed(raw)
		if ok != URIAllowed(raw) {
			t.Fatalf("URIAllowed não é determinístico para %q", raw)
		}
		if ok {
			if !utf8.ValidString(raw) {
				t.Fatalf("aceitou byte UTF-8 inválido: %q", raw)
			}
			for i := 0; i < len(raw); i++ {
				c := raw[i]
				if c <= 0x20 || c == 0x7F {
					t.Fatalf("aceitou espaço ou controle no byte %d de %q", i, raw)
				}
			}
			scheme, _, found := splitScheme(raw)
			if !found {
				t.Fatalf("aceitou URI sem esquema válido: %q", raw)
			}
			switch strings.ToLower(scheme) {
			case "mailto", "http", "https":
			default:
				t.Fatalf("aceitou esquema fora da allowlist %q em %q", scheme, raw)
			}
		}
		// Exibição: nenhum caractere perigoso cru, e a saída continua UTF-8 válido.
		d := DisplayURL(raw)
		if !utf8.ValidString(d) {
			t.Fatalf("DisplayURL devolveu UTF-8 inválido para %q: %q", raw, d)
		}
		for _, r := range d {
			if r < 0x20 || r == 0x7F || (r >= 0x80 && r <= 0x9F) || isBidiControl(r) || unicode.Is(unicode.Cf, r) {
				t.Fatalf("DisplayURL deixou caractere perigoso U+%04X cru: entrada %q saída %q", r, raw, d)
			}
		}
	})
}

// FuzzSanitize prova o contrato de texto que vai para o painel e o clipboard: sem controle, sem
// bidi, SingleLine sem quebra nem tab, UTF-8 válido e idempotência. WHY idempotência: o texto
// passa por Sanitize mais de uma vez no caminho (leitura, cópia); se a segunda passada mudasse
// algo, o mesmo texto sairia diferente conforme o caminho.
func FuzzSanitize(f *testing.F) {
	f.Add("linha um\nlinha dois", true)
	f.Add("a\r\nb", false)
	f.Add("a\tb\x1b[31mx", false)
	f.Add("abc\xe2\x80\xaetxt.exe", false) // U+202E
	f.Add("  \n\t  ", false)
	f.Add("x\x00y\x7fz\xc2\x85", true)
	f.Add("\xff\xfe", true) // bytes inválidos
	f.Add("", false)
	f.Fuzz(func(t *testing.T, s string, multi bool) {
		mode := SingleLine
		if multi {
			mode = MultiLine
		}
		out := Sanitize(s, mode)
		if !utf8.ValidString(out) {
			t.Fatalf("Sanitize(%q) devolveu UTF-8 inválido: %q", s, out)
		}
		for _, r := range out {
			if (r < 0x20 && r != '\n' && r != '\t') || r == 0x7F || (r >= 0x80 && r <= 0x9F) || isBidiControl(r) {
				t.Fatalf("Sanitize(%q) deixou controle U+%04X: %q", s, r, out)
			}
			if mode == SingleLine && (r == '\n' || r == '\t') {
				t.Fatalf("SingleLine(%q) deixou quebra ou tab: %q", s, out)
			}
		}
		if mode == SingleLine && out != strings.Trim(out, " ") {
			t.Fatalf("SingleLine(%q) não tirou espaço das pontas: %q", s, out)
		}
		if again := Sanitize(out, mode); again != out {
			t.Fatalf("Sanitize não é idempotente: %q -> %q -> %q", s, out, again)
		}
		// TextoParaCopiar tem de ser a mesma limpeza: o clipboard não pode receber outro texto.
		if texto, ok := TextoParaCopiar(s); ok {
			if texto != Sanitize(s, MultiLine) || strings.TrimSpace(texto) == "" {
				t.Fatalf("TextoParaCopiar(%q) = %q, divergiu do Sanitize MultiLine ou é só espaço", s, texto)
			}
		} else if strings.TrimSpace(Sanitize(s, MultiLine)) != "" {
			t.Fatalf("TextoParaCopiar(%q) recusou texto visível", s)
		}
	})
}

// FuzzParseQuads prova a borda da CLI e da anotação: sem NaN, sem Inf, dentro do MediaBox, em
// múltiplo de 8 e no teto de quads. WHY: o quad vem de flag de linha de comando; um valor
// não finito que passasse virava anotação com coordenada inválida gravada no PDF.
func FuzzParseQuads(f *testing.F) {
	f.Add(fuzzCodifica(10, 10, 50, 10, 10, 20, 50, 20), 0.0, 0.0, 200.0, 300.0)
	f.Add(fuzzCodifica(10, 10, 50, 10), 0.0, 0.0, 200.0, 300.0)                         // contagem errada
	f.Add(fuzzCodifica(math.NaN(), 10, 50, 10, 10, 20, 50, 20), 0.0, 0.0, 200.0, 300.0) // NaN
	f.Add(fuzzCodifica(math.Inf(1), 10, 50, 10, 10, 20, 50, 20), 0.0, 0.0, 200.0, 300.0)
	f.Add(fuzzCodifica(math.Inf(1), 10, 50, 10, 10, 20, 50, 20), 0.0, 0.0, math.Inf(1), math.Inf(1)) // MediaBox infinito: Contains aceitaria
	f.Add(fuzzCodifica(10, 10, 50, 10, 10, 20, 50, 20), 200.0, 300.0, 0.0, 0.0)                      // MediaBox invertido
	f.Add(fuzzCodifica(201, 10, 50, 10, 10, 20, 50, 20), 0.0, 0.0, 200.0, 300.0)                     // fora da caixa
	f.Add([]byte{}, 0.0, 0.0, 200.0, 300.0)
	f.Add([]byte{1, 2, 3}, 0.0, 0.0, 200.0, 300.0) // bytes que não fecham float
	f.Fuzz(func(t *testing.T, raw []byte, x0, y0, x1, y1 float64) {
		if len(raw)%8 != 0 {
			raw = raw[:len(raw)-len(raw)%8]
		}
		vals := make([]float64, len(raw)/8)
		for i := range vals {
			vals[i] = math.Float64frombits(binary.LittleEndian.Uint64(raw[i*8:]))
		}
		media := Rect{X0: x0, Y0: y0, X1: x1, Y1: y1}
		qs, err := ParseQuads(vals, media)
		if err != nil {
			if qs != nil {
				t.Fatalf("erro %v devolveu quads não nulos", err)
			}
			return
		}
		if len(vals) == 0 || len(vals)%8 != 0 || len(qs)*8 != len(vals) || len(qs) > MaxQuads {
			t.Fatalf("aceitou contagem inválida: %d valores, %d quads", len(vals), len(qs))
		}
		box := media.Normalize()
		for i, q := range qs {
			for k := 0; k < 8; k += 2 {
				x, y := q[k], q[k+1]
				if !fuzzFinito(x, y) {
					t.Fatalf("aceitou coordenada não finita no quad %d: %v", i, q)
				}
				if !box.Contains(x, y) {
					t.Fatalf("aceitou ponto fora do MediaBox no quad %d: (%v,%v) caixa %+v", i, x, y, box)
				}
			}
		}
	})
}

// fuzzFinito diz se todos os valores são finitos. Mesmo papel do helper de edicao; fica aqui
// porque os pacotes de teste não compartilham código.
func fuzzFinito(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

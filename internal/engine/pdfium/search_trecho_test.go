package pdfium

import "testing"

// TestJanelaTrecho cobre o meio, o começo e o fim da página, e os índices estranhos que o PDFium
// pode devolver ao ler arquivo hostil (AC20.1, AC20.3). Negativo plantado: tirar o max(0, ...) do
// começo dá antesIni negativo no caso "começo" e reprova; tirar o min(total, ...) do fim reprova o
// caso "fim".
func TestJanelaTrecho(t *testing.T) {
	casos := []struct {
		nome                        string
		inicio, tamanho, total, ctx int
		quer                        janela
		ok                          bool
	}{
		{"meio", 100, 5, 300, 40, janela{60, 40, 105, 40}, true},
		{"começo", 10, 5, 300, 40, janela{0, 10, 15, 40}, true},
		{"página começa no termo", 0, 5, 300, 40, janela{0, 0, 5, 40}, true},
		{"fim", 280, 5, 300, 40, janela{240, 40, 285, 15}, true},
		{"página termina no termo", 295, 5, 300, 40, janela{255, 40, 300, 0}, true},
		{"índice negativo", -1, 5, 300, 40, janela{}, false},
		{"tamanho zero", 10, 0, 300, 40, janela{}, false},
		{"passa do fim", 298, 5, 300, 40, janela{}, false},
		{"página vazia", 0, 1, 0, 40, janela{}, false},
	}
	for _, c := range casos {
		got, ok := janelaTrecho(c.inicio, c.tamanho, c.total, c.ctx)
		if ok != c.ok || got != c.quer {
			t.Errorf("%s: janelaTrecho(%d, %d, %d, %d) = %+v, %v; quer %+v, %v",
				c.nome, c.inicio, c.tamanho, c.total, c.ctx, got, ok, c.quer, c.ok)
		}
	}
}

// TestSaneiaComBordas prova que o espaço das pontas volta como um espaço só, e que controle e bidi
// continuam fora (AC20.2). Negativo plantado: usar Sanitize puro perde o espaço e reprova o
// primeiro caso.
func TestSaneiaComBordas(t *testing.T) {
	casos := []struct{ raw, quer string }{
		{" na pagina 2", " na pagina 2"},
		{"termo-conhecido ", "termo-conhecido "},
		{"\r\nlinha nova", " linha nova"},
		{"a\u202Eb ", "ab "},
		{"   ", " "},
		{"", ""},
		{"meio", "meio"},
	}
	for _, c := range casos {
		if got := saneiaComBordas(c.raw); got != c.quer {
			t.Errorf("saneiaComBordas(%q) = %q, quer %q", c.raw, got, c.quer)
		}
	}
}

// TestHifenVisivel: o U+FFFE do hífen de fim de linha vira "-" no trecho (AC26.1), sem passar pelo
// motor. Negativo plantado: devolver o texto sem troca reprova.
func TestHifenVisivel(t *testing.T) {
	in := "proto" + string(rune(0xFFFE)) + "tipo"
	if got := hifenVisivel(in); got != "proto-tipo" {
		t.Fatalf("hifenVisivel(%q) = %q; quer \"proto-tipo\"", in, got)
	}
}

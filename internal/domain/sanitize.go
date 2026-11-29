package domain

import (
	"strings"
)

// SanitizeMode escolhe a forma da saída. Começa em 1 pelo mesmo motivo de AnnotType:
// o zero value não pode parecer um modo válido por engano.
type SanitizeMode int

const (
	// SingleLine cabe numa linha só: título de bookmark e trecho do painel. Quebra e
	// tab viram espaço, senão o texto quebraria o layout da lista.
	SingleLine SanitizeMode = iota + 1
	// MultiLine mantém quebra e tab, porque o clipboard precisa do texto como o PDF
	// o tinha, com as linhas separadas.
	MultiLine
)

// Sanitize tira o que não pode chegar ao usuário: C0, DEL, C1 e controle bidi. O
// controle do terminal (ESC) é o caso típico: um título com "\x1b" reescreve a tela
// do terminal quando a CLI imprime. Não interpretamos ANSI; só removemos o controle,
// e o texto que sobra da sequência fica como texto.
//
// Um modo que não seja SingleLine usa o ramo MultiLine.
func Sanitize(s string, mode SanitizeMode) string {
	// []rune troca cada byte UTF-8 inválido por U+FFFD, um por byte, do mesmo jeito que
	// range. Converter antes deixa o laço olhar para rune e não para byte.
	rs := []rune(s)
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == '\r' || r == '\n':
			// CRLF é uma quebra só. Sem pular o '\n' seguinte, SingleLine daria dois
			// espaços para um único fim de linha do Windows.
			if r == '\r' && i+1 < len(rs) && rs[i+1] == '\n' {
				i++
			}
			writeSeparator(&b, mode, '\n')
		case r == '\t':
			writeSeparator(&b, mode, '\t')
		case r < 0x20, r == 0x7F, r >= 0x80 && r <= 0x9F, isBidiControl(r):
			// Descartado. Remover em vez de substituir: um espaço no lugar de um controle
			// inventaria separação que não existe no texto original.
		default:
			b.WriteRune(r)
		}
	}
	if mode == SingleLine {
		// Trim só em SingleLine: no clipboard o espaço da ponta é texto que o usuário
		// selecionou, e apagá-lo mudaria o que ele copiou.
		return strings.Trim(b.String(), " ")
	}
	return b.String()
}

// writeSeparator escreve a quebra ou o tab já convertidos para o modo. Em SingleLine
// cada sequência vira um espaço, para que duas quebras não virem dois blocos de texto.
// HOW: se o último byte escrito já é espaço, não escreve outro. b.String() não copia o
// buffer (o Builder devolve a string sobre a mesma memória), então olhar o fim é barato.
// Espaços que já estavam no texto original ficam; só os separadores se fundem.
func writeSeparator(b *strings.Builder, mode SanitizeMode, sep rune) {
	if mode == SingleLine {
		if s := b.String(); len(s) > 0 && s[len(s)-1] == ' ' {
			return
		}
		b.WriteByte(' ')
		return
	}
	b.WriteRune(sep)
}

// isBidiControl marca os controles bidirecionais. Eles invertem a ordem visual do texto
// e permitem mascarar conteúdo: "abc" + U+202E + "txt.exe" aparece como "abcexe.txt". É o
// ataque conhecido como Trojan Source. Fica aqui e não em uri.go porque a exibição de
// URL também precisa dela; duas listas divergiriam sem que nenhum teste reclamasse.
func isBidiControl(r rune) bool {
	switch {
	case r == 0x061C, r == 0x200E, r == 0x200F:
		return true
	case r >= 0x202A && r <= 0x202E:
		return true
	case r >= 0x2066 && r <= 0x2069:
		return true
	}
	return false
}

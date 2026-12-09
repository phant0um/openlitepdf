package domain

import (
	"strings"
)

// Este arquivo é a fronteira de escape do texto extraído do PDF (constituição §3: entrada não
// confiável). Cada função cobre um contexto de saída: linha de blockquote, alvo de wikilink e
// valor YAML. Nenhuma faz I/O; o depguard do domínio exige isso.

// marcasInline são os caracteres que o CommonMark e o Obsidian leem como marcação quando
// aparecem no meio da linha. HOW: escapamos todos com barra invertida em vez de tentar decidir
// quais são perigosos no contexto. A escape é válida em qualquer posição e não depende de o
// parser ter "aberto" algo antes; a decisão fica do nosso lado, não do parser.
// Por que cada um:
//
//	barra   é a própria escape: sem escapá-la, o "\*" do PDF viraria escape do leitor
//	`       código inline, e cerca de código no início de linha
//	* _     ênfase e negrito
//	[ ]     link, imagem e wikilink [[...]]; ] fecha o que o texto abriu
//	< >     HTML e autolink
//	|       alias do wikilink e coluna de tabela
//	#       cabeçalho no início de linha e tag do Obsidian (#tag) no meio
//	!       imagem, quando seguido de [
//	~       tachado do GFM e do Obsidian
//	&       entidade HTML (&lt;) que renderizaria texto escondido
//	$       matemática do Obsidian; $$ engole linhas
//	=       destaque do Obsidian (==texto==)
//	%       comentário do Obsidian (%%texto%%)
//	^       referência de bloco do Obsidian (^id)
const marcasInline = "\\`*_[]<>|#!~&$=%^"

// EscapaMarkdown deixa o texto seguro dentro de uma linha de blockquote e dentro de uma célula
// do Obsidian. O chamador põe "> " no começo de cada linha, então a quebra precisa existir: sem
// ela a citação teria uma linha só. Por isso MultiLine e não SingleLine.
// Ordem: primeiro normaliza os separadores, depois Sanitize tira controle e bidi, e só então
// escapa. Inverter a ordem deixaria um controle escondido entrar na conta do escape.
func EscapaMarkdown(s string) string {
	limpo := Sanitize(normalizaQuebras(s), MultiLine)
	linhas := strings.Split(limpo, "\n")
	for i, ln := range linhas {
		// HOW: o recuo sai antes de escapar. Com "> " na frente, quatro espaços viram bloco de
		// código. Recuo não carrega sentido numa citação, então não custa nada tirá-lo.
		linhas[i] = escapaBlocoEInline(strings.TrimLeft(ln, " \t"))
	}
	return strings.Join(linhas, "\n")
}

// normalizaQuebras troca U+0085 (NEL) por "\n" antes de Sanitize. WHY: Sanitize da v0.1 trata
// C1 como lixo e a apaga; apagada, "a" e "b" coladas virariam "ab", uma palavra que não existe
// no PDF. Mudar Sanitize mexeria no título do bookmark e no painel, que têm teste da v0.1; por
// isso a conversão fica aqui, só no caminho da citação.
func normalizaQuebras(s string) string {
	return strings.ReplaceAll(s, "\u0085", "\n")
}

func escapaBlocoEInline(ln string) string {
	return escapaInicioDeBloco(escapaAutolink(escapaInline(ln)))
}

// escapaAutolink quebra o gatilho de link automático (scheme:// e www.) e o de campo Dataview
// (key:: valor). HOW: barra antes do ":" ou do "." é escape válido do CommonMark; o texto lido
// fica igual e o parser deixa de reconhecer a URL.
// WHY não é marcasInline: o escape geral deixaria "https\://" em todo ":" e "." do texto comum;
// aqui só entra a sequência que dispara o link.
func escapaAutolink(ln string) string {
	ln = strings.ReplaceAll(ln, "://", `\://`)
	ln = strings.ReplaceAll(ln, "www.", `www\.`)
	return escapaDoisPontos(ln)
}

// escapaDoisPontos escapa cada ":" que vem logo depois de outro ":".
// WHY o segundo e não o primeiro: "\::" ainda contém "::" cru, e é isso que o Dataview lê como
// separador de campo. ":\:" quebra a sequência; ":::" vira ":\:\:".
func escapaDoisPontos(ln string) string {
	var b strings.Builder
	b.Grow(len(ln) + 4)
	for i := 0; i < len(ln); i++ {
		// HOW: ":" é ASCII, então olhar byte a byte não corta caractere UTF-8 no meio.
		if ln[i] == ':' && i > 0 && ln[i-1] == ':' {
			b.WriteByte('\\')
		}
		b.WriteByte(ln[i])
	}
	return b.String()
}

// escapaInline põe barra antes de cada marca do conjunto marcasInline. Só ASCII entra no
// conjunto, então o acento e o travessão do PDF passam intactos.
func escapaInline(ln string) string {
	var b strings.Builder
	b.Grow(len(ln))
	for _, r := range ln {
		if r < 0x80 && strings.ContainsRune(marcasInline, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// escapaInicioDeBloco trata só o começo da linha, porque é a única posição em que "-", "+" e
// "1." viram item de lista. "=" já saiu pelo marcasInline, então não entra aqui.
// WHY escapar o delimitador e não o número: "1\. item" renderiza "1. item", o número continua
// visível e a lista não nasce.
func escapaInicioDeBloco(ln string) string {
	if ln == "" {
		return ln
	}
	if ln[0] == '-' || ln[0] == '+' {
		return `\` + ln
	}
	n := 0
	for n < len(ln) && ln[n] >= '0' && ln[n] <= '9' {
		n++
	}
	if n > 0 && n < len(ln) && (ln[n] == '.' || ln[n] == ')') {
		return ln[:n] + `\` + ln[n:]
	}
	return ln
}

// hexMaiusc é a base dos escapes hexadecimais do YAML.
const hexMaiusc = "0123456789ABCDEF"

// marcasAlvo são os caracteres que fecham, desviam ou quebram [[ALVO#page=N|ROTULO]] e que o
// Obsidian não aceita em nome de arquivo linkável. HOW: não escapamos nada aqui. O Obsidian não
// decodifica %XX no alvo, então qualquer transformação apontaria para outro arquivo; a saída
// honesta é recusar e deixar o chamador cair no formato simples.
// Por que cada um: | separa o alias; # começa a âncora; [ ] abrem e fecham o link; ^ é
// referência de bloco; \ é escape de Markdown; quebras (\n e \r) separam linhas do link.
// As quebras Unicode (U+0085, U+2028, U+2029) e controles, bidi e invisíveis não estão aqui:
// Sanitize muda esses caracteres, e AlvoWikilink recusa qualquer texto que Sanitize altere.
const marcasAlvo = "|#[]^\\\n\r"

// AlvoWikilink devolve o nome de arquivo como alvo de [[ALVO#page=N|ROTULO]] quando o nome
// atravessa o link sem mudar. Recusa (ok=false, alvo vazio) se o nome tem marca de marcasAlvo
// ou se Sanitize(MultiLine) altera o texto. Quem chama cai no formato simples.
// WHY recusar e não escapar: o link nunca pode apontar para outro arquivo nem mentir sobre o
// nome. Um link que não resolve é pior caso aceitável; um link que aponta para o arquivo errado
// não é.
// % e os demais caracteres seguem literais, porque um nome real com % precisa continuar
// resolvendo.
func AlvoWikilink(s string) (string, bool) {
	if strings.ContainsAny(s, marcasAlvo) || Sanitize(s, MultiLine) != s {
		return "", false
	}
	return s, true
}

// marcasRotulo são as sequências que o Obsidian e o CommonMark leem como marcação quando caem
// dentro do rótulo do wikilink: código, comentário, destaque, math, HTML e tachado. HOW: par
// quando só o par tem sentido para o parser (%%, ==, ~~); caractere isolado quando qualquer
// ocorrência já abre algo ($, <, >, *, `).
// WHY recusar e não escapar: o rótulo é o nome que o leitor vê. Uma barra na frente mudaria o
// texto mostrado; cair no formato simples mostra o nome exato, sem marcação.
var marcasRotulo = []string{"`", "%%", "==", "$", "<", ">", "~~", "*"}

// RotuloWikilinkSeguro diz se o nome pode ir como rótulo de [[ALVO#page=N|ROTULO]] sem virar
// marcação. Recusa (false) se o nome contém alguma sequência de marcasRotulo.
// WHY _ e % isolados passam: _ só abre ênfase na borda de palavra, então meu_arquivo.pdf não
// vira itálico; % sozinho não é comentário do Obsidian, só %% é. Recusar esses nomes comuns
// degradaria o link sem proteger nada.
func RotuloWikilinkSeguro(s string) bool {
	for _, m := range marcasRotulo {
		if strings.Contains(s, m) {
			return false
		}
	}
	return true
}

// AspasYAML devolve o valor entre aspas duplas para uma linha "chave: VALOR". Aspas duplas
// garantem que ":" e "#" dentro do valor não mudem a leitura do YAML.
// WHY escapar e não tirar: um nome com quebra ou bidi aparece no frontmatter como \n ou
// \u202E escrito por extenso, legível no arquivo, em vez de sumir sem deixar rastro.
// Sanitize não é usado aqui de propósito, pelo mesmo motivo.
func AspasYAML(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case precisaEscapeYAML(r):
			escapeCodigoYAML(&b, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// precisaEscapeYAML marca o que não pode ficar cru dentro de aspas duplas: controles, quebras
// que o YAML lê como linha nova e os caracteres invisíveis ou bidi, que escondem o texto.
func precisaEscapeYAML(r rune) bool {
	switch {
	case r < 0x20, r == 0x7F, r >= 0x80 && r <= 0x9F:
		return true
	case r == 0x2028, r == 0x2029:
		return true
	case isBidiControl(r), isInvisivel(r):
		return true
	}
	return false
}

// escapeCodigoYAML escreve o escape numérico de YAML com o menor tamanho que cabe no código.
// HOW: \x vai até 0xFF, \u até 0xFFFF e \U para o resto; é o que a especificação define.
func escapeCodigoYAML(b *strings.Builder, r rune) {
	switch {
	case r <= 0xFF:
		b.WriteString(`\x`)
		escreveHex(b, r, 2)
	case r <= 0xFFFF:
		b.WriteString(`\u`)
		escreveHex(b, r, 4)
	default:
		b.WriteString(`\U`)
		escreveHex(b, r, 8)
	}
}

// escreveHex escreve r em hexadecimal maiúsculo com n dígitos. HOW: deslocamento de 4 bits por
// dígito, sem fmt; o domínio não precisa de formatação para isso.
func escreveHex(b *strings.Builder, r rune, n int) {
	for i := n - 1; i >= 0; i-- {
		b.WriteByte(hexMaiusc[(r>>(4*i))&0xF])
	}
}

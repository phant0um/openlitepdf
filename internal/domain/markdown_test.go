package domain

import (
	"strconv"
	"strings"
	"testing"
)

// casoHostil é uma entrada da tabela compartilhada pelas três funções. nunca lista o que não
// pode aparecer cru na saída. Cada verificador só confere os itens que estão no próprio universo
// de marcas: "!" é perigoso no blockquote e inofensivo no alvo do wikilink, então a mesma
// entrada serve às três funções sem reprovar saída correta.
type casoHostil struct {
	nome    string
	entrada string
	nunca   []string
}

var casosHostis = []casoHostil{
	{"texto comum sem marcação", "Trecho normal, sem marcação.", nil},
	{"CRLF", "a\r\nb", []string{"\r"}},
	{"CR sozinho", "a\rb", []string{"\r"}},
	{"U+2028", "a\u2028b", []string{"\u2028"}},
	{"U+2029", "a\u2029b", []string{"\u2029"}},
	{"U+0085 NEL", "a\u0085b", []string{"\u0085"}},
	{"ESC do terminal", "a\x1b[31mb", []string{"\x1b"}},
	{"NUL", "a\x00b", []string{"\x00"}},
	{"DEL", "a\x7fb", []string{"\x7f"}},
	{"bidi RLO (Trojan Source)", "abc\u202etxt.exe", []string{"\u202e"}},
	{"largura zero", "a\u200bb", []string{"\u200b"}},
	{"fecha wikilink", "x]]y", []string{"]]", "]"}},
	{"abre wikilink", "x[[y", []string{"[[", "["}},
	{"pipe de alias", "a|b", []string{"|"}},
	{"cabeçalho no início de linha", "x\n# título", []string{"\n#"}},
	{"tag do Obsidian", "veja #tag aqui", []string{"#"}},
	{"HTML", "<script>x</script>", []string{"<", ">"}},
	{"ênfase, negrito e código", "*n* _s_ `c`", []string{"*", "_", "`"}},
	{"link markdown", "[t](http://x)", []string{"["}},
	{"imagem", "![a](b)", []string{"!"}},
	{"callout do Obsidian", "[!note] x", []string{"["}},
	{"item de lista com -", "x\n- y", []string{"\n-"}},
	{"item de lista com +", "x\n+ y", []string{"\n+"}},
	{"lista numerada", "x\n1. y", []string{"\n1."}},
	{"cerca de código", "x\n```\ny", []string{"\n`"}},
	{"citação aninhada", "x\n> y", []string{"\n>"}},
	{"setext", "x\n===", []string{"\n="}},
	{"recuo de código", "x\n    y", []string{"\n "}},
	{"barra no fim", "x\\", []string{"\\"}},
	{"comentário do Obsidian", "%%oculto%%", []string{"%"}},
	{"aspas, dois-pontos e barra", `ok "x": y\z`, []string{"\"", "\\"}},
	{"nova linha dentro do nome", "a\nb.pdf", []string{"\n"}},
}

// universoMarkdown lista o que EscapaMarkdown precisa neutralizar. "\n" puro não está aqui de
// propósito: a quebra de linha é preservada, só o início de linha que vira bloco é perigoso.
var universoMarkdown = []string{
	"\\", "`", "*", "_", "[", "]", "<", ">", "|", "#", "!", "~", "&", "$", "=", "%", "^",
	"\n#", "\n-", "\n+", "\n=", "\n>", "\n`", "\n~", "\n1.", "\n1)", "\n ", "\n\t",
	"\r", "\u2028", "\u2029", "\u0085", "\x00", "\x1b", "\x7f", "\u009b", "\u202e", "\u200b",
}

// universoAlvo lista o que AlvoWikilink precisa recusar. Recusar é o único tratamento aqui; nada
// de escape. "*" e "_" não entram porque dentro do alvo não criam marcação, e o nome é literal.
var universoAlvo = []string{
	"|", "#", "[", "]", "^", "\\", "\n", "\r", "\u2028", "\u2029", "\u0085",
	"\x00", "\x1b", "\x7f", "\u009b", "\u202e", "\u200b",
}

// universoYAML lista o que AspasYAML precisa neutralizar no miolo entre as aspas. A forma
// (aspas nas pontas) é conferida à parte, em verificador.problemas.
var universoYAML = []string{
	"\"", "\\", "\n", "\r", "\u2028", "\u2029", "\u0085",
	"\x00", "\x1b", "\x7f", "\u009b", "\u202e", "\u200b",
}

// verificador é a asserção de EscapaMarkdown e AspasYAML. Reaproveitá-la no negativo plantado
// prova que ela reprova de verdade, e não só aprova o que as funções reais produzem.
type verificador struct {
	nome     string
	universo []string
	// tira remove os escapes da forma de saída antes da busca; nil quando a saída não tem escape
	// por barra.
	tira  func(string) string
	aspas bool // YAML: a saída precisa ter aspas nas pontas, e a busca roda no miolo
}

var (
	verMarkdown = verificador{nome: "EscapaMarkdown", universo: universoMarkdown, tira: tiraEscapesMarkdown}
	verYAML     = verificador{nome: "AspasYAML", universo: universoYAML, tira: tiraEscapesYAML, aspas: true}
)

// pontuacaoASCII é o conjunto que o CommonMark aceita depois de barra. Só esses pares são
// escape de verdade; barra seguida de letra é texto literal.
const pontuacaoASCII = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"

// tiraEscapesMarkdown remove o par barra + pontuação ASCII. HOW: se removêssemos qualquer
// barra com o caractere seguinte, a barra crua de "y\z" sumiria junto com o "z" e a identidade
// passaria sem ser reprovada. Barra crua tem de continuar visível para a busca a encontrar.
func tiraEscapesMarkdown(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && strings.IndexByte(pontuacaoASCII, s[i+1]) >= 0 {
			i++
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// tiraEscapesYAML remove só os escapes que AspasYAML produz pela especificação YAML: \" \\ \n
// \r \t e os numéricos de largura fixa, \xHH \uHHHH \UHHHHHHHH. Outra barra fica crua, porque
// dentro de aspas duplas ela não é escape válido e o YAML a rejeitaria.
func tiraEscapesYAML(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		n := 0
		switch s[i+1] {
		case '"', '\\', 'n', 'r', 't':
			i++
			continue
		case 'x':
			n = 2
		case 'u':
			n = 4
		case 'U':
			n = 8
		}
		if n > 0 && i+2+n <= len(s) && ehHex(s[i+2:i+2+n]) {
			i += 1 + n
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func ehHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// problemas devolve o que apareceu cru na saída do verificador. HOW: conferimos a saída já
// escapada, não a entrada, porque o que importa é o que o Obsidian lê. A busca tira os escapes
// antes; senão o "*" escapado pareceria cru e nada passaria.
func (v verificador) problemas(saida string, nunca []string) []string {
	var achados []string
	alvo := saida
	if v.aspas {
		if len(saida) < 2 || saida[0] != '"' || saida[len(saida)-1] != '"' {
			return []string{"sem aspas duplas nas pontas"}
		}
		alvo = saida[1 : len(saida)-1]
	}
	if v.tira != nil {
		alvo = v.tira(alvo)
	}
	for _, t := range nunca {
		if contem(v.universo, t) && strings.Contains(alvo, t) {
			achados = append(achados, "cru: "+strconv.Quote(t))
		}
	}
	return achados
}

// problemasAlvo aplica a regra do alvo: se AlvoWikilink aceita o nome (ok=true), o nome aceito
// não pode conter marca do universoAlvo. Recusar (ok=false) é sempre seguro e não é problema.
func problemasAlvo(fn func(string) (string, bool), entrada string, nunca []string) []string {
	alvo, ok := fn(entrada)
	if !ok {
		return nil
	}
	var achados []string
	for _, t := range nunca {
		if contem(universoAlvo, t) && strings.Contains(alvo, t) {
			achados = append(achados, "aceito com marca: "+strconv.Quote(t))
		}
	}
	return achados
}

func contem(lista []string, item string) bool {
	for _, x := range lista {
		if x == item {
			return true
		}
	}
	return false
}

func temAlgum(universo, nunca []string) bool {
	for _, t := range nunca {
		if contem(universo, t) {
			return true
		}
	}
	return false
}

// TestTabelaHostilMarkdown aplica a tabela ao EscapaMarkdown. Falha aqui = texto do PDF virou
// marcação dentro da citação.
func TestTabelaHostilMarkdown(t *testing.T) {
	for _, c := range casosHostis {
		for _, p := range verMarkdown.problemas(EscapaMarkdown(c.entrada), c.nunca) {
			t.Errorf("%s: caso %q: %s", verMarkdown.nome, c.nome, p)
		}
	}
}

// TestTabelaHostilAlvoWikilink aplica a tabela ao AlvoWikilink. Falha = o nome foi aceito com
// marca que fecha ou desvia o link; recusar não reprova.
func TestTabelaHostilAlvoWikilink(t *testing.T) {
	for _, c := range casosHostis {
		for _, p := range problemasAlvo(AlvoWikilink, c.entrada, c.nunca) {
			t.Errorf("AlvoWikilink: caso %q: %s", c.nome, p)
		}
	}
}

// TestTabelaHostilAspasYAML aplica a tabela ao valor YAML. Falha = aspa ou controle cru
// quebraria o frontmatter.
func TestTabelaHostilAspasYAML(t *testing.T) {
	for _, c := range casosHostis {
		for _, p := range verYAML.problemas(AspasYAML(c.entrada), c.nunca) {
			t.Errorf("%s: caso %q: %s", verYAML.nome, c.nome, p)
		}
	}
}

// TestVerificadorReprovaFuncaoSemEscape é o negativo plantado. A identidade não escapa nada;
// cada verificador tem de reprovar os casos que contêm marca do seu universo e de aprovar os
// que não contêm. Sem isso, a tabela acima poderia estar verde de graça.
func TestVerificadorReprovaFuncaoSemEscape(t *testing.T) {
	identidade := func(s string) string { return s }
	for _, v := range []verificador{verMarkdown, verYAML} {
		for _, c := range casosHostis {
			esperaFalha := v.aspas || temAlgum(v.universo, c.nunca)
			achados := v.problemas(identidade(c.entrada), c.nunca)
			if esperaFalha && len(achados) == 0 {
				t.Errorf("%s: verificador cego à identidade no caso %q", v.nome, c.nome)
			}
			if !esperaFalha && len(achados) > 0 {
				t.Errorf("%s: verificador reprovou caso %q sem marca: %v", v.nome, c.nome, achados)
			}
		}
	}
}

// TestVerificadorReprovaAlvoSempreOK é o negativo plantado do alvo. Uma função que aceita tudo
// (ok=true sempre) tem de reprovar todo caso com marca do universoAlvo e passar os demais.
func TestVerificadorReprovaAlvoSempreOK(t *testing.T) {
	sempreOK := func(s string) (string, bool) { return s, true }
	for _, c := range casosHostis {
		esperaFalha := temAlgum(universoAlvo, c.nunca)
		achados := problemasAlvo(sempreOK, c.entrada, c.nunca)
		if esperaFalha && len(achados) == 0 {
			t.Errorf("AlvoWikilink: verificador cego a função sempre-ok no caso %q", c.nome)
		}
		if !esperaFalha && len(achados) > 0 {
			t.Errorf("AlvoWikilink: verificador reprovou caso %q sem marca: %v", c.nome, achados)
		}
	}
}

// esperadoExato fixa a saída byte a byte. A tabela hostil mostra que nada escapa; o exato
// mostra que a forma escolhida é a esperada, e pega mutante que troca uma forma por outra.
type esperadoExato struct {
	nome    string
	entrada string
	saida   string
}

func TestEscapaMarkdownExato(t *testing.T) {
	casos := []esperadoExato{
		{"negrito e itálico", "**a** _b_", `\*\*a\*\* \_b\_`},
		{"link", "[x](y)", `\[x\](y)`},
		{"barra simples", `a\b`, `a\\b`},
		{"lista com -", "- item", `\- item`},
		{"lista com +", "+ item", `\+ item`},
		{"lista numerada com ponto", "1. item", `1\. item`},
		{"lista numerada com parêntese", "1) item", `1\) item`},
		{"cabeçalho", "# h", `\# h`},
		{"setext", "=x", `\=x`},
		{"recuo vira texto", "    recuo", "recuo"},
		{"tab inicial sai", "\tx", "x"},
		{"NEL vira quebra", "a\u0085b", "a\nb"},
		{"CRLF vira uma quebra", "a\r\nb", "a\nb"},
		{"CR vira quebra", "a\rb", "a\nb"},
		{"U+2028 vira quebra", "a\u2028b", "a\nb"},
		{"bidi sai", "a\u202eb", "ab"},
		{"ESC sai", "a\x1bb", "ab"},
		{"linha em branco preservada", "x\n\ny", "x\n\ny"},
		{"tag", "#tag", `\#tag`},
		{"imagem", "![img](x)", `\!\[img\](x)`},
		{"HTML", "<b>", `\<b\>`},
		{"ampersand", "a & b", `a \& b`},
		{"percentual", "100%", `100\%`},
		{"cifrão", "$x$", `\$x\$`},
		{"acento intacto", "ação – ok", "ação – ok"},
	}
	for _, c := range casos {
		if got := EscapaMarkdown(c.entrada); got != c.saida {
			t.Errorf("%s: EscapaMarkdown(%q) = %q, quer %q", c.nome, c.entrada, got, c.saida)
		}
	}
}

// esperadoAlvo fixa o resultado de AlvoWikilink: nome aceito (ok e alvo) ou recusado.
type esperadoAlvo struct {
	nome    string
	entrada string
	alvo    string
	ok      bool
}

// TestAlvoWikilinkExato separa três grupos: nomes comuns passam sem mudar (inclusive % e
// acento); cada marca de marcasAlvo é recusada; quebras Unicode e controles são recusados
// porque Sanitize os mudaria.
func TestAlvoWikilinkExato(t *testing.T) {
	casos := []esperadoAlvo{
		{"nome comum", "relatorio.pdf", "relatorio.pdf", true},
		{"percentual passa literal", "a%b.pdf", "a%b.pdf", true},
		{"espaço e acento passam", "São Paulo ação.pdf", "São Paulo ação.pdf", true},
		{"hífen e ponto", "rel-2026.v2.pdf", "rel-2026.v2.pdf", true},
		{"pipe recusado", "a|b.pdf", "", false},
		{"hash recusado", "a#b.pdf", "", false},
		{"colchete abre recusado", "a[b.pdf", "", false},
		{"colchete fecha recusado", "a]b.pdf", "", false},
		{"fecha duplo recusado", "a]]b.pdf", "", false},
		{"abre duplo recusado", "a[[b.pdf", "", false},
		{"circunflexo recusado", "a^b", "", false},
		{"barra recusada", `a\b.pdf`, "", false},
		{"quebra \\n recusada", "a\nb.pdf", "", false},
		{"CR recusado", "a\rb.pdf", "", false},
		{"NEL recusado", "a\u0085b.pdf", "", false},
		{"U+2028 recusado", "a\u2028b.pdf", "", false},
		{"U+2029 recusado", "a\u2029b.pdf", "", false},
		{"bidi recusado", "abc\u202etxt.exe", "", false},
		{"ESC recusado", "a\x1bb.pdf", "", false},
		{"largura zero recusada", "a\u200bb.pdf", "", false},
	}
	for _, c := range casos {
		alvo, ok := AlvoWikilink(c.entrada)
		if ok != c.ok || alvo != c.alvo {
			t.Errorf("%s: AlvoWikilink(%q) = (%q, %v), quer (%q, %v)", c.nome, c.entrada, alvo, ok, c.alvo, c.ok)
		}
	}
}

// TestAlvoWikilinkRecusaCadaMarca confere a lista uma a uma: a marca no meio do nome tem de
// derrubar o alvo. Se alguém tirar uma marca da lista, este teste reprova a marca retirada.
func TestAlvoWikilinkRecusaCadaMarca(t *testing.T) {
	marcas := []string{"|", "#", "[", "]", "^", "\\", "\n", "\r", "\u0085", "\u2028", "\u2029"}
	for _, m := range marcas {
		if _, ok := AlvoWikilink("a" + m + "b.pdf"); ok {
			t.Errorf("AlvoWikilink aceitou a marca %q no meio do nome", m)
		}
	}
}

func TestAspasYAMLExato(t *testing.T) {
	casos := []esperadoExato{
		{"vazio", "", `""`},
		{"aspa escapada", `a"b`, `"a\"b"`},
		{"barra escapada", `a\b`, `"a\\b"`},
		{"dois-pontos fica", "source: x", `"source: x"`},
		{"quebra", "a\nb", `"a\nb"`},
		{"CR e tab", "a\r\tb", `"a\r\tb"`},
		{"NEL", "a\u0085b", `"a\x85b"`},
		{"ESC", "a\x1bb", `"a\x1Bb"`},
		{"U+2028", "a\u2028b", `"a\u2028b"`},
		{"bidi", "a\u202eb", `"a\u202Eb"`},
		{"acento intacto", "ação", `"ação"`},
		{"nome hostil com aspa, dois-pontos e quebra", "x\"y: z\nw", `"x\"y: z\nw"`},
	}
	for _, c := range casos {
		if got := AspasYAML(c.entrada); got != c.saida {
			t.Errorf("%s: AspasYAML(%q) = %q, quer %q", c.nome, c.entrada, got, c.saida)
		}
	}
}

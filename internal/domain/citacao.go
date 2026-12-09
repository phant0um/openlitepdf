package domain

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Este arquivo monta a citação que o usuário copia do PDF (US10). Só monta texto: não lê
// arquivo, não escreve no clipboard e não avisa ninguém, porque o depguard do domínio proíbe
// I/O. Quem chama é que decide o que fazer com o formato devolvido.
// Trecho, nota e nome de arquivo são entrada não confiável (constituição §3). Todo pedaço que
// sai daqui passa por EscapaMarkdown; o alvo do wikilink passa por AlvoWikilink.

// limiteTrechoRunas é o teto do trecho copiado (AC10.4). HOW: conta runas, não bytes; um trecho
// cheio de "é" de 2 bytes não deve cortar na metade do caminho contado em bytes.
// WHY teto: o trecho de um PDF pode ter megabytes e a citação precisa caber numa leitura.
const limiteTrechoRunas = 4096

// Formato escolhe a forma da referência no fim da citação.
type Formato int

const (
	// FormatoSimples escreve o nome do arquivo como texto. Serve em qualquer lugar, inclusive
	// fora do vault. Começa em 1 para que o zero value não pareça um formato escolhido.
	FormatoSimples Formato = iota + 1
	// FormatoObsidian escreve [[ALVO#page=N|ROTULO]], que o Obsidian abre no PDF na página.
	FormatoObsidian
)

// Citacao é a entrada da função pura. Pagina é a página do usuário, 1-based.
type Citacao struct {
	// Trecho é o texto sob os quads, já na ordem de leitura.
	Trecho string
	// Arquivo é o nome do PDF com extensão, ex. "basic.pdf".
	Arquivo string
	// Pagina é 1-based (AC10.1). Quem chama converte o índice interno antes.
	Pagina int
	// Nota é o comentário da Anotação. Vazio ou só espaço = sem linha de nota (AC10.5).
	Nota string
	// Formato pede a referência; Obsidian pode cair em simples, ver FormataCitacao.
	Formato Formato
	// Alvo é o caminho relativo ao vault com "/" (AC10.2). Só é lido no FormatoObsidian.
	Alvo string
}

// FormataCitacao devolve o bloco de citação e o formato que de fato saiu. O segundo valor
// importa: quando o alvo é recusado, a saída cai no simples, e a UI e a CLI precisam saber para
// avisar (AC10.2).
// HOW: cada linha do corpo leva "> " na frente, inclusive a segunda em diante. WHY: sem o
// prefixo em toda linha, o Markdown encerra o blockquote na primeira quebra e o resto do trecho
// vira parágrafo solto, fora da citação.
func FormataCitacao(c Citacao) (string, Formato) {
	corpo, cortado := cortaRunas(c.Trecho, limiteTrechoRunas)
	texto := EscapaMarkdown(corpo)
	if cortado {
		// As reticências vão depois do escape: "…" não é marca Markdown, e escapá-la seria
		// mostrar uma barra na frente do corte.
		texto += "…"
	}

	linhas := prefixaLinhas(strings.Split(texto, "\n"))
	linhas = append(linhas, ">")

	if strings.TrimSpace(c.Nota) != "" {
		// HOW: "Nota: " entra só na primeira linha; as seguintes seguem sem rótulo. WHY: uma
		// nota de várias linhas continua a mesma frase, e o rótulo repetido confundiria a leitura.
		nota := strings.Split(EscapaMarkdown(c.Nota), "\n")
		nota[0] = "Nota: " + nota[0]
		linhas = append(linhas, prefixaLinhas(nota)...)
	}

	ref, usado := referencia(c)
	linhas = append(linhas, "> "+ref)
	return strings.Join(linhas, "\n"), usado
}

// referencia escolhe o Obsidian quando o alvo passa e cai no simples caso contrário. Devolve o
// formato que saiu, para o chamador não ter que adivinhar.
func referencia(c Citacao) (string, Formato) {
	if c.Formato == FormatoObsidian {
		if ref, ok := referenciaObsidian(c); ok {
			return ref, FormatoObsidian
		}
	}
	return "— " + EscapaMarkdown(c.Arquivo) + ", p. " + strconv.Itoa(c.Pagina), FormatoSimples
}

// referenciaObsidian monta [[ALVO#page=N|ROTULO]]. Recusa se o alvo ou o rótulo não atravessam
// o link sem mudar.
// HOW: testa o alvo e o rótulo com AlvoWikilink. WHY o rótulo também: ele é o nome do arquivo
// sem ".pdf", e um "]" ou "|" nele fecharia o link antes da hora mesmo com o alvo limpo.
func referenciaObsidian(c Citacao) (string, bool) {
	alvo, ok := alvoValido(c.Alvo)
	if !ok {
		return "", false
	}
	rotulo, ok := alvoValido(semExtPDF(c.Arquivo))
	if !ok {
		return "", false
	}
	return "— [[" + alvo + "#page=" + strconv.Itoa(c.Pagina) + "|" + rotulo + ", p. " +
		strconv.Itoa(c.Pagina) + "]]", true
}

// alvoValido recusa o vazio explicitamente. HOW: AlvoWikilink("") devolve ok=true, mas um link
// sem alvo vira [[#page=N|...]], que o Obsidian lê como âncora da própria nota.
func alvoValido(s string) (string, bool) {
	if s == "" {
		return "", false
	}
	return AlvoWikilink(s)
}

// semExtPDF tira ".pdf" sem diferenciar maiúscula. WHY no rótulo: o Obsidian mostra "basic, p. 3"
// e não "basic.pdf, p. 3"; o alvo continua com a extensão, que é o caminho real do arquivo.
func semExtPDF(nome string) string {
	if len(nome) >= 4 && strings.EqualFold(nome[len(nome)-4:], ".pdf") {
		return nome[:len(nome)-4]
	}
	return nome
}

// cortaRunas corta s em n runas e diz se cortou. HOW: anda pelos inícios de runa com range e
// para na (n+1)-ésima; o corte cai sempre numa fronteira de caractere, nunca no meio de um
// byte UTF-8.
func cortaRunas(s string, n int) (string, bool) {
	if utf8.RuneCountInString(s) <= n {
		return s, false
	}
	i := 0
	for pos := range s {
		if i == n {
			return s[:pos], true
		}
		i++
	}
	return s, false
}

// prefixaLinhas põe "> " em cada linha. Linha vazia também leva o prefixo, para o blockquote
// continuar e não se partir no meio do trecho.
func prefixaLinhas(linhas []string) []string {
	out := make([]string, len(linhas))
	for i, ln := range linhas {
		out[i] = "> " + ln
	}
	return out
}

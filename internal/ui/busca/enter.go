package busca

import "strings"

// Acao é o que o Enter do campo de busca faz. Zero value é Buscar, para que um valor esquecido
// refaça a busca em vez de pular ocorrência por engano.
type Acao int

const (
	Buscar   Acao = iota // termo novo: refaz a busca e volta à primeira ocorrência
	Proxima              // mesmo termo, Enter: próxima ocorrência
	Anterior             // mesmo termo, Shift+Enter: ocorrência anterior
)

// DecideEnter diz o que o Enter faz (AC15.2). WHY pura: a regra decide entre refazer a busca e
// navegar, e errar isso é exatamente o bug (a) da T402, que voltava à primeira ocorrência a cada
// Enter. Comparar os termos com TrimSpace espelha o que buscaDoCampo grava, então um espaço
// sobrando no campo não conta como termo novo.
func DecideEnter(termoAtual, termoDoCampo string, shift bool) Acao {
	if strings.TrimSpace(termoDoCampo) != strings.TrimSpace(termoAtual) {
		return Buscar
	}
	if shift {
		return Anterior
	}
	return Proxima
}

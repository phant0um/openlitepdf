package domain

import "strings"

// TextoParaCopiar prepara o texto de uma Seleção para o clipboard (AC9.8b). Devolve o texto
// sanitizado e true quando sobra algo que o usuário consegue colar; devolve "" e false quando
// não sobra nada visível (página escaneada, área sem texto, só controle).
//
// HOW: usa MultiLine e não SingleLine, porque o clipboard tem de receber o texto como o PDF o
// tinha, com as quebras de linha entre as linhas. Achatar em uma linha colaria "primeira linha
// segunda linha" e perderia a separação que o PDF tem.
// WHY TrimSpace só para decidir e não para devolver: a ponta com espaço faz parte do que o
// usuário selecionou, como em Sanitize; o que não pode é o clipboard receber só espaço, que o
// usuário leria como "copiou alguma coisa".
func TextoParaCopiar(s string) (string, bool) {
	limpo := Sanitize(s, MultiLine)
	if strings.TrimSpace(limpo) == "" {
		return "", false
	}
	return limpo, true
}

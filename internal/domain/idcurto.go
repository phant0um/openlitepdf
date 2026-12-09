package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Este arquivo dá à Anotação um ID curto de 8 hex, para a pessoa copiar do export e colar no
// `cite --annot` (AC11.8, AC10.5). A chave canônica é longa demais para digitar; o ID é o que sobra.

// IDCurto devolve os 8 primeiros hex do SHA-256 da chave canônica (PanelRow.Key), minúsculos.
//
// WHY 8 e não 32 como o DedupKey: o ID é para digitar à mão, não para unicidade. Com 8 hex
// (32 bits) a colisão é rara num PDF comum, e quando acontece o cite recusa com exit 2 em vez de
// escolher uma Anotação no escuro (ver CasaAnotacoes).
// WHY SHA-256 da chave e não um contador: o ID tem de ser o mesmo em toda exportação do mesmo
// PDF, senão o ID que a pessoa copiou ontem não acharia nada hoje.
func IDCurto(chave string) string {
	sum := sha256.Sum256([]byte(chave))
	return hex.EncodeToString(sum[:])[:8]
}

// CasaAnotacoes devolve as linhas que o argumento do `cite --annot` identifica. O chamador decide:
// zero linhas é "não achei" (exit 2), mais de uma é ambiguidade (exit 2 com mensagem própria).
//
// HOW: um argumento de exatamente 8 hex é tentativa de ID curto e casa pelo id(Key). Qualquer outra
// coisa é chave canônica e casa por igualdade. A chave canônica sempre tem '|' e nunca tem 8 hex
// puros, então as duas formas não se confundem.
// id entra como parâmetro: o teste injeta uma função que colide para provar a ambiguidade, já que
// achar duas chaves reais com o mesmo prefixo não é prático.
func CasaAnotacoes(linhas []PanelRow, arg string, id func(string) string) []PanelRow {
	var achadas []PanelRow
	if ehIDCurto(arg) {
		want := strings.ToLower(arg)
		for _, r := range linhas {
			if id(r.Key) == want {
				achadas = append(achadas, r)
			}
		}
		return achadas
	}
	for _, r := range linhas {
		if r.Key == arg {
			achadas = append(achadas, r)
		}
	}
	return achadas
}

// ehIDCurto diz se o argumento tem cara de ID curto: exatamente 8 caracteres hex, sem olhar caixa.
// WHY 8 exatos e não "até 8": um prefixo curto seria chave canônica truncada e casaria por engano.
func ehIDCurto(s string) bool {
	if len(s) != 8 {
		return false
	}
	// WHY uma lista e não faixas de byte: a comparação por faixa vira expressão booleana difícil de
	// ler de relance (e o lint pede De Morgan); uma lista de dígitos diz o que aceita, sem conta.
	for i := 0; i < len(s); i++ {
		if !strings.ContainsRune(digitosHex, rune(s[i])) {
			return false
		}
	}
	return true
}

// digitosHex são os caracteres aceitos num ID curto, nas duas caixas.
const digitosHex = "0123456789abcdefABCDEF"

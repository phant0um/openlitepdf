package cli

import (
	"encoding/json"
	"errors"
	"io"

	"openlitepdf/internal/domain"
)

// writeText é o único caminho de texto para o terminal. Passa tudo por domain.Sanitize
// em modo MultiLine: remove C0, C1 e bidi, e mantém quebra de linha, porque o uso e as
// mensagens multilinha precisam dela. Falha de escrita é ignorada de propósito: sem
// canal para reportar, o exit code já diz o resultado.
func writeText(w io.Writer, s string) {
	_, _ = io.WriteString(w, domain.Sanitize(s, domain.MultiLine))
}

// toUserError traduz qualquer erro do comando para o que o usuário vê. Primeiro procura
// um UserError montado à mão (o comando sabe a causa); senão cai no catálogo, que
// reconhece os sentinelas por errors.Is, e erro desconhecido vira "internal".
func toUserError(err error) domain.UserError {
	var ue domain.UserError
	if errors.As(err, &ue) {
		return ue
	}
	return domain.Classify(err)
}

// exitOf converte o Exit do erro em exit code do processo. WHY o guarda para zero: um
// UserError montado sem Exit teria 0, e um erro não pode sair com sucesso.
func exitOf(ue domain.UserError) int {
	if ue.Exit == domain.ExitOK {
		return int(domain.ExitFail)
	}
	return int(ue.Exit)
}

// reportError escreve o erro e devolve o exit code. A spec (linha 28) manda erro para
// stderr, e --json só muda a forma: o JSON também vai para stderr, para que o stdout
// fique reservado ao resultado.
func reportError(env Env, err error) int {
	ue := toUserError(err)
	if env.JSON {
		writeErrorJSON(env.Stderr, ue)
	} else {
		writeText(env.Stderr, "erro: "+ue.Cause+"\n"+ue.Next+"\n")
	}
	return exitOf(ue)
}

// errorBody é o envelope do erro em JSON: {"error":{"code","message","hint"}}.
type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
}

// writeErrorJSON sanitiza a causa e o próximo passo antes do encoder. WHY: o encoder escapa
// C0, mas deixa C1 e bidi passarem como UTF-8 cru, e uma cópia do JSON no terminal os exibiria.
func writeErrorJSON(w io.Writer, ue domain.UserError) {
	body := errorBody{Error: errorDetail{
		Code:    ue.Code,
		Message: domain.Sanitize(ue.Cause, domain.MultiLine),
		Hint:    domain.Sanitize(ue.Next, domain.MultiLine),
	}}
	_ = json.NewEncoder(w).Encode(body)
}

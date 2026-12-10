// Package worker é o lado filho do save. Roda o próprio binário com o subcomando
// interno, lê o pedido do stdin e grava só no temporário que o pai abriu. É o único
// pacote que importa pdfcpu (depguard pdfcpu-so-no-worker), porque o parser de PDF é a
// superfície hostil e precisa ficar isolado do processo do usuário.
package worker

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"openlitepdf/internal/domain"
)

// Subcommand é o nome interno do worker. Não aparece no usage: o usuário não deve chamar
// isto. Chamado direto, sem o handshake, sai com exit 2 (AC7.4).
const Subcommand = "__worker"

// Outcome é o que o worker fez além de gravar bytes. Fica no pacote worker, e não no writer,
// porque é o worker que sabe se reescreveu o arquivo; o pdfcpu não sai daqui.
type Outcome struct {
	// Rewritten é true quando o temporário é o PDF inteiro reescrito, e não um incremento. O
	// store usa isto para pular a prova de prefixo, que não vale numa reescrita.
	Rewritten bool
	// Removidas é quantas entradas de /Annots a exclusão tirou (1, ou 2 com o Popup). Zero na
	// gravação. WHY no Outcome: o pai usa o número para o delta da conferência com o PDFium, que conta
	// o Popup como anotação; um -1 fixo reprovaria a exclusão de anotação com Popup.
	Removidas int
}

// response é a resposta JSON que o pai lê no stdout. O nonce volta sempre, para o pai
// conferir que a resposta é deste pedido e não de outro processo que escreveu no mesmo pipe.
type response struct {
	OK    bool   `json:"ok"`
	Nonce string `json:"nonce"`
	Error string `json:"error,omitempty"`
	// Code é o código estável do catálogo quando o erro é conhecido. Vazio para erro
	// desconhecido. WHY: sem ele o pai só vê texto, e todo erro do worker vira "internal".
	// O código não dá poder ao filho: o pai só o usa para escolher a mensagem de erro.
	Code string `json:"code,omitempty"`
	// Rewritten avisa o pai que o worker reescreveu o PDF. O pai confere se havia consentimento.
	Rewritten bool `json:"rewritten,omitempty"`
	// Removidas leva o Outcome.Removidas ao pai (ver Outcome).
	Removidas int `json:"removidas,omitempty"`
}

// Main roda o worker e devolve o exit code. Recebe os fds já abertos pelo chamador, para
// que o teste passe pipes e arquivos em memória sem processo filho.
//
// Exit codes: 2 para handshake ou fds inválidos (uso incorreto, nada foi tentado); 1 para
// pedido ou gravação falhos (erro de execução, o pai recebe o JSON com a causa); 0 para sucesso.
func Main(stdin io.Reader, stdout, stderr io.Writer, fd3, fd4, fd5 *os.File) int {
	if fd3 == nil || fd4 == nil || fd5 == nil {
		// Falha de escrita no stderr é ignorada: sem canal para reportar, o exit code 2 já diz tudo.
		_, _ = fmt.Fprintln(stderr, "worker: fds 3, 4 e 5 são obrigatórios")
		return 2
	}

	// O handshake vem antes de ler qualquer coisa do stdin. WHY: sem o nonce, quem chamou
	// não é o pai, e nenhum pedido deve ser processado.
	nonce, err := ReadNonce(fd3)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "worker: handshake inválido")
		return 2
	}

	req, err := DecodeRequest(stdin)
	var out Outcome
	if err == nil {
		out, err = despacha(fd4, fd5, req)
	}
	if err != nil {
		writeResponse(stdout, response{OK: false, Nonce: nonce, Error: err.Error(), Code: domain.CodeFor(err)})
		return 1
	}
	writeResponse(stdout, response{OK: true, Nonce: nonce, Rewritten: out.Rewritten, Removidas: out.Removidas})
	return 0
}

// writeResponse escreve o JSON numa linha. Falha de escrita é ignorada de propósito: sem
// canal para reportar, o pai acusa a falta de resposta pelo exit code e pelo nonce ausente.
func writeResponse(w io.Writer, r response) {
	_ = json.NewEncoder(w).Encode(r)
}

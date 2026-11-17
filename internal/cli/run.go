// Package cli é a porta de entrada headless do binário. Fica separado de
// main.go para que o teste chame Run com writers em memória, sem processo
// filho, e para que a UI futura reuse o mesmo despacho sem depender de os.Args.
package cli

import (
	"fmt"
	"io"
)

// Versão fixa no código e não por -ldflags: um ldflags esquecido no build
// deixaria o binário mentir sobre a própria versão, e aqui o valor cabe numa linha.
const version = "0.1.0-dev"

// Run despacha os argumentos e devolve o exit code. Não chama os.Exit: quem
// decide o processo é o main, o que mantém a função testável em memória.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}

	switch args[0] {
	case "--version":
		// Erro de escrita em stdout é ignorado de propósito: sem terminal
		// para reportar a falha, retornar erro só mudaria o exit code.
		_, _ = fmt.Fprintln(stdout, "openlitepdf "+version)
		return 0
	default:
		// Subcomando desconhecido é uso inválido (exit 2, ADR da CLI), não
		// erro de execução: o usuário digitou errado, nada foi tentado.
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	// Mesmo motivo do --version: falha de escrita não muda o exit code de uso inválido.
	_, _ = fmt.Fprintln(w, "uso: openlitepdf --version")
}

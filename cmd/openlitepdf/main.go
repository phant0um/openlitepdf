// Entry point do binário. Sem argumentos abre a janela; com argumentos repassa para
// internal/cli, para que toda lógica fique em pacote testável.
package main

import (
	"os"
	"strings"

	"openlitepdf/internal/cli"
	"openlitepdf/internal/ui"
)

func main() {
	// Primeiro de tudo: o limite de memória vale para janela, CLI e worker (AC1.4).
	cli.AplicaLimiteDeMemoria()
	if ehAbertura(os.Args[1:]) {
		os.Exit(ui.Main())
	}
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}

// ehAbertura diz se o app deve abrir a janela. WHY: o .app do macOS abre sem argumentos,
// mas o macOS antigo passa um único -psn_<id> ao abrir pelo Finder. Esse argumento não é
// comando da CLI, então conta como "sem argumentos"; a CLI headless sempre tem subcomando.
func ehAbertura(args []string) bool {
	if len(args) == 0 {
		return true
	}
	return len(args) == 1 && strings.HasPrefix(args[0], "-psn_")
}

// Entry point do binário. Só repassa args e exit code para internal/cli,
// para que toda lógica fique em pacote testável.
package main

import (
	"os"

	"openlitepdf/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}

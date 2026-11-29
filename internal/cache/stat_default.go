//go:build !integration

package cache

import (
	"io/fs"
	"os"
)

// lstat em produção é uma função fixa, não variável. Assim o binário de release não expõe
// um ponto de troca mutável que outro código poderia reatribuir para enfraquecer a checagem
// de dono. O teste de dono diferente usa a variante sob a tag integration.
func lstat(p string) (fs.FileInfo, error) {
	return os.Lstat(p)
}

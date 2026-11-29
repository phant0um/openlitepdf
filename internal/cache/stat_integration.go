//go:build integration

package cache

import (
	"io/fs"
	"os"
)

// lstat vira variável só sob a tag integration. O teste de dono diferente precisa simular
// um uid alheio sem chown, que exige root e não roda em CI comum. Em produção a função é
// fixa (stat_default.go), então o seam não existe no binário.
var lstat func(p string) (fs.FileInfo, error) = os.Lstat

//go:build integration

package cache

import "io/fs"

// SetLstatForTest troca o seam de lstat para o teste de dono alheio na CLI. WHY função e não
// atribuição: o pacote cli não enxerga a variável privada, e o restore devolvido impede que a
// troca vaze para outros testes. Sob a tag integration, o binário de release não tem isto.
func SetLstatForTest(f func(p string) (fs.FileInfo, error)) (restore func()) {
	antes := lstat
	lstat = f
	return func() { lstat = antes }
}

//go:build integration

package cache

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"openlitepdf/internal/domain"
)

// infoComDono cobre o FileInfo real e troca só o dono reportado em Sys(). Assim a checagem
// de uid roda com dados de um arquivo real, não com um FileInfo inventado do zero.
type infoComDono struct {
	fs.FileInfo
	uid uint32
}

func (i infoComDono) Sys() any {
	return &syscall.Stat_t{Uid: i.uid}
}

// Dono diferente (AC7.3) é recusado. O uid alheio é simulado pelo seam de lstat, sem chown,
// porque chown exige root. O Cleanup restaura o seam para não vazar para outros testes.
func TestEnsureRecusaDonoDiferente(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "OpenLitePDF", "wazero")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	antes := lstat
	t.Cleanup(func() { lstat = antes })
	alheio := uint32(os.Getuid()) + 1
	lstat = func(p string) (fs.FileInfo, error) {
		info, err := os.Lstat(p)
		if err != nil {
			return nil, err
		}
		return infoComDono{FileInfo: info, uid: alheio}, nil
	}

	err := Ensure(dir)
	if !errors.Is(err, domain.ErrCacheInsecure) {
		t.Fatalf("erro = %v, esperado ErrCacheInsecure para dono diferente", err)
	}
}

package store

import (
	"context"
	"errors"
	"os"
	"testing"
)

// TestSaveFalhaDoSyncDoDiretorioDevolveSHANovo fixa o F-05: o rename já publicou o arquivo, então
// uma falha do fsync do diretório tem que devolver o SHA novo junto do erro. Sem ele, o chamador
// guarda o SHA antigo e o save seguinte reprova com ErrDiskChanged mesmo sem mudança externa.
func TestSaveFalhaDoSyncDoDiretorioDevolveSHANovo(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	shaAbertura := svSHA(t, p)
	s := svSaver(t, root, &svWriter{cuida: svIncremento([]byte("A"))})

	antes := syncDirFn
	syncDirFn = func(string) error { return errors.New("falha injetada") }
	res, err := s.Save(context.Background(), p, shaAbertura, svReq)
	syncDirFn = antes

	if !errors.Is(err, ErrSyncDiretorio) {
		t.Fatalf("erro = %v, quer ErrSyncDiretorio", err)
	}
	if res.SHA256 != svSHA(t, p) || res.SHA256 == shaAbertura {
		t.Fatalf("Result.SHA256 = %q, quer o SHA novo do disco %q", res.SHA256, svSHA(t, p))
	}
	if res.Backup == "" {
		t.Fatal("Result sem Backup: o chamador perde a referência do original")
	}
	// O encadeamento é o que importa: com o SHA devolvido, o próximo save passa.
	s.Writer = &svWriter{cuida: svIncremento([]byte("B"))}
	if _, err := s.Save(context.Background(), p, res.SHA256, svReq); err != nil {
		t.Fatalf("save seguinte com o SHA devolvido recusado: %v", err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
}

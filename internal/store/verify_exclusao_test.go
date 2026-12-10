package store

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"openlitepdf/internal/engine"
	"openlitepdf/internal/worker"
)

// contaFake é um lister com n anotações na página; o PDFium real conta Popup como anotação, e aqui o
// número é o que o teste fixa.
type contaFake struct{ n int }

func (f contaFake) Annotations(int) ([]engine.AnnotInfo, error) {
	return make([]engine.AnnotInfo, f.n), nil
}
func (f contaFake) PageInfo(int) (engine.PageInfo, error) { return engine.PageInfo{}, nil }
func (f contaFake) PageCount() (int, error)               { return 1, nil }

// inspetorPorTamanho devolve nAntes para o arquivo de tamanho antes e nDepois para o de tamanho
// depois. Assim o verify lê contagens diferentes para o original e para o temporário.
func inspetorPorTamanho(antes, depois int64, nAntes, nDepois int) Inspector {
	return func(_ context.Context, r io.ReadSeeker) (AnnotLister, func() error, error) {
		tam, err := r.Seek(0, io.SeekEnd)
		if err != nil {
			return nil, nil, err
		}
		if _, err := r.Seek(0, io.SeekStart); err != nil {
			return nil, nil, err
		}
		if tam == antes {
			return contaFake{nAntes}, func() error { return nil }, nil
		}
		return contaFake{nDepois}, func() error { return nil }, nil
	}
}

// setupDelta cria o original (10 bytes) e o temporário (20 bytes) para o verify ler.
func setupDelta(t *testing.T) (*os.File, string) {
	t.Helper()
	dir := t.TempDir()
	orig := filepath.Join(dir, "orig.pdf")
	tmp := filepath.Join(dir, "tmp.pdf")
	if err := os.WriteFile(orig, make([]byte, 10), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmp, make([]byte, 20), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(orig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f, tmp
}

// TestVerifica_ExclusaoComPopupDeltaDois: a exclusão de anotação com Popup tira 2 de /Annots, e o PDFium
// conta 3 -> 1. Com o delta vindo do worker (-2), a conferência passa.
func TestVerifica_ExclusaoComPopupDeltaDois(t *testing.T) {
	orig, tmp := setupDelta(t)
	insp := inspetorPorTamanho(10, 20, 3, 1)
	req := worker.Request{Page: 1, Excluir: true}
	if err := verificaTemporario(context.Background(), insp, orig, tmp, req, -2); err != nil {
		t.Fatalf("delta -2 com 3 -> 1 reprovou: %v", err)
	}
}

// TestVerifica_DeltaFixoMenosUmReprova é o negativo do bug: com -1 fixo, a exclusão de anotação com Popup
// (3 -> 1) reprova. Se o verify voltasse a -1, este teste ficaria vermelho.
func TestVerifica_DeltaFixoMenosUmReprova(t *testing.T) {
	orig, tmp := setupDelta(t)
	insp := inspetorPorTamanho(10, 20, 3, 1)
	req := worker.Request{Page: 1, Excluir: true}
	err := verificaTemporario(context.Background(), insp, orig, tmp, req, -1)
	if !errors.Is(err, ErrVerificacaoTemporario) {
		t.Fatalf("delta -1 com 3 -> 1 passou ou erro errado: %v", err)
	}
}

// TestVerifica_WorkerDeclaraDoisMasTirouUm: o worker disse que tirou 2, mas o PDFium só viu 1 a menos
// (3 -> 2). A conferência reprova, e o rename não acontece.
func TestVerifica_WorkerDeclaraDoisMasTirouUm(t *testing.T) {
	orig, tmp := setupDelta(t)
	insp := inspetorPorTamanho(10, 20, 3, 2)
	req := worker.Request{Page: 1, Excluir: true}
	err := verificaTemporario(context.Background(), insp, orig, tmp, req, -2)
	if !errors.Is(err, ErrVerificacaoTemporario) {
		t.Fatalf("declarou -2, viu -1, e passou: %v", err)
	}
}

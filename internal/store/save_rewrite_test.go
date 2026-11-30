package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/worker"
)

// svReqReescrita é o pedido com consentimento para reescrever (--rewrite).
func svReqReescrita() worker.Request {
	r := svReq
	r.Rewrite = true
	return r
}

// svReescrita é o que um worker faz com PDF antigo: o original NÃO é prefixo do resultado, e
// o conteúdo é outro arquivo inteiro. Por isso o cuida ignora o original.
func svReescrita(novo []byte) func([]byte) []byte {
	return func([]byte) []byte { return novo }
}

// Ramo 1: worker reescreveu sem consentimento. Erro de protocolo, nada publicado, temporário
// removido. O backup fica (é criado antes de qualquer escrita, AC4.5).
func TestSave_ReescritaSemConsentimentoRecusa(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	w := &svWriter{cuida: svReescrita([]byte("%PDF-1.3\nnovo\n%%EOF\n")), reescreve: true}

	_, err := svSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReq)
	if !errors.Is(err, domain.ErrWorkerProtocol) {
		t.Fatalf("reescrita sem --rewrite: esperado ErrWorkerProtocol, veio %v", err)
	}
	if got := mustRead(t, p); !bytes.Equal(got, svOriginal) {
		t.Fatal("reescrita recusada alterou o original")
	}
	if n := len(svTemporarios(t, dir)); n != 0 {
		t.Fatalf("temporário sobrou: %d", n)
	}
	if svArquivos(t, root) != 1 {
		t.Fatalf("backup deveria existir mesmo na recusa, arquivos: %d", svArquivos(t, root))
	}
}

// Ramo 2: reescrita com consentimento. Sem prova de prefixo (o original não é prefixo), o
// arquivo novo entra no lugar do antigo, Result.Rewritten avisa a CLI, e o backup tem o original.
func TestSave_ReescritaComConsentimentoPublica(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	novo := []byte("%PDF-1.3\nreescrito por inteiro\n%%EOF\n")
	w := &svWriter{cuida: svReescrita(novo), reescreve: true}

	res, err := svSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReqReescrita())
	if err != nil {
		t.Fatalf("reescrita com --rewrite: %v", err)
	}
	if !res.Rewritten {
		t.Fatal("Result.Rewritten deveria ser true")
	}
	if got := mustRead(t, p); !bytes.Equal(got, novo) {
		t.Fatalf("arquivo publicado não é o reescrito: %q", got)
	}
	bk, err := os.ReadFile(res.Backup)
	if err != nil {
		t.Fatalf("backup ausente: %v", err)
	}
	if !bytes.Equal(bk, svOriginal) {
		t.Fatal("backup não tem o conteúdo original")
	}
	if n := len(svTemporarios(t, dir)); n != 0 {
		t.Fatalf("temporário sobrou depois do rename: %d", n)
	}
}

// Negativo plantado do ramo 2: a mesma saída reescrita, mas sem a marca Rewritten, cai na prova
// de prefixo e é recusada. Prova que a marca é o que libera a reescrita, e não o pedido.
func TestSave_ReescritaSemMarcaCaiNaProvaDePrefixo(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	w := &svWriter{cuida: svReescrita([]byte("%PDF-1.3\nreescrito\n%%EOF\n")), reescreve: false}

	_, err := svSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReqReescrita())
	if !errors.Is(err, domain.ErrNotIncremental) {
		t.Fatalf("sem marca Rewritten: esperado ErrNotIncremental, veio %v", err)
	}
	if got := mustRead(t, p); !bytes.Equal(got, svOriginal) {
		t.Fatal("prova de prefixo falhou e mesmo assim o original mudou")
	}
}

// Ramo 3: reescrita com consentimento, mas temporário vazio. Não é PDF, então recusa como
// protocolo e nada é publicado.
func TestSave_ReescritaVaziaRecusa(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	w := &svWriter{cuida: svReescrita(nil), reescreve: true}

	_, err := svSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReqReescrita())
	if !errors.Is(err, domain.ErrWorkerProtocol) {
		t.Fatalf("temporário vazio: esperado ErrWorkerProtocol, veio %v", err)
	}
	if got := mustRead(t, p); !bytes.Equal(got, svOriginal) {
		t.Fatal("temporário vazio alterou o original")
	}
	if n := len(svTemporarios(t, dir)); n != 0 {
		t.Fatalf("temporário sobrou: %d", n)
	}
}

// mustRead lê o arquivo ou falha o teste; poupa o if em cada caso.
func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Clean(p))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

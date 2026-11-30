//go:build integration

package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/testutil/byterange"
	"openlitepdf/internal/worker"
	"openlitepdf/internal/writer"
)

// Fixtures de versão e assinatura, os mesmos que o worker usa nos testes unitários.
const (
	integV13PDF          = "../../testdata/v13.pdf"
	integSignedV13Strict = "../../testdata/signed-v13-strict.pdf"
	integSignedV13       = "../../testdata/signed-v13.pdf"
	integSignedPDF       = "../../testdata/signed.pdf"
)

// integReq é o pedido de highlight com o quad do AC4.1, com as flags de reescrita dadas.
func integReq(rewrite, force bool) worker.Request {
	r := integPedido(0)
	r.Rewrite = rewrite
	r.Force = force
	return r
}

// integSaver monta o Saver com o worker real (processo com fds herdados, como em produção).
func integSaver(t *testing.T, bin string) Saver {
	t.Helper()
	return Saver{Writer: writer.Supervisor{Exe: bin}, Root: t.TempDir(), Now: time.Now}
}

// AC4.5 no pipeline real: PDF 1.3 sem --rewrite é recusado com need_rewrite (exit 1 via Classify),
// e o arquivo fica intacto. Com --rewrite, grava; o pdfium reabre e lista a anotação; o backup
// tem o conteúdo original. Negativo plantado: o pdfium contaria 0 se o save não tivesse gravado.
func TestIntegracaoAC45V13(t *testing.T) {
	bin := integBuildBinario(t)
	s := integSaver(t, bin)

	p := integCopia(t, integV13PDF)
	orig, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	base := integAnotacoes(t, p)

	_, err = s.Save(context.Background(), p, svSHA(t, p), integReq(false, false))
	ue := domain.Classify(err)
	if !errors.Is(err, domain.ErrNeedRewrite) || ue.Code != "need_rewrite" || ue.Exit != domain.ExitFail {
		t.Fatalf("sem --rewrite: got %v (código %q, exit %d)", err, ue.Code, ue.Exit)
	}
	if got := mustRead(t, p); !bytes.Equal(got, orig) {
		t.Fatal("AC4.5: recusa sem --rewrite alterou o arquivo")
	}

	res, err := s.Save(context.Background(), p, svSHA(t, p), integReq(true, false))
	if err != nil {
		t.Fatalf("com --rewrite: %v", err)
	}
	if !res.Rewritten {
		t.Fatal("AC4.5: Result.Rewritten deveria ser true")
	}
	if n := integAnotacoes(t, p); n != base+1 {
		t.Fatalf("AC4.5: pdfium lista %d anotações, quer %d", n, base+1)
	}
	bk, err := os.ReadFile(res.Backup)
	if err != nil || !bytes.Equal(bk, orig) {
		t.Fatalf("AC4.5: backup não tem o original (err=%v)", err)
	}
}

// AC4.6 no pipeline real: assinado v13 sem --force é recusado com signature_break e fica intacto.
// Com --rewrite --force grava, marca Rewritten e cria backup com o original.
func TestIntegracaoAC46AssinadoV13(t *testing.T) {
	bin := integBuildBinario(t)
	s := integSaver(t, bin)

	p := integCopia(t, integSignedV13Strict)
	orig, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.Save(context.Background(), p, svSHA(t, p), integReq(true, false))
	ue := domain.Classify(err)
	if !errors.Is(err, domain.ErrSignatureWillBreak) || ue.Code != "signature_break" {
		t.Fatalf("AC4.6 sem --force: got %v (código %q)", err, ue.Code)
	}
	if got := mustRead(t, p); !bytes.Equal(got, orig) {
		t.Fatal("AC4.6: recusa de assinatura alterou o arquivo")
	}

	res, err := s.Save(context.Background(), p, svSHA(t, p), integReq(true, true))
	if err != nil {
		t.Fatalf("AC4.6 com --rewrite --force: %v", err)
	}
	if !res.Rewritten {
		t.Fatal("AC4.6: Result.Rewritten deveria ser true com --force")
	}
	bk, err := os.ReadFile(res.Backup)
	if err != nil || !bytes.Equal(bk, orig) {
		t.Fatalf("AC4.6: backup não tem o original (err=%v)", err)
	}
}

// AC4.10: PDF assinado >= 1.4 recebe incremento, sem flags. A assinatura continua íntegra no
// arquivo salvo, pelo verificador de ByteRange com o original como prefixo.
func TestIntegracaoAC410AssinadoIncremental(t *testing.T) {
	bin := integBuildBinario(t)
	s := integSaver(t, bin)

	for _, fx := range []string{integSignedPDF, integSignedV13} {
		p := integCopia(t, fx)
		orig, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		res, err := s.Save(context.Background(), p, svSHA(t, p), integReq(false, false))
		if err != nil {
			t.Fatalf("%s: save incremental: %v", fx, err)
		}
		if res.Rewritten {
			t.Fatalf("%s: incremento não deveria marcar Rewritten", fx)
		}
		salvo := mustRead(t, p)
		if !bytes.HasPrefix(salvo, orig) {
			t.Fatalf("%s: original não é prefixo do salvo", fx)
		}
		// WHY o prefixo e não o arquivo inteiro: o verificador só aceita arquivo de uma revisão
		// (o ByteRange tem de chegar ao fim do arquivo). A assinatura cobre a revisão original, que
		// é exatamente o prefixo de tamanho len(orig); o incremento vem depois dela e não altera
		// esses bytes.
		// WHY original nil: o parâmetro do verificador é a revisão ANTES da assinatura, e aqui o
		// original já é o arquivo assinado, então a checagem de prefixo não se aplica. Ela
		// comparava com o hole e reprovaria um arquivo íntegro. A prova de prefixo do incremento
		// é do store (save.go) e de verificaIncremental.
		revisao := salvo[:len(orig)]
		if err := byterange.Verificar(revisao, nil); err != nil {
			t.Fatalf("%s: assinatura quebrou na revisão assinada do arquivo salvo: %v", fx, err)
		}

		// Negativo plantado: um byte alterado dentro do trecho coberto precisa reprovar o
		// verificador. Se ele passasse, a checagem de integridade do AC4.10 não vale nada.
		mod := append([]byte(nil), revisao...)
		mod[10] ^= 0x01
		if err := byterange.Verificar(mod, nil); err == nil {
			t.Fatalf("%s: negativo plantado passou no verificador", fx)
		}
	}
}

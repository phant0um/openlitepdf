package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/engine/fake"
)

// anotDuas põe duas anotações de realce na página 1, cada uma sobre uma linha do fake. Chaves
// diferentes, IDs diferentes, para o teste de casamento ter o que distinguir.
func anotDuas() []engine.AnnotInfo {
	return []engine.AnnotInfo{
		{Page: 1, AnnotsIndex: 0, Subtype: "Highlight", Quads: []domain.Quad{quadA}, Contents: notaAnot},
		{Page: 1, AnnotsIndex: 1, Subtype: "Highlight", Quads: []domain.Quad{quadB}},
	}
}

// citeRunComID roda o cite com o ID curto injetado. WHY injeção: a ambiguidade precisa de duas
// anotações com o mesmo ID, e o hash real não produz colisão sob demanda.
func citeRunComID(t *testing.T, open openFunc, id func(string) string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := dispatch(context.Background(), newRegistry(citeCommand(citeDeps{open: open, id: id})), append([]string{"cite"}, args...), &out, &errb)
	return code, out.String(), errb.String()
}

// TestCiteIDCurtoAchaAMesmaAnotacao cobre AC10.5/AC11.8: o ID curto de 8 hex devolve a mesma
// citação que a chave canônica. Negativo plantado: se o ID não fosse resolvido, saísse exit 2 e o
// teste reprova.
func TestCiteIDCurtoAchaAMesmaAnotacao(t *testing.T) {
	anots := anotDuas()
	chave := domain.Canonical(anots[0].KeyFields())
	dc := &docCase{}
	open := fakeOpener(dc, func(f *fake.Fake) {
		setupCite(f)
		f.Pages[0].Annots = anots
	})
	pdf := citeFixture(t, "basic.pdf")

	codeChave, outChave, _ := citeRun(t, open, pdf, "--annot", chave)
	codeID, outID, errID := citeRun(t, open, pdf, "--annot", domain.IDCurto(chave))
	if codeChave != 0 || codeID != 0 {
		t.Fatalf("exit chave=%d ID=%d; stderr ID = %q", codeChave, codeID, errID)
	}
	if outID != outChave {
		t.Fatalf("ID curto deu citação diferente da chave:\nID    = %q\nchave = %q", outID, outChave)
	}
}

// TestCiteIDCurtoInexistenteExit2 cobre o caso 0: 8 hex que não casam com nada saem com exit 2 e
// código de uso, igual a chave inexistente. Negativo plantado: um ID sem casamento que caísse
// num valor vazio daria exit 0.
func TestCiteIDCurtoInexistenteExit2(t *testing.T) {
	dc := &docCase{}
	open := fakeOpener(dc, func(f *fake.Fake) {
		setupCite(f)
		f.Pages[0].Annots = anotDuas()
	})
	code, _, errs := citeRunComID(t, open, nil, citeFixture(t, "basic.pdf"), "--annot", "00000000")
	if code != 2 || !strings.Contains(errs, "não há anotação") {
		t.Fatalf("exit=%d, quer 2 com 'não há anotação'; stderr = %q", code, errs)
	}
}

// TestCiteIDCurtoAmbiguoExit2 cobre a ambiguidade: duas anotações com o mesmo ID curto saem com
// exit 2 e mensagem de ambiguidade, sem escolher uma. Negativo plantado: uma implementação que
// pegasse a primeira devolveria exit 0 e reprova.
func TestCiteIDCurtoAmbiguoExit2(t *testing.T) {
	dc := &docCase{}
	open := fakeOpener(dc, func(f *fake.Fake) {
		setupCite(f)
		f.Pages[0].Annots = anotDuas()
	})
	colide := func(string) string { return "deadbeef" }
	code, out, errs := citeRunComID(t, open, colide, citeFixture(t, "basic.pdf"), "--annot", "deadbeef")
	if code != 2 {
		t.Fatalf("exit = %d, quer 2 (ambíguo); stdout = %q", code, out)
	}
	if !strings.Contains(errs, "ambíguo") {
		t.Fatalf("stderr sem mensagem de ambiguidade: %q", errs)
	}
	if out != "" {
		t.Fatalf("ambíguo não pode imprimir citação; stdout = %q", out)
	}
}

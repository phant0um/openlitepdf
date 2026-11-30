package worker

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"openlitepdf/internal/domain"
)

// Fixtures de versão e assinatura (AC4.5, AC4.6, AC4.10). Caminhos relativos ao pacote.
const (
	v13PDF          = "../../testdata/v13.pdf"
	signedV13Strict = "../../testdata/signed-v13-strict.pdf"
	signedV13       = "../../testdata/signed-v13.pdf"
	signedPDF       = "../../testdata/signed.pdf"
)

// anotarDe roda Annotate sobre src com um temporário RDWR, como o pai faz. Devolve o original
// em bytes, o caminho da saída, o Outcome e o erro do núcleo.
func anotarDe(t *testing.T, src string, req Request) ([]byte, string, Outcome, error) {
	t.Helper()
	orig, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()

	saida := filepath.Join(t.TempDir(), "saida.pdf")
	out, err := os.Create(saida)
	if err != nil {
		t.Fatal(err)
	}
	res, errAnnot := Annotate(in, out, req)
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return orig, saida, res, errAnnot
}

// Pedido de highlight na página 1 com o quad do AC4.1 (basic.pdf e as fixtures derivadas têm
// a mesma MediaBox, então o quad cai dentro da página nos três).
func pedidoReescrita(rewrite, force bool) Request {
	return Request{Page: 1, Type: "highlight", Quads: quadAC41, Date: "D:20261117000000Z", Rewrite: rewrite, Force: force}
}

// AC4.5: versão < 1.4 sem --rewrite recusa com ErrNeedRewrite. O estado de out no erro é a
// cópia do original, sem nenhum byte novo: o pai descarta o temporário, e aqui fica provado que
// o worker não gravou nada antes de recusar.
func TestAnnotate_V13SemRewriteRecusa(t *testing.T) {
	orig, saida, _, err := anotarDe(t, v13PDF, pedidoReescrita(false, false))
	if !errors.Is(err, domain.ErrNeedRewrite) {
		t.Fatalf("v13 sem Rewrite: esperado ErrNeedRewrite, veio %v", err)
	}
	after, err := os.ReadFile(saida)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, orig) {
		t.Fatalf("ErrNeedRewrite: out mudou além da cópia (%d bytes vs %d)", len(after), len(orig))
	}
}

// AC4.5: com --rewrite a reescrita grava o PDF inteiro, com a anotação em /Annots da página, e
// o original não é mais prefixo (a reescrita muda o começo do arquivo). Outcome.Rewritten vira
// true para o store saber que a prova de prefixo não se aplica.
func TestAnnotate_V13ComRewriteReescreve(t *testing.T) {
	orig, saida, res, err := anotarDe(t, v13PDF, pedidoReescrita(true, false))
	if err != nil {
		t.Fatalf("v13 com Rewrite: %v", err)
	}
	if !res.Rewritten {
		t.Fatal("Outcome.Rewritten deveria ser true numa reescrita")
	}
	after, err := os.ReadFile(saida)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasPrefix(after, orig) {
		t.Fatal("reescrita: o original não deveria ser prefixo (não é incremento)")
	}
	lista := listarAnotacoes(t, saida, 1)
	esperado := domain.NMLabel(domain.KeyFields{Page: 1, Subtype: "Highlight", Coords: quadAC41})
	if len(lista) != 1 || lista[0].Subtype != "Highlight" || lista[0].NM != esperado {
		t.Fatalf("reescrita: anotação ausente ou errada, got %+v", lista)
	}
}

// AC4.6: PDF assinado com versão < 1.4 e --rewrite sem --force recusa com ErrSignatureWillBreak.
// O estado de out não tem a anotação (a recusa vem antes da gravação).
func TestAnnotate_AssinadoV13SemForceRecusa(t *testing.T) {
	_, saida, _, err := anotarDe(t, signedV13Strict, pedidoReescrita(true, false))
	if !errors.Is(err, domain.ErrSignatureWillBreak) {
		t.Fatalf("assinado sem Force: esperado ErrSignatureWillBreak, veio %v", err)
	}
	if lista := listarAnotacoes(t, saida, 1); len(lista) != 0 {
		// A saída ainda é a cópia do original; se tivesse anotação, a recusa veio tarde.
		t.Fatalf("recusa de assinatura gravou anotação: %+v", lista)
	}
}

// AC4.6: com --rewrite --force o assinado v13 é reescrito e Outcome.Rewritten diz isso para a
// CLI avisar que a assinatura foi invalidada.
func TestAnnotate_AssinadoV13ComForceReescreve(t *testing.T) {
	_, saida, res, err := anotarDe(t, signedV13Strict, pedidoReescrita(true, true))
	if err != nil {
		t.Fatalf("assinado com Force: %v", err)
	}
	if !res.Rewritten {
		t.Fatal("Outcome.Rewritten deveria ser true com Force")
	}
	if lista := listarAnotacoes(t, saida, 1); len(lista) != 1 {
		t.Fatalf("reescrita com Force: anotação ausente, got %+v", lista)
	}
}

// Regra da versão efetiva: signed-v13 tem cabeçalho 1.3 mas /Version 1.5 no catálogo. A efetiva
// é 1.5, então sem flags o caminho é incremento (sem ErrNeedRewrite), com o original como
// prefixo. Negativo plantado: se a regra usasse o cabeçalho, este teste daria ErrNeedRewrite.
func TestAnnotate_CabecalhoMentiroso_EfetivaVence(t *testing.T) {
	orig, saida, res, err := anotarDe(t, signedV13, pedidoReescrita(false, false))
	if err != nil {
		t.Fatalf("signed-v13 (efetiva 1.5) sem Rewrite: esperado incremento, veio %v", err)
	}
	if res.Rewritten {
		t.Fatal("incremento não deveria marcar Rewritten")
	}
	verificaIncremental(t, orig, saida)
}

// basic.pdf já é 1.7: com --rewrite continua incremento. Reescrever sem necessidade invalidaria
// assinatura à toa (regra do design, WHY no worker).
func TestAnnotate_V14ComRewriteContinuaIncremento(t *testing.T) {
	orig, saida, res, err := anotarDe(t, basicPDF, pedidoReescrita(true, false))
	if err != nil {
		t.Fatalf("basic com Rewrite: %v", err)
	}
	if res.Rewritten {
		t.Fatal("versão 1.7 com Rewrite não deveria reescrever")
	}
	verificaIncremental(t, orig, saida)
}

// Assinatura detectada só pelo campo /FT /Sig com /V, sem /SigFlags. HOW: o strict é copiado com
// "/SigFlags 3" trocado por espaços do mesmo tamanho, então xref e offsets continuam valendo.
// WHY: as fixtures têm sempre /SigFlags 3, e a segunda fonte de firmado (Signatures com Signed)
// ficava sem prova; a mutação que a apaga sobrevivia (achado da revisão T036). O negativo
// plantado é a checagem de que a cópia de fato perdeu o /SigFlags antes do Annotate.
func TestAnnotate_AssinadoSemSigFlagsAindaRecusa(t *testing.T) {
	raw, err := os.ReadFile(signedV13Strict)
	if err != nil {
		t.Fatal(err)
	}
	marca := []byte("/SigFlags 3")
	if bytes.Count(raw, marca) != 1 {
		t.Fatalf("fixture com %d ocorrências de /SigFlags 3, quer 1", bytes.Count(raw, marca))
	}
	semFlag := bytes.Replace(raw, marca, bytes.Repeat([]byte(" "), len(marca)), 1)
	if bytes.Contains(semFlag, []byte("/SigFlags")) {
		t.Fatal("a cópia ainda tem /SigFlags: o teste não isola o campo assinado")
	}
	src := filepath.Join(t.TempDir(), "sem-sigflags.pdf")
	if err := os.WriteFile(src, semFlag, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := anotarDe(t, src, pedidoReescrita(true, false)); !errors.Is(err, domain.ErrSignatureWillBreak) {
		t.Fatalf("assinado só pelo campo /V: esperado ErrSignatureWillBreak, veio %v", err)
	}
}

// copiaAlterada grava em t.TempDir() uma cópia de src com uma troca de bytes de mesmo tamanho.
// WHY mesmo tamanho: xref e offsets continuam valendo, e o PDF segue legível pelo pdfcpu.
func copiaAlterada(t *testing.T, src, de, para string) string {
	t.Helper()
	if len(de) != len(para) {
		t.Fatalf("troca muda o tamanho: %q por %q", de, para)
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(raw, []byte(de)) != 1 {
		t.Fatalf("%s: %d ocorrências de %q, quer 1", src, bytes.Count(raw, []byte(de)), de)
	}
	dst := filepath.Join(t.TempDir(), "alterado.pdf")
	if err := os.WriteFile(dst, bytes.Replace(raw, []byte(de), []byte(para), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	return dst
}

// Assinatura sinalizada só por /SigFlags, com o campo sem /V. WHY: par do teste anterior. Com
// as duas fontes cobertas, apagar qualquer uma delas em firmado reprova um teste (achado da
// revisão T036: sem este caso, a mutação que ignora o SignatureExist sobrevivia).
func TestAnnotate_AssinadoSoPorSigFlagsAindaRecusa(t *testing.T) {
	src := copiaAlterada(t, signedV13Strict, "/V 11 0 R", "         ")
	if _, _, _, err := anotarDe(t, src, pedidoReescrita(true, false)); !errors.Is(err, domain.ErrSignatureWillBreak) {
		t.Fatalf("assinado só por /SigFlags: esperado ErrSignatureWillBreak, veio %v", err)
	}
}

// Fronteira exata: versão efetiva 1.4 já aceita incremento, sem Rewrite. HOW: o basic com o
// cabeçalho trocado de 1.7 para 1.4 (mesmo tamanho, catálogo sem /Version). WHY: as outras
// fixtures são 1.3, 1.5 e 1.7, e a mutação que troca < 1.4 por <= 1.4 passaria sem este caso.
func TestAnnotate_Versao14EhIncremento(t *testing.T) {
	src := copiaAlterada(t, basicPDF, "%PDF-1.7", "%PDF-1.4")
	orig, saida, res, err := anotarDe(t, src, pedidoReescrita(false, false))
	if err != nil {
		t.Fatalf("versão 1.4 sem Rewrite: %v", err)
	}
	if res.Rewritten {
		t.Fatal("versão 1.4 não deveria reescrever")
	}
	verificaIncremental(t, orig, saida)
}

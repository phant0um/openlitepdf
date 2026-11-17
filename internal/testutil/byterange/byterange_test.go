package byterange

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Os testes leem as fixtures commitadas: o go test roda com cwd no pacote, então testdata fica
// três níveis acima.
const dirTestdata = "../../../testdata"

func lerFixture(t *testing.T, nome string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dirTestdata, nome))
	if err != nil {
		t.Fatalf("ler fixture %s: %v", nome, err)
	}
	return b
}

// baseV13 é a revisão original de signed-v13.pdf: a mesma base com o cabeçalho trocado para 1.3,
// que é exatamente o que o gerador faz em testdata/gen/signed/main.go.
func baseV13(t *testing.T) []byte {
	t.Helper()
	base := lerFixture(t, "basic.pdf")
	return append([]byte("%PDF-1.3\n"), base[len("%PDF-1.7\n"):]...)
}

// Controle positivo: sem ele, um verificador que sempre reprova também passaria nos negativos.
func TestFixturesAssinadasPassam(t *testing.T) {
	base := lerFixture(t, "basic.pdf")
	if err := Verificar(lerFixture(t, "signed.pdf"), base); err != nil {
		t.Fatalf("signed.pdf deveria passar: %v", err)
	}
	if err := Verificar(lerFixture(t, "signed-v13.pdf"), baseV13(t)); err != nil {
		t.Fatalf("signed-v13.pdf deveria passar: %v", err)
	}
}

// Negativo plantado: 1 byte alterado dentro do trecho coberto muda o digest. O original é nil
// para o erro ser só de digest; com o original, o prefixo reprovaria antes.
func TestByteAlteradoNoRangeReprovaPorDigest(t *testing.T) {
	pdf := lerFixture(t, "signed.pdf")
	pdf[20] ^= 0x01 // byte 20 está no objeto 1 da base, que é coberto pela assinatura
	err := Verificar(pdf, nil)
	if !errors.Is(err, ErrDigest) {
		t.Fatalf("esperava ErrDigest, veio %v", err)
	}
}

// Truncar o arquivo deixa o ByteRange apontando para além do fim: é a checagem de cobertura.
func TestArquivoTruncadoReprovaPorCobertura(t *testing.T) {
	pdf := lerFixture(t, "signed.pdf")
	err := Verificar(pdf[:len(pdf)-10], nil)
	if !errors.Is(err, ErrCobertura) {
		t.Fatalf("esperava ErrCobertura, veio %v", err)
	}
}

// Alterar um byte da revisão original reprova no prefixo, antes de chegar ao digest.
func TestPrefixoAlteradoReprova(t *testing.T) {
	pdf := bytes.Clone(lerFixture(t, "signed.pdf"))
	pdf[20] ^= 0x01
	err := Verificar(pdf, lerFixture(t, "basic.pdf"))
	if !errors.Is(err, ErrPrefixo) {
		t.Fatalf("esperava ErrPrefixo, veio %v", err)
	}
}

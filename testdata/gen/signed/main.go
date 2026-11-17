// gensigned gera as fixtures assinadas do T007: signed.pdf (PDF 1.7) e signed-v13.pdf (cabeçalho
// %PDF-1.3). Usa github.com/digitorus/pdfsign, que é BSD-2-Clause (LICENSE conferido no module
// cache, ver testdata/signed.PROVENANCE.md). Este módulo é separado de testdata/gen de propósito:
// o pdfsign não pode entrar no grafo do produto nem no do gerador T006.
//
// Uso (a partir da raiz do repo; o Makefile já faz isso):
//
//	go -C testdata/gen/signed run . -base testdata/basic.pdf -out testdata
//
// Saída: grava os dois PDFs e imprime o sha256 de cada um, para atualizar o PROVENANCE.
package main

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"github.com/digitorus/pdfsign/sign"
)

func main() {
	base := flag.String("base", "", "PDF base do gerador T006, ex.: testdata/basic.pdf")
	out := flag.String("out", "", "diretório onde gravar signed.pdf e signed-v13.pdf")
	flag.Parse()
	if *base == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "uso: -base <pdf> -out <dir>")
		os.Exit(2)
	}
	if err := gerar(*base, *out); err != nil {
		log.Fatal(err)
	}
}

// gerar faz as duas fixtures a partir da mesma base. A versão 1.3 vem de trocar só o cabeçalho
// da base: o corpo continua idêntico, então a única diferença entre os dois arquivos é a versão.
func gerar(base, out string) error {
	// A chave e o certificado nascem aqui, em memória, a cada execução. Não são gravados nem
	// commitados: um PEM no repo seria segredo de verdade e reprovaria o gitleaks (AC de segredos).
	// A assinatura continua válida porque o verificador só checa o digest, não a cadeia de confiança.
	chave, cert, err := identidadeDeTeste()
	if err != nil {
		return err
	}

	dados, err := os.ReadFile(base)
	if err != nil {
		return err
	}
	const v17 = "%PDF-1.7\n"
	const v13 = "%PDF-1.3\n"
	if !bytes.HasPrefix(dados, []byte(v17)) {
		return fmt.Errorf("base %s não começa com %q: o gerador T006 mudou", base, v17)
	}

	// signed.pdf: a base assinada como está.
	if err := assinar(base, filepath.Join(out, "signed.pdf"), chave, cert); err != nil {
		return err
	}

	// signed-v13.pdf: pdfsign lê a versão do cabeçalho. Um arquivo temporário com o cabeçalho
	// trocado é o jeito de produzir um PDF 1.3 sem depender de um arquivo de terceiro.
	tmp, err := os.MkdirTemp("", "gensigned-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	base13 := filepath.Join(tmp, "base-v13.pdf")
	trocado := append([]byte(v13), dados[len(v17):]...)
	if err := os.WriteFile(base13, trocado, 0o600); err != nil {
		return err
	}
	if err := assinar(base13, filepath.Join(out, "signed-v13.pdf"), chave, cert); err != nil {
		return err
	}

	for _, nome := range []string{"signed.pdf", "signed-v13.pdf"} {
		b, err := os.ReadFile(filepath.Join(out, nome))
		if err != nil {
			return err
		}
		soma := sha256.Sum256(b)
		fmt.Printf("sha256 %s %s\n", nome, hex.EncodeToString(soma[:]))
	}
	return nil
}

// assinar chama o pdfsign. Approval (e não Certification) porque uma assinatura de certificação
// trava a edição (DocMDP), e o OpenLitePDF precisa de um PDF assinado que ainda aceita anotação
// incremental: é exatamente o caso que AC4.10 testa.
func assinar(entrada, saida string, chave *ecdsa.PrivateKey, cert *x509.Certificate) error {
	dados := sign.SignData{
		Signature: sign.SignDataSignature{
			CertType: sign.ApprovalSignature,
			Info: sign.SignDataSignatureInfo{
				Name:   "openlitepdf fixture",
				Reason: "fixture de teste do T007",
			},
		},
		Signer:          chave,
		DigestAlgorithm: crypto.SHA256,
		Certificate:     cert,
	}
	if err := sign.SignFile(entrada, saida, dados); err != nil {
		return fmt.Errorf("assinar %s: %w", filepath.Base(saida), err)
	}
	return nil
}

// identidadeDeTeste cria um par ECDSA P-256 e um certificado autoassinado de vida curta.
func identidadeDeTeste() (*ecdsa.PrivateKey, *x509.Certificate, error) {
	chave, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serie, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	if err != nil {
		return nil, nil, err
	}
	modelo := &x509.Certificate{
		SerialNumber: serie,
		Subject:      pkix.Name{CommonName: "openlitepdf fixture (teste, nao confiavel)"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, modelo, modelo, &chave.PublicKey, chave)
	if err != nil {
		return nil, nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, errors.Join(errors.New("parse do certificado gerado"), err)
	}
	return chave, cert, nil
}

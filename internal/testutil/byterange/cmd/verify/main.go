// verify roda o verificador de ByteRange sobre PDFs da linha de comando, para o gate
// `make signed-check`. Com -provenance, também confere o sha256 de cada arquivo contra o
// PROVENANCE: um PDF trocado por outro de mesma assinatura válida ainda reprova aqui.
//
// Sai com 0 só se todos passam. A saída tem a linha "byterange: ok" ou "byterange: FALHA", que o
// negativo do Makefile procura para saber que reprovou pela causa certa.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"openlitepdf/internal/testutil/byterange"
)

// linhaProvenance casa a tabela do PROVENANCE: `arquivo.pdf` seguido de um sha256 em hex.
// Regex e não parser de markdown porque a tabela é só isso; qualquer outra forma fica de fora.
var linhaProvenance = regexp.MustCompile("`([^`]+\\.pdf)`[^`]*`([0-9a-f]{64})`")

func main() {
	provenance := flag.String("provenance", "", "PROVENANCE.md com o sha256 esperado de cada PDF")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "uso: verify [-provenance <md>] <arquivo.pdf>...")
		os.Exit(2)
	}

	esperados := map[string]string{}
	if *provenance != "" {
		var err error
		esperados, err = lerProvenance(*provenance)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}

	falhas := 0
	for _, caminho := range flag.Args() {
		if err := conferir(caminho, esperados); err != nil {
			fmt.Printf("byterange: FALHA %s: %v\n", filepath.Base(caminho), err)
			falhas++
			continue
		}
		fmt.Printf("byterange: ok %s\n", filepath.Base(caminho))
	}
	if falhas > 0 {
		os.Exit(1)
	}
}

// conferir faz a checagem de ByteRange e, se houver PROVENANCE para o arquivo, o sha256. Sem
// entrada no PROVENANCE, o arquivo reprova: um PDF sem procedência não entra como fixture.
func conferir(caminho string, esperados map[string]string) error {
	dados, err := os.ReadFile(caminho)
	if err != nil {
		return err
	}
	if len(esperados) > 0 {
		nome := filepath.Base(caminho)
		esperado, ok := esperados[nome]
		if !ok {
			return fmt.Errorf("sem sha256 no PROVENANCE")
		}
		soma := sha256.Sum256(dados)
		if hex.EncodeToString(soma[:]) != esperado {
			return fmt.Errorf("sha256 diverge do PROVENANCE")
		}
	}
	// Original nil: a CLI não conhece a revisão base. O prefixo é coberto pelos testes do pacote.
	return byterange.Verificar(dados, nil)
}

func lerProvenance(caminho string) (map[string]string, error) {
	md, err := os.ReadFile(caminho)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, m := range linhaProvenance.FindAllSubmatch(md, -1) {
		out[string(m[1])] = string(m[2])
	}
	return out, nil
}

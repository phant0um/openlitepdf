// genfixtures gera as fixtures determinísticas do OpenLitePDF. Gera, não baixa: cada PDF sai
// deste código, então não há arquivo de terceiro com licença a conferir.
//
// Uso (a partir da raiz do repo; o Makefile já faz isso):
//
//	go -C testdata/gen run . -out <dir>    grava os PDFs em <dir>
//	go -C testdata/gen run . -check <dir>  regenera em memória e compara byte a byte com <dir>
package main

import (
	"bytes"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
)

func main() {
	out := flag.String("out", "", "grava as fixtures neste diretório")
	check := flag.String("check", "", "compara as fixtures de um diretório com a geração")
	flag.Parse()
	switch {
	case *out != "" && *check == "":
		escrever(*out)
	case *check != "" && *out == "":
		os.Exit(conferir(*check))
	default:
		fmt.Fprintln(os.Stderr, "uso: -out <dir> OU -check <dir>")
		os.Exit(2)
	}
}

func escrever(dir string) {
	for _, f := range fixtures {
		if err := os.WriteFile(filepath.Join(dir, f.name), f.build(), 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// conferir reprova em três casos: arquivo ausente, bytes diferentes e PDF que este módulo não
// gera. O terceiro existe porque um fixture antigo, que ninguém mais regenera, também engana quem lê o diretório.
// Retorna o código de saída (0 ok, 1 falha).
func conferir(dir string) int {
	esperados := make(map[string]bool, len(fixtures))
	falhas := 0
	for _, f := range fixtures {
		esperados[f.name] = true
		want := f.build()
		got, err := os.ReadFile(filepath.Join(dir, f.name))
		switch {
		case err != nil:
			fmt.Printf("fixtures-check: FALHA, %s ausente em %s\n", f.name, dir)
			falhas++
		case !bytes.Equal(got, want):
			fmt.Printf("fixtures-check: FALHA, %s diverge da geração (%d bytes no repo, %d gerados)\n", f.name, len(got), len(want))
			falhas++
		}
	}
	// Glob devolve em ordem lexicográfica, então a saída é estável.
	sobrando, _ := filepath.Glob(filepath.Join(dir, "*.pdf"))
	for _, p := range sobrando {
		// As assinadas (T007) ficam no mesmo diretório, mas não são geradas aqui: a assinatura
		// não é determinística. Têm gate próprio (make signed-check) e PROVENANCE.
		if esperados[filepath.Base(p)] || ehAssinada(filepath.Base(p)) {
			continue
		}
		{
			fmt.Printf("fixtures-check: FALHA, %s não é gerado por testdata/gen\n", filepath.Base(p))
			falhas++
		}
	}
	if falhas > 0 {
		return 1
	}
	fmt.Printf("fixtures-check: ok (%d fixtures, byte a byte)\n", len(fixtures))
	return 0
}

// ehAssinada reconhece as fixtures do T007 pelo nome exato, não por prefixo, para que um PDF
// novo com nome parecido continue caindo na reprovação de "não é gerado".
func ehAssinada(nome string) bool {
	return nome == "signed.pdf" || nome == "signed-v13.pdf" || nome == "signed-v13-strict.pdf"
}

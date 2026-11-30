package main

import (
	"bytes"
	"testing"
)

// Negativo plantado: a troca tem que manter o tamanho e tirar o /Version. Se o tamanho mudar, os
// offsets do xref deixam de bater e o arquivo quebra inteiro; se o /Version ficar, a versão efetiva sobe.
func TestTirarVersaoMantemTamanhoERemoveVersao(t *testing.T) {
	entrada := []byte(`<<
  /Type /Catalog
  /Version /1.5
  /Pages 2 0 R
>>`)
	saida, err := tirarVersao(entrada)
	if err != nil {
		t.Fatal(err)
	}
	if len(saida) != len(entrada) {
		t.Fatalf("tamanho mudou de %d para %d: offsets do xref quebram", len(entrada), len(saida))
	}
	if bytes.Contains(saida, []byte("/Version")) {
		t.Fatal("/Version sobreviveu à troca")
	}
	if !bytes.Contains(saida, []byte("/Pages 2 0 R")) {
		t.Fatal("trecho vizinho foi apagado")
	}
}

// Negativo plantado: sem /Version a função tem que reprovar. Se devolvesse o arquivo sem trocar, o
// strict sairia elevado e só o teste do gen acusaria, longe da causa.
func TestTirarVersaoReprovaSemOcorrencia(t *testing.T) {
	if _, err := tirarVersao([]byte(`<< /Type /Catalog >>`)); err == nil {
		t.Fatal("aceitou PDF sem /Version /1.5: a troca seria muda")
	}
}

// Negativo plantado: duas ocorrências reprovam, porque a troca poderia pegar o trecho errado.
func TestTirarVersaoReprovaDuasOcorrencias(t *testing.T) {
	entrada := []byte(`/Version /1.5 e /Version /1.5`)
	if _, err := tirarVersao(entrada); err == nil {
		t.Fatal("aceitou duas ocorrências de /Version /1.5")
	}
}

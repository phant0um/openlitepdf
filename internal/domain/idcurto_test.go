package domain

import (
	"regexp"
	"testing"
)

// chaveA é uma chave canônica no formato que PanelRow.Key carrega (página|subtipo|geometria|texto).
const chaveA = "1|Highlight|72.00,688.00,200.00,700.00|trecho um"

// idCurtoEsperado é o prefixo de 8 hex do SHA-256 de chaveA, calculado fora do Go (shasum -a 256).
// WHY valor literal: se o teste recalculasse com o mesmo código, um hash trocado passaria. Com o
// literal, trocar o algoritmo muda o ID gravado nos exports e o teste reprova.
const idCurtoEsperado = "d107be52"

// TestIDCurtoTemOitoHexMinusculos cobre AC11.8: o ID curto tem exatamente 8 dígitos hex minúsculos.
// Negativo plantado: um IDCurto que devolvesse a chave inteira ou hex maiúsculo reprova o regex.
func TestIDCurtoTemOitoHexMinusculos(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}$`)
	for _, chave := range []string{chaveA, "", "2|Text|x|y"} {
		if id := IDCurto(chave); !re.MatchString(id) {
			t.Fatalf("IDCurto(%q) = %q, quer 8 hex minúsculos", chave, id)
		}
	}
}

// TestIDCurtoEEstavel cobre a estabilidade: a mesma chave dá sempre o mesmo ID, senão o ID que o
// export imprimiu deixaria de achar a Anotação no cite. Chaves diferentes dão IDs diferentes.
func TestIDCurtoEEstavel(t *testing.T) {
	primeiro, segundo := IDCurto(chaveA), IDCurto(chaveA)
	if primeiro != segundo {
		t.Fatalf("IDCurto não é estável: %q e %q para a mesma chave", primeiro, segundo)
	}
	if IDCurto(chaveA) == IDCurto(chaveA+"x") {
		t.Fatal("chaves diferentes deram o mesmo ID; o teste não distingue a entrada")
	}
}

// TestIDCurtoEPrefixoDoSHA256 ancora o algoritmo: o ID é o prefixo de 8 do SHA-256 da chave.
// WHY: o spec (AC11.8) fixa o SHA-256; trocar o hash mudaria o ID de todo export já entregue.
func TestIDCurtoEPrefixoDoSHA256(t *testing.T) {
	if got := IDCurto(chaveA); got != idCurtoEsperado {
		t.Fatalf("IDCurto(chaveA) = %q, quer %q (SHA-256, 8 primeiros hex)", got, idCurtoEsperado)
	}
}

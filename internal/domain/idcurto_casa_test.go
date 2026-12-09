package domain

import "testing"

// idFixo injeta uma função de ID que devolve o mesmo valor para toda chave. WHY: não existe par de
// chaves reais com o mesmo prefixo de 8 hex que um teste possa montar de forma barata, então a
// ambiguidade se prova injetando a colisão no lugar do hash.
func idFixo(valor string) func(string) string {
	return func(string) string { return valor }
}

// TestCasaAnotacoesPorChave: a chave canônica acha exatamente a linha dela (AC10.5, caminho antigo).
func TestCasaAnotacoesPorChave(t *testing.T) {
	linhas := []PanelRow{{Key: "1|Highlight|a|x"}, {Key: "2|Highlight|b|y"}}
	got := CasaAnotacoes(linhas, "2|Highlight|b|y", IDCurto)
	if len(got) != 1 || got[0].Key != "2|Highlight|b|y" {
		t.Fatalf("CasaAnotacoes por chave = %v, quer só a segunda linha", got)
	}
}

// TestCasaAnotacoesPorIDCurto cobre AC10.5/AC11.8: 8 hex achem a mesma linha que a chave acha.
func TestCasaAnotacoesPorIDCurto(t *testing.T) {
	linhas := []PanelRow{{Key: chaveA}, {Key: "2|Text|b|y"}}
	got := CasaAnotacoes(linhas, idCurtoEsperado, IDCurto)
	if len(got) != 1 || got[0].Key != chaveA {
		t.Fatalf("CasaAnotacoes por ID = %v, quer a mesma linha da chave %q", got, chaveA)
	}
}

// TestCasaAnotacoesIDMaiusculoAcha: 8 hex em maiúsculo também é tentativa de ID curto.
func TestCasaAnotacoesIDMaiusculoAcha(t *testing.T) {
	linhas := []PanelRow{{Key: chaveA}}
	if got := CasaAnotacoes(linhas, "D107BE52", IDCurto); len(got) != 1 {
		t.Fatalf("ID em maiúsculo casou %d linhas, quer 1", len(got))
	}
}

// TestCasaAnotacoesAmbiguidadeDevolveDuas: duas Anotações com o mesmo ID curto voltam as duas.
// Negativo plantado: se a função escolhesse a primeira, len seria 1 e o teste reprova.
func TestCasaAnotacoesAmbiguidadeDevolveDuas(t *testing.T) {
	linhas := []PanelRow{{Key: "1|Highlight|a|x"}, {Key: "2|Highlight|b|y"}}
	got := CasaAnotacoes(linhas, "deadbeef", idFixo("deadbeef"))
	if len(got) != 2 {
		t.Fatalf("CasaAnotacoes com colisão = %d linhas, quer 2 (ambíguo)", len(got))
	}
}

// TestCasaAnotacoesSemCasamentoDevolveVazio: ID sem linha devolve vazio, o caso de exit 2.
func TestCasaAnotacoesSemCasamentoDevolveVazio(t *testing.T) {
	linhas := []PanelRow{{Key: chaveA}}
	if got := CasaAnotacoes(linhas, "00000000", IDCurto); len(got) != 0 {
		t.Fatalf("ID inexistente casou %d linhas, quer 0", len(got))
	}
}

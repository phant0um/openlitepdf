package domain

import (
	"strings"
	"testing"
)

// marcasObrigatorias é a lista que o teste exige, escrita à mão aqui e não lida de marcasRotulo.
// WHY à mão: se o teste lesse a lista de produção, tirar uma marca de marcasRotulo tiraria
// também a exigência dela, e o mutante passaria. Esta cópia independente faz a remoção reprovar.
var marcasObrigatorias = []string{"`", "%%", "==", "$", "<", ">", "~~", "*"}

// marcasAceitas devolve as marcas de marcasObrigatorias que a função deixa passar no meio de um
// nome. WHY função: o negativo plantado roda a mesma checagem contra uma função sempre-ok e vê
// as marcas reprovadas como aceitas.
func marcasAceitas(fn func(string) bool) []string {
	var aceitas []string
	for _, m := range marcasObrigatorias {
		if fn("a" + m + "b.pdf") {
			aceitas = append(aceitas, m)
		}
	}
	return aceitas
}

// TestRotuloWikilinkSeguroRecusaCadaMarca confere a lista uma a uma. Cada marca sozinha no meio
// do nome tem de derrubar o rótulo. Se alguém tirar uma marca da produção, o teste dela reprova.
func TestRotuloWikilinkSeguroRecusaCadaMarca(t *testing.T) {
	for _, m := range marcasObrigatorias {
		nome := "a" + m + "b.pdf"
		if RotuloWikilinkSeguro(semExtPDF(nome)) {
			t.Errorf("RotuloWikilinkSeguro aceitou a marca %q no meio do nome %q", m, nome)
		}
	}
}

// TestRotuloWikilinkSeguroNomesComuns fixa que nomes reais passam. meu_arquivo.pdf e 100%.pdf
// são comuns em PDF; recusá-los seria perda de link sem ganho de segurança.
func TestRotuloWikilinkSeguroNomesComuns(t *testing.T) {
	casos := []string{"meu_arquivo.pdf", "100%.pdf", "a%b.pdf", "relatorio-2026.v2.pdf", "São Paulo ação.pdf", "a~b.pdf", "a=b.pdf"}
	for _, c := range casos {
		if !RotuloWikilinkSeguro(semExtPDF(c)) {
			t.Errorf("RotuloWikilinkSeguro recusou o nome comum %q", c)
		}
	}
}

// TestRotuloWikilinkSeguroVerificadorReprova é o negativo plantado. Uma função sempre-ok tem de
// aparecer com todas as marcas aceitas; o verificador real não pode deixar passar nenhuma.
func TestRotuloWikilinkSeguroVerificadorReprova(t *testing.T) {
	sempreOK := func(string) bool { return true }
	if got := marcasAceitas(sempreOK); len(got) != len(marcasObrigatorias) {
		t.Fatalf("verificador cego: função sempre-ok aceitou %d de %d marcas", len(got), len(marcasObrigatorias))
	}
	if got := marcasAceitas(RotuloWikilinkSeguro); len(got) != 0 {
		t.Errorf("RotuloWikilinkSeguro deixou passar marcas %q", got)
	}
}

// TestReferenciaPaginaCaiSimplesComMarcaNoRotulo testa o caminho inteiro: o alvo é aceito (sem
// marca de marcasAlvo), só o rótulo é recusado. Então a queda para o simples vem da checagem de
// rótulo e de nenhuma outra. Sem a chamada em referenciaPagina, o link sairia em Obsidian.
func TestReferenciaPaginaCaiSimplesComMarcaNoRotulo(t *testing.T) {
	for _, m := range marcasObrigatorias {
		nome := "a" + m + "b.pdf"
		ref, usado := referenciaPagina(nome, nome, 3, FormatoObsidian)
		if usado != FormatoSimples {
			t.Errorf("marca %q: Formato = %v, quer FormatoSimples", m, usado)
		}
		if strings.Contains(ref, "[[") {
			t.Errorf("marca %q: saiu wikilink com marca no rótulo: %q", m, ref)
		}
	}
}

// TestReferenciaPaginaNomesComunsContinuamObsidian fixa a outra metade: meu_arquivo.pdf e
// 100%.pdf continuam saindo como wikilink, com o rótulo sem extensão.
func TestReferenciaPaginaNomesComunsContinuamObsidian(t *testing.T) {
	casos := []struct {
		nome, quer string
	}{
		{"meu_arquivo.pdf", "[[meu_arquivo.pdf#page=3|meu_arquivo, p. 3]]"},
		{"100%.pdf", "[[100%.pdf#page=3|100%, p. 3]]"},
	}
	for _, c := range casos {
		ref, usado := referenciaPagina(c.nome, c.nome, 3, FormatoObsidian)
		if usado != FormatoObsidian || ref != c.quer {
			t.Errorf("%s: referenciaPagina = (%q, %v), quer (%q, FormatoObsidian)", c.nome, ref, usado, c.quer)
		}
	}
}

// TestFormataCitacaoMarcaNoRotuloSaiSimples prova que a citação inteira (não só a função de
// referência) devolve o Formato que saiu, para a UI e a CLI poderem avisar.
func TestFormataCitacaoMarcaNoRotuloSaiSimples(t *testing.T) {
	c := Citacao{
		Trecho:  "texto",
		Arquivo: "rascunho*v2.pdf",
		Pagina:  1,
		Formato: FormatoObsidian,
		Alvo:    "rascunho*v2.pdf",
	}
	out, usado := FormataCitacao(c)
	if usado != FormatoSimples {
		t.Fatalf("FormataCitacao: Formato = %v, quer FormatoSimples", usado)
	}
	if strings.Contains(out, "[[") {
		t.Errorf("FormataCitacao saiu wikilink com * no rótulo: %q", out)
	}
}

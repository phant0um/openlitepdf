package domain

import (
	"strings"
	"testing"
)

// Os casos abaixo fixam a saída byte a byte. WHY byte a byte e não "contém": uma citação
// errada que ainda contém a palavra certa passaria, e o estudante colaria a linha errada no
// Obsidian sem ver o erro.

// verificaPrefixoCitacao reprova qualquer linha sem "> ". HOW: é a regra do AC10.3 ("nunca
// gera linha sem o prefixo"); conferir em toda saída, não só em um caso, pega o mutante que
// esquece a segunda linha de qualquer trecho.
func verificaPrefixoCitacao(t *testing.T, saida string) {
	t.Helper()
	for i, ln := range strings.Split(saida, "\n") {
		if !strings.HasPrefix(ln, "> ") && ln != ">" {
			t.Errorf("linha %d sem prefixo de citação: %q", i+1, ln)
		}
	}
}

func TestFormataCitacaoTabela(t *testing.T) {
	casos := []struct {
		nome       string
		c          Citacao
		quer       string
		queFormato Formato
	}{
		{
			nome: "simples",
			c: Citacao{Trecho: "Linha um.\nLinha dois.", Arquivo: "basic.pdf", Pagina: 3,
				Formato: FormatoSimples},
			quer:       "> Linha um.\n> Linha dois.\n>\n> — basic.pdf, p. 3",
			queFormato: FormatoSimples,
		},
		{
			nome: "obsidian dentro do vault",
			c: Citacao{Trecho: "Linha um.\nLinha dois.", Arquivo: "basic.pdf", Pagina: 3,
				Formato: FormatoObsidian, Alvo: "docs/basic.pdf"},
			quer:       "> Linha um.\n> Linha dois.\n>\n> — [[docs/basic.pdf#page=3|basic, p. 3]]",
			queFormato: FormatoObsidian,
		},
		{
			nome: "alvo com barra vertical cai para simples",
			c: Citacao{Trecho: "Trecho", Arquivo: "basic.pdf", Pagina: 1,
				Formato: FormatoObsidian, Alvo: "docs/a|b.pdf"},
			quer:       "> Trecho\n>\n> — basic.pdf, p. 1",
			queFormato: FormatoSimples,
		},
		{
			nome: "alvo com ]] cai para simples",
			c: Citacao{Trecho: "Trecho", Arquivo: "basic.pdf", Pagina: 1,
				Formato: FormatoObsidian, Alvo: "x]]y.pdf"},
			quer:       "> Trecho\n>\n> — basic.pdf, p. 1",
			queFormato: FormatoSimples,
		},
		{
			nome: "alvo vazio cai para simples",
			c: Citacao{Trecho: "Trecho", Arquivo: "basic.pdf", Pagina: 1,
				Formato: FormatoObsidian, Alvo: ""},
			quer:       "> Trecho\n>\n> — basic.pdf, p. 1",
			queFormato: FormatoSimples,
		},
		{
			nome: "nome com ]] cai para simples e escapa a referência",
			c: Citacao{Trecho: "Trecho", Arquivo: "a]]b.pdf", Pagina: 1,
				Formato: FormatoObsidian, Alvo: "a]]b.pdf"},
			quer:       "> Trecho\n>\n> — a\\]\\]b.pdf, p. 1",
			queFormato: FormatoSimples,
		},
		{
			nome: "nota presente vai antes da referência",
			c: Citacao{Trecho: "Trecho", Arquivo: "basic.pdf", Pagina: 1,
				Formato: FormatoSimples, Nota: "minha nota"},
			quer:       "> Trecho\n>\n> Nota: minha nota\n> — basic.pdf, p. 1",
			queFormato: FormatoSimples,
		},
		{
			nome: "nota só com espaços não gera linha",
			c: Citacao{Trecho: "Trecho", Arquivo: "basic.pdf", Pagina: 1,
				Formato: FormatoSimples, Nota: "  \n\t "},
			quer:       "> Trecho\n>\n> — basic.pdf, p. 1",
			queFormato: FormatoSimples,
		},
		{
			nome: "nota multilinha repete o prefixo",
			c: Citacao{Trecho: "Trecho", Arquivo: "basic.pdf", Pagina: 1,
				Formato: FormatoSimples, Nota: "a\nb"},
			quer:       "> Trecho\n>\n> Nota: a\n> b\n> — basic.pdf, p. 1",
			queFormato: FormatoSimples,
		},
		{
			nome: "trecho com CRLF, CR, U+2028 e U+0085 vira uma linha por quebra",
			c: Citacao{Trecho: "a\r\nb\rc\u2028d\u0085e", Arquivo: "basic.pdf", Pagina: 2,
				Formato: FormatoSimples},
			quer:       "> a\n> b\n> c\n> d\n> e\n>\n> — basic.pdf, p. 2",
			queFormato: FormatoSimples,
		},
		{
			nome: "texto hostil sai escapado e sem controle",
			c: Citacao{Trecho: "[[x]] | #y <b>z</b> `c` *d* \\ !e\u202ef\x1bg", Arquivo: "basic.pdf",
				Pagina: 1, Formato: FormatoSimples},
			quer:       "> \\[\\[x\\]\\] \\| \\#y \\<b\\>z\\</b\\> \\`c\\` \\*d\\* \\\\ \\!efg\n>\n> — basic.pdf, p. 1",
			queFormato: FormatoSimples,
		},
		{
			nome: "nota hostil sai escapada",
			c: Citacao{Trecho: "T", Arquivo: "basic.pdf", Pagina: 1,
				Formato: FormatoSimples, Nota: "[[alvo]]"},
			quer:       "> T\n>\n> Nota: \\[\\[alvo\\]\\]\n> — basic.pdf, p. 1",
			queFormato: FormatoSimples,
		},
		{
			nome: "trecho acima de 4096 runas corta com reticências",
			c: Citacao{Trecho: strings.Repeat("a", 4097), Arquivo: "basic.pdf", Pagina: 1,
				Formato: FormatoSimples},
			quer:       "> " + strings.Repeat("a", 4096) + "…\n>\n> — basic.pdf, p. 1",
			queFormato: FormatoSimples,
		},
		{
			nome: "corte conta runas e não bytes",
			c: Citacao{Trecho: strings.Repeat("é", 4097), Arquivo: "basic.pdf", Pagina: 1,
				Formato: FormatoSimples},
			quer:       "> " + strings.Repeat("é", 4096) + "…\n>\n> — basic.pdf, p. 1",
			queFormato: FormatoSimples,
		},
		{
			nome: "trecho de 4096 runas exatas não é cortado",
			c: Citacao{Trecho: strings.Repeat("a", 4096), Arquivo: "basic.pdf", Pagina: 1,
				Formato: FormatoSimples},
			quer:       "> " + strings.Repeat("a", 4096) + "\n>\n> — basic.pdf, p. 1",
			queFormato: FormatoSimples,
		},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			got, usado := FormataCitacao(tc.c)
			if got != tc.quer {
				t.Errorf("saída:\n%q\nquer:\n%q", got, tc.quer)
			}
			if usado != tc.queFormato {
				t.Errorf("formato usado = %v, quer %v", usado, tc.queFormato)
			}
			verificaPrefixoCitacao(t, got)
		})
	}
}

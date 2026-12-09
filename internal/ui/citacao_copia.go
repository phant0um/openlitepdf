package ui

import (
	"path/filepath"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/vault"
)

// montaCitacao monta o bloco de citação que Copiar como citação põe no clipboard (AC10.6, AC10.7).
// Recebe o texto já lido do motor e o vault já achado, e devolve a string final. Não lê o
// texto nem a janela: quem chama faz essas leituras fora da trava (trava_test.go).
//
// HOW: o formato é Obsidian só quando o vault foi achado e o PDF está dentro dele; qualquer outro
// caso vira o formato simples. WHY: wikilink que aponta para fora do vault quebra no Obsidian,
// então a dúvida cai no formato que funciona em qualquer lugar.
// WHY o trecho e a nota passam por TextoCopia antes: é a sanitização do domínio (controle, bidi,
// corte de 4.096 runas). Sem ela, a UI copiaria texto que a CLI recusaria.
func montaCitacao(arquivo, trecho, nota string, pagina int, raizVault string, okVault bool) string {
	c := domain.Citacao{
		Trecho:  domain.TextoCopia(trecho),
		Arquivo: filepath.Base(arquivo),
		Pagina:  pagina,
		Nota:    domain.TextoCopia(nota),
		Formato: domain.FormatoSimples,
	}
	if okVault {
		if rel, dentro := vault.Relativo(raizVault, arquivo); dentro {
			c.Formato = domain.FormatoObsidian
			c.Alvo = rel
		}
	}
	texto, _ := domain.FormataCitacao(c)
	return texto
}

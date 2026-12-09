package domain

import (
	"strconv"
	"strings"
)

// Este arquivo monta o .md do export de Anotações (AC11.1). Não ordena, não lê o relógio e não
// toca disco: a ordem vem do painel (SortPanel) e a data vem do chamador, porque o depguard do
// domínio proíbe I/O e um time.Now aqui faria o golden depender do dia em que rodou.

// MetaExporta são os dados do Documento que o export põe no frontmatter e nas referências.
type MetaExporta struct {
	Fonte     string // nome do arquivo do PDF com extensão, ex.: "apostila.pdf"
	Paginas   int    // total de Páginas do Documento (frontmatter, AC11.6)
	Exportado string // data ISO 8601, entregue pelo chamador
	RelVault  string // caminho relativo ao vault em "/"; vazio = formato simples (AC11.5)
}

// ExportaAnotacoes devolve o Markdown do export: frontmatter YAML, título, uma seção por linha e
// o aviso de corte quando cortou. linhas já vem na ordem do painel e sai na mesma ordem.
//
// WHY o aviso vai dentro do arquivo e não só no stderr: a CLI avisa em stderr (AC11.4), mas quem
// abre o .md depois não vê o stderr. Sem o aviso no corpo, uma nota com 10.000 linhas parece completa.
func ExportaAnotacoes(meta MetaExporta, linhas []PanelRow, cortou bool) string {
	var b strings.Builder
	// HOW: frontmatter com valores entre aspas via AspasYAML. Nome hostil vira \n ou \" escrito por
	// extenso dentro do valor, e a chave continua sendo uma linha só.
	b.WriteString("---\n")
	b.WriteString("source: " + AspasYAML(meta.Fonte) + "\n")
	b.WriteString("pages: " + strconv.Itoa(meta.Paginas) + "\n")
	b.WriteString("exported: " + AspasYAML(meta.Exportado) + "\n")
	b.WriteString("---\n\n")

	b.WriteString("# " + tituloExport(meta.Fonte) + "\n\n")
	if len(linhas) == 0 {
		b.WriteString("Sem anotações.\n")
	}
	for _, r := range linhas {
		escreveSecao(&b, meta, r)
	}
	if cortou {
		// WHY literal 10.000 e não MaxAnnotsListed formatado: o texto é o da spec, em português com
		// ponto de milhar, e o teste fixa a frase. Se o teto mudar, o teste aponta a frase a rever.
		b.WriteString("> Aviso: a exportação parou em 10.000 anotações. O PDF tem mais; o restante não entrou neste arquivo.\n")
	}
	return b.String()
}

// tituloExport escreve o nome do Documento numa linha só. WHY Sanitize antes: um nome com quebra
// quebraria o cabeçalho e o resto do nome viraria texto solto do corpo.
func tituloExport(fonte string) string {
	return EscapaMarkdown(Sanitize(fonte, SingleLine))
}

// escreveSecao escreve uma Anotação: cabeçalho com Página e tipo, referência, trecho em citação e
// nota. WHY a nota fica fora da citação: o trecho é texto do PDF e a nota é texto do autor do
// comentário; em bloco separado a pessoa lê de onde cada um veio.
func escreveSecao(b *strings.Builder, meta MetaExporta, r PanelRow) {
	b.WriteString("## Página " + strconv.Itoa(r.Page) + " · " + tipoExport(r.Subtype) + "\n\n")
	// WHY o ID vai logo depois da Referência, no mesmo parágrafo: a pessoa lê Página, Referência e ID
	// como cabeçalho da Anotação e acha o ID sem descer até a citação. Sem linha em branco entre
	// os dois, o ID não vira um bloco solto no meio do texto do PDF.
	b.WriteString("Referência: " + referenciaSecao(meta, r.Page) + "\n")
	b.WriteString("ID: " + IDCurto(r.Key) + "\n\n")
	// HOW: usa Texto, o trecho inteiro. Excerpt fica de fora: é o recorte de 80 runas do painel.
	// Sem Texto (nota ou marca sem texto), a linha diz que o trecho não está disponível.
	trecho := r.Texto
	if trecho == "" {
		trecho = ExcerptUnavailable
	}
	for _, ln := range strings.Split(EscapaMarkdown(trecho), "\n") {
		// HOW: linha vazia vira ">" sem espaço. "> " sozinho deixa espaço no fim da linha, que o
		// Obsidian não mostra e o diff acusa.
		if ln == "" {
			b.WriteString(">\n")
		} else {
			b.WriteString("> " + ln + "\n")
		}
	}
	b.WriteString("\n")
	if nota := EscapaMarkdown(r.Comment); nota != "" {
		b.WriteString("Nota: " + nota + "\n\n")
	}
}

// NomeSubtipo é o nome em português do /Subtype para quem lê a tela. O painel usa esta função em vez
// de mostrar o subtipo cru ("Highlight"), e o export usa a mesma tabela, para a tela e o .md não divergirem.
func NomeSubtipo(subtipo string) string {
	// WHY não reusar tipoExport inteiro: ele escapa Markdown para subtipo desconhecido, e o painel não
	// é Markdown; a barra invertida apareceria na tela. HOW: nome conhecido vem da mesma tabela do
	// export; o resto só passa por Sanitize, que tira quebra de linha e controle.
	switch subtipo {
	case "Highlight", "Underline", "Text":
		return tipoExport(subtipo)
	}
	return Sanitize(subtipo, SingleLine)
}

// tipoExport traduz o /Subtype para o nome que a pessoa lê. Subtipo fora da lista vai escapado,
// porque o PDF pode trazer qualquer nome.
func tipoExport(subtipo string) string {
	switch subtipo {
	case "Highlight":
		return "Realce"
	case "Underline":
		return "Sublinhado"
	case "Text":
		return "Nota"
	}
	return EscapaMarkdown(Sanitize(subtipo, SingleLine))
}

// referenciaSecao pede a referência à regra única de citacao.go. O nome sai sanitizado em uma linha
// (um nome com quebra não pode partir a linha "Referência:"), e o formato segue o caminho do vault.
func referenciaSecao(meta MetaExporta, pagina int) string {
	f := FormatoSimples
	if meta.RelVault != "" {
		f = FormatoObsidian
	}
	ref, _ := referenciaPagina(Sanitize(meta.Fonte, SingleLine), meta.RelVault, pagina, f)
	return ref
}

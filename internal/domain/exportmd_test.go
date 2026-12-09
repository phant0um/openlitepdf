package domain

import (
	"strings"
	"testing"
)

// metaBase é o Documento dos casos. O nome não tem caractere hostil, para que cada caso mude
// só o que testa e uma falha aponte para uma causa.
func metaBase() MetaExporta {
	return MetaExporta{Fonte: "basic.pdf", Paginas: 3, Exportado: "2026-12-09T10:00:00-03:00"}
}

// aparecemNaOrdem diz se a aparece antes de b em out. HOW: Index devolve -1 quando falta, então
// a ausência de qualquer um reprova sem caso extra.
func aparecemNaOrdem(out, a, b string) bool {
	ia, ib := strings.Index(out, a), strings.Index(out, b)
	return ia >= 0 && ib >= 0 && ia < ib
}

// casoExport é uma linha da tabela de ExportaAnotacoes. contagem fixa quantas vezes um trecho
// aparece, para pegar seção duplicada ou sumida, o que deve aparece/naoDeve não pegam.
type casoExport struct {
	nome     string
	meta     MetaExporta
	linhas   []PanelRow
	cortou   bool
	deve     []string
	naoDeve  []string
	contagem map[string]int
}

var casosExport = []casoExport{
	{
		nome:    "sem anotações: título e a linha, sem seção",
		meta:    metaBase(),
		deve:    []string{"# basic.pdf", "Sem anotações."},
		naoDeve: []string{"## Página"},
	},
	{
		nome:   "realce com nota e sublinhado sem nota",
		meta:   metaBase(),
		linhas: []PanelRow{linhaBase(1, "Highlight", "trecho um", "minha nota"), linhaBase(2, "Underline", "trecho dois", "")},
		deve: []string{
			"## Página 1 · Realce", "## Página 2 · Sublinhado",
			"> trecho um", "> trecho dois", "Nota: minha nota",
		},
		contagem: map[string]int{"Nota:": 1},
	},
	{
		nome:   "nota solta vira tipo Nota",
		meta:   metaBase(),
		linhas: []PanelRow{linhaBase(3, "Text", "Trecho indisponível", "pergunta")},
		deve:   []string{"## Página 3 · Nota", "Nota: pergunta"},
	},
	{
		nome:     "aviso de corte aparece no corpo",
		meta:     metaBase(),
		linhas:   []PanelRow{linhaBase(1, "Highlight", "trecho", "")},
		cortou:   true,
		deve:     []string{"> Aviso: a exportação parou em 10.000 anotações."},
		contagem: map[string]int{"Aviso:": 1},
	},
	{
		nome:    "sem corte não há aviso",
		meta:    metaBase(),
		linhas:  []PanelRow{linhaBase(1, "Highlight", "trecho", "")},
		naoDeve: []string{"Aviso"},
	},
	{
		nome:    "formato Obsidian: referência em wikilink por seção",
		meta:    MetaExporta{Fonte: "basic.pdf", Paginas: 3, Exportado: "d", RelVault: "sub/basic.pdf"},
		linhas:  []PanelRow{linhaBase(2, "Highlight", "trecho", "")},
		deve:    []string{"Referência: [[sub/basic.pdf#page=2|basic, p. 2]]"},
		naoDeve: []string{"Referência: basic.pdf"},
	},
	{
		nome:    "caminho do vault com ]] cai no formato simples",
		meta:    MetaExporta{Fonte: "basic.pdf", Paginas: 3, Exportado: "d", RelVault: "sub/a]]b.pdf"},
		linhas:  []PanelRow{linhaBase(2, "Highlight", "trecho", "")},
		deve:    []string{"Referência: basic.pdf, p. 2"},
		naoDeve: []string{"[["},
	},
	{
		nome:    "nome com rótulo hostil no Obsidian cai no formato simples",
		meta:    MetaExporta{Fonte: "x]].pdf", Paginas: 1, Exportado: "d", RelVault: "a.pdf"},
		linhas:  []PanelRow{linhaBase(1, "Highlight", "trecho", "")},
		deve:    []string{`Referência: x\]\].pdf, p. 1`},
		naoDeve: []string{"[["},
	},
	{
		nome:   "nome hostil no título e na referência simples é escapado",
		meta:   MetaExporta{Fonte: "x|y#z]].pdf", Paginas: 1, Exportado: "d"},
		linhas: []PanelRow{linhaBase(1, "Highlight", "trecho", "")},
		deve:   []string{`# x\|y\#z\]\].pdf`, `Referência: x\|y\#z\]\].pdf, p. 1`},
	},
}

func TestExportaAnotacoes(t *testing.T) {
	for _, c := range casosExport {
		t.Run(c.nome, func(t *testing.T) {
			out := ExportaAnotacoes(c.meta, c.linhas, c.cortou)
			for _, s := range c.deve {
				if !strings.Contains(out, s) {
					t.Errorf("falta %q no export:\n%s", s, out)
				}
			}
			for _, s := range c.naoDeve {
				if strings.Contains(out, s) {
					t.Errorf("não devia conter %q:\n%s", s, out)
				}
			}
			for s, n := range c.contagem {
				if got := strings.Count(out, s); got != n {
					t.Errorf("%q aparece %d vezes, quer %d:\n%s", s, got, n, out)
				}
			}
		})
	}
}

// TestExportaAnotacoesOrdemPreservada entrega as linhas fora da ordem de página de propósito.
// WHY: ExportaAnotacoes não reordena; a ordem é a do painel (AC11.1), e quem ordena é SortPanel.
// Se a função ordenasse de novo, "primeiro" (página 1) subiria para antes de "segundo".
func TestExportaAnotacoesOrdemPreservada(t *testing.T) {
	linhas := []PanelRow{linhaBase(2, "Highlight", "segundo", ""), linhaBase(1, "Highlight", "primeiro", "")}
	out := ExportaAnotacoes(metaBase(), linhas, false)
	if !aparecemNaOrdem(out, "segundo", "primeiro") {
		t.Errorf("ordem do painel não preservada:\n%s", out)
	}
}

// TestExportaAnotacoesFrontmatterHostil usa nome com aspas, dois-pontos e quebra de linha.
// WHY linha a linha: o frontmatter tem de sair com exatamente cinco linhas. Um nome que vazasse
// a quebra criaria uma sexta linha, e o YAML deixaria de ser lido como três chaves.
func TestExportaAnotacoesFrontmatterHostil(t *testing.T) {
	meta := metaBase()
	meta.Fonte = "x\"\n: y.pdf"
	out := ExportaAnotacoes(meta, nil, false)
	linhas := strings.Split(out, "\n")
	want := []string{
		"---",
		`source: "x\"\n: y.pdf"`,
		"pages: 3",
		`exported: "2026-12-09T10:00:00-03:00"`,
		"---",
	}
	if len(linhas) < len(want) {
		t.Fatalf("export curto demais:\n%s", out)
	}
	for i, w := range want {
		if linhas[i] != w {
			t.Errorf("linha %d = %q, quer %q", i, linhas[i], w)
		}
	}
}

// TestExportaAnotacoesCorpoHostilExato fixa o bloco do trecho com texto hostil. HOW: comparação
// exata em vez de Contains solto, porque um "\n" cru ou um "#" sem barra mudaria a forma do bloco
// sem trocar nenhum trecho isolado. O controle bidi (U+202E) some antes do escape.
func TestExportaAnotacoesCorpoHostilExato(t *testing.T) {
	linhas := []PanelRow{linhaBase(1, "Highlight", "a\n# b [[c]] | <d>\n- e\u202ef", "")}
	out := ExportaAnotacoes(metaBase(), linhas, false)
	bloco := "> a\n> \\# b \\[\\[c\\]\\] \\| \\<d\\>\n> \\- ef\n"
	if !strings.Contains(out, bloco) {
		t.Errorf("bloco do trecho errado:\n%s", out)
	}
	if strings.Contains(out, "[[") || strings.Contains(out, "\u202e") {
		t.Errorf("texto hostil cru no export:\n%s", out)
	}
}

// linhaBase monta uma linha do painel só com os campos que o export lê. Texto recebe o mesmo
// valor do trecho, porque nos casos curtos Texto e Excerpt são idênticos.
func linhaBase(pag int, sub, trecho, nota string) PanelRow {
	return PanelRow{Page: pag, Subtype: sub, Excerpt: trecho, Texto: trecho, Comment: nota}
}

// TestExportaUsaTextoNaoExcerpt põe um Texto longo e um Excerpt curto de propósito. WHY: se o export
// voltasse a ler Excerpt, a saída traria "curto" e não o texto completo; o teste reprova essa volta.
func TestExportaUsaTextoNaoExcerpt(t *testing.T) {
	longo := strings.Repeat("palavra ", 30) + "fim"
	linhas := []PanelRow{{Page: 1, Subtype: "Highlight", Excerpt: "curto", Texto: longo}}
	out := ExportaAnotacoes(metaBase(), linhas, false)
	if !strings.Contains(out, "> "+longo) {
		t.Errorf("export não trouxe o Texto completo:\n%s", out)
	}
	if strings.Contains(out, "curto") {
		t.Errorf("export leu Excerpt em vez de Texto:\n%s", out)
	}
}

// TestExportaSemTextoDizIndisponivel cobre nota e marca sem texto: sem Texto a linha diz que o
// trecho não está disponível, e não repete o comentário no lugar do trecho (AC9.4).
func TestExportaSemTextoDizIndisponivel(t *testing.T) {
	linhas := []PanelRow{{Page: 1, Subtype: "Text", Excerpt: ExcerptUnavailable, Comment: "minha nota"}}
	out := ExportaAnotacoes(metaBase(), linhas, false)
	if !strings.Contains(out, "> "+ExcerptUnavailable) {
		t.Errorf("falta a linha de trecho indisponível:\n%s", out)
	}
}

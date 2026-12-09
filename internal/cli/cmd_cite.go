package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"openlitepdf/internal/anotacoes"
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// citeDeps reúne o que o cite recebe de fora. Só a abertura do documento: a citação não grava
// nada, então não há Saver nem relógio. WHY injetável: o teste passa o engine fake e prova o
// fluxo sem PDFium.
type citeDeps struct {
	open openFunc
}

// citeOpts são as flags já lidas. WHY struct: a validação das flags roda antes de abrir o PDF,
// e o struct deixa a checagem separada da leitura do documento.
// pageNaoInformada marca --page ausente. WHY -1 e não 0: --page 0 tem de chegar à checagem de
// intervalo (catálogo page_range), e não ser confundido com flag não passada.
const pageNaoInformada = -1

type citeOpts struct {
	page   int
	quads  string
	annot  string
	format string
	vault  string
}

// citeCommand monta o subcomando cite: copia um trecho do PDF como citação de Markdown (US10).
//
// WHY a CLI não importa internal/vault: o pacote existe para a UI, e a CLI é headless. O cálculo
// do caminho relativo fica em relativoAoVault, com a mesma regra (resolve symlinks, fora do vault
// cai no simples).
func citeCommand(deps citeDeps) Command {
	var o citeOpts
	return Command{
		Name:  "cite",
		Usage: "copia o texto sob quads ou de uma anotação como citação Markdown",
		Flags: func(fs *flag.FlagSet) {
			fs.IntVar(&o.page, "page", pageNaoInformada, "página do trecho, 1-based (com --quads)")
			fs.StringVar(&o.quads, "quads", "", "coordenadas x1,y1,... em pontos, 8 valores por quad")
			fs.StringVar(&o.annot, "annot", "", "chave de uma anotação, no lugar de --page e --quads")
			fs.StringVar(&o.format, "format", "simple", "formato da referência: simple ou obsidian")
			fs.StringVar(&o.vault, "vault", "", "pasta do vault Obsidian (só com --format obsidian)")
		},
		Run: func(ctx context.Context, env Env, args []string) error {
			if len(args) != 1 {
				return usageError("cite", "informe um PDF: cite <pdf> --page P --quads Q | --annot KEY")
			}
			return citaArquivo(ctx, env, deps, args[0], o)
		},
	}
}

// citaArquivo valida as flags, lê o trecho pelo motor e imprime a citação. Erro de flag sai antes
// de abrir o PDF, então uso errado nunca toca o arquivo.
func citaArquivo(ctx context.Context, env Env, deps citeDeps, pdf string, o citeOpts) error {
	formato, err := validaFlagsCite(o)
	if err != nil {
		return err
	}

	doc, err := deps.open(ctx, pdf)
	if err != nil {
		return err
	}
	defer func() { _ = doc.Close() }()

	n, err := doc.PageCount()
	if err != nil {
		return err
	}

	var c domain.Citacao
	if o.annot != "" {
		c, err = trechoDeAnotacao(doc, n, o.annot)
	} else {
		c, err = trechoDeQuads(doc, n, o.page, o.quads)
	}
	if err != nil {
		return err
	}

	c.Arquivo = filepath.Base(pdf)
	c.Formato = formato
	if formato == domain.FormatoObsidian {
		c.Alvo, _ = relativoAoVault(o.vault, pdf)
	}
	texto, usado := domain.FormataCitacao(c)
	// HOW: o aviso sai quando o pedido era Obsidian e o resultado não é. WHY: o usuário que pediu
	// o link no vault precisa saber que a referência saiu sem ele, senão cola um texto que não abre.
	if formato == domain.FormatoObsidian && usado != domain.FormatoObsidian {
		env.WriteErr("aviso: a referência saiu no formato simples; o PDF está fora do --vault ou o caminho foi recusado pelo Obsidian.\n")
	}
	env.WriteOut(texto + "\n")
	return nil
}

// validaFlagsCite recusa combinações de flags antes de qualquer leitura. Devolve o formato
// pedido. WHY no uso e não no catálogo: são erros de combinação de flags, sem sentinela.
func validaFlagsCite(o citeOpts) (domain.Formato, error) {
	var formato domain.Formato
	switch o.format {
	case "simple":
		formato = domain.FormatoSimples
	case "obsidian":
		formato = domain.FormatoObsidian
	default:
		return 0, usageError("cite", fmt.Sprintf("--format %q não existe; use simple ou obsidian", o.format))
	}
	// WHY recusar --vault sem obsidian: a flag seria ignorada em silêncio e a citação sairia sem
	// o link que o usuário achou que tinha pedido.
	if o.vault != "" && formato != domain.FormatoObsidian {
		return 0, usageError("cite", "--vault só vale com --format obsidian")
	}
	if o.annot != "" && (o.page != pageNaoInformada || o.quads != "") {
		return 0, usageError("cite", "--annot não combina com --page nem --quads")
	}
	if o.annot == "" && o.page == pageNaoInformada {
		return 0, usageError("cite", "informe --page P junto com --quads Q, ou use --annot KEY")
	}
	return formato, nil
}

// trechoDeQuads lê o texto sob os quads da página pedida. Página 1-based: o índice do motor
// começa em 1 também, então não há conversão aqui (AC10.1).
func trechoDeQuads(doc engine.Engine, n, page int, quads string) (domain.Citacao, error) {
	if page < 1 || page > n {
		return domain.Citacao{}, fmt.Errorf("%w: página %d de %d", domain.ErrPageRange, page, n)
	}
	pi, err := doc.PageInfo(page)
	if err != nil {
		return domain.Citacao{}, err
	}
	vals, err := parseQuadList(quads)
	if err != nil {
		return domain.Citacao{}, usageError("cite", err.Error())
	}
	qs, err := domain.ParseQuads(vals, pi.MediaBox)
	if err != nil {
		return domain.Citacao{}, err
	}
	raw, err := doc.SelectionText(page, qs)
	if err != nil {
		return domain.Citacao{}, err
	}
	return domain.Citacao{Trecho: domain.TextoCopia(raw), Pagina: page}, nil
}

// trechoDeAnotacao acha a anotação pela chave do painel e pega o texto e o comentário dela. A
// chave é a forma canônica (domain.Canonical), a mesma que o painel e o export usam.
// WHY reusar anotacoes.Linhas: a ordem, o teto e o trecho já estão montados lá; refazer aqui
// daria dois jeitos de achar a mesma anotação.
func trechoDeAnotacao(doc engine.Engine, n int, key string) (domain.Citacao, error) {
	paginas := make([]engine.PageInfo, 0, n)
	for p := 1; p <= n; p++ {
		pi, err := doc.PageInfo(p)
		if err != nil {
			return domain.Citacao{}, err
		}
		paginas = append(paginas, pi)
	}
	rows, err := anotacoes.Linhas(doc, paginas, nil)
	// WHY tolerar o aviso de teto: a lista parcial ainda serve para achar a chave; se a chave
	// estiver além do corte, o erro de "não achei" sai logo abaixo.
	if err != nil && !errors.Is(err, engine.ErrAnnotsTruncated) {
		return domain.Citacao{}, err
	}
	for _, r := range rows {
		if r.Key == key {
			return domain.Citacao{Trecho: r.Texto, Nota: r.Comment, Pagina: r.Page}, nil
		}
	}
	return domain.Citacao{}, usageError("cite", "não há anotação com essa chave neste PDF")
}

// relativoAoVault devolve o caminho do PDF relativo ao vault, com "/" como separador. Falso
// quando o PDF fica fora, quando o vault não é pasta, ou quando algum lado não resolve.
// HOW: resolve symlinks dos dois lados antes de comparar. WHY: um link simbólico dentro do vault
// que aponta para fora dele não pode virar "dentro"; comparar caminhos crus aceitaria isso.
func relativoAoVault(vault, pdf string) (string, bool) {
	if vault == "" {
		return "", false
	}
	v, ok := resolveCaminho(vault)
	if !ok {
		return "", false
	}
	// WHY o IsDir: um arquivo com nome de vault não é vault, e o Rel comparava caminhos sem erro.
	if st, err := os.Stat(v); err != nil || !st.IsDir() {
		return "", false
	}
	p, ok := resolveCaminho(pdf)
	if !ok {
		return "", false
	}
	rel, err := filepath.Rel(v, p)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// resolveCaminho devolve o caminho absoluto e sem links simbólicos, ou falso se não existir.
// WHY o Stat só confere que o caminho existe; a checagem de pasta do vault fica em relativoAoVault.
func resolveCaminho(p string) (string, bool) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", false
	}
	res, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", false
	}
	if _, err := os.Stat(res); err != nil {
		return "", false
	}
	return res, true
}

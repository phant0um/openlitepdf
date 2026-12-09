package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"openlitepdf/internal/anotacoes"
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/vault"
)

// citeDeps reúne o que o cite recebe de fora. Só a abertura do documento: a citação não grava
// nada, então não há Saver nem relógio. WHY injetável: o teste passa o engine fake e prova o
// fluxo sem PDFium.
type citeDeps struct {
	open openFunc
	// id calcula o ID curto de uma chave (AC11.8). Nil vira domain.IDCurto; o teste injeta uma
	// função que colide para provar a ambiguidade sem precisar de duas chaves de mesmo prefixo.
	id func(string) string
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
// WHY a CLI importa internal/vault só para Relativo: o cálculo do caminho relativo (resolve symlinks
// dos dois lados, fora do vault cai no simples) tem uma única implementação. Acha, a descoberta do
// vault por subida de diretórios, continua só na UI, porque a CLI não adivinha vault.
func citeCommand(deps citeDeps) Command {
	var o citeOpts
	return Command{
		Name:  "cite",
		Usage: "copia o texto sob quads ou de uma anotação como citação Markdown",
		Flags: func(fs *flag.FlagSet) {
			fs.IntVar(&o.page, "page", pageNaoInformada, "página do trecho, 1-based (com --quads)")
			fs.StringVar(&o.quads, "quads", "", "coordenadas x1,y1,... em pontos, 8 valores por quad")
			fs.StringVar(&o.annot, "annot", "", "chave ou ID curto de uma anotação, no lugar de --page e --quads")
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
		c, err = trechoDeAnotacao(doc, n, o.annot, deps.idCurto())
	} else {
		c, err = trechoDeQuads(doc, n, o.page, o.quads)
	}
	if err != nil {
		return err
	}

	c.Arquivo = filepath.Base(pdf)
	c.Formato = formato
	if formato == domain.FormatoObsidian {
		// HOW: só calcula o link quando há um vault e ele é pasta. WHY a guarda fica aqui e não em
		// vault.Relativo: vault vazio resolveria para o diretório atual, e um arquivo com nome de
		// vault não é vault; ambos caem no formato simples sem tocar no PDF.
		if o.vault != "" && vaultEhPasta(o.vault) {
			c.Alvo, _ = vault.Relativo(o.vault, pdf)
		}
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

// idCurto devolve a função de ID curto: a injetada, se houver, ou a real do domínio.
// WHY o fallback aqui e não no construtor: o citeDeps de produção fica com zero valor e o teste
// só preenche o campo quando precisa.
func (d citeDeps) idCurto() func(string) string {
	if d.id != nil {
		return d.id
	}
	return domain.IDCurto
}

// trechoDeAnotacao acha a anotação pelo argumento do --annot (chave canônica ou ID curto de 8 hex,
// AC10.5) e pega o texto e o comentário dela. A chave é a forma canônica (domain.Canonical), a
// mesma que o painel e o export usam.
// WHY reusar anotacoes.Linhas: a ordem, o teto e o trecho já estão montados lá; refazer aqui
// daria dois jeitos de achar a mesma anotação.
func trechoDeAnotacao(doc engine.Engine, n int, arg string, id func(string) string) (domain.Citacao, error) {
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
	// HOW: CasaAnotacoes devolve todas as linhas que o argumento identifica. Zero é "não achei" e
	// mais de uma é ambiguidade; as duas saem com exit 2, mas a mensagem é outra, para a pessoa
	// saber se erra o ID ou se precisa da chave inteira.
	achadas := domain.CasaAnotacoes(rows, arg, id)
	switch len(achadas) {
	case 0:
		return domain.Citacao{}, usageError("cite", "não há anotação com essa chave ou ID neste PDF")
	case 1:
		r := achadas[0]
		return domain.Citacao{Trecho: r.Texto, Nota: r.Comment, Pagina: r.Page}, nil
	}
	// WHY recusar em vez de pegar a primeira: escolher uma Anotação no escuro cola a citação
	// errada no documento. Com a chave inteira o usuário desambigua sem mudar nada no PDF.
	return domain.Citacao{}, usageError("cite", "o ID curto é ambíguo: mais de uma anotação tem esse ID; use a chave completa do export")
}

// vaultEhPasta diz se o caminho do --vault existe e é diretório. WHY esta guarda é da CLI e não de
// vault.Relativo: o contrato de cite exige pasta (um arquivo com nome de vault não é vault), e a
// exportação não exige. O Relativo só calcula o caminho; quem decide o que é vault válido é o comando.
func vaultEhPasta(caminho string) bool {
	st, err := os.Stat(caminho)
	return err == nil && st.IsDir()
}

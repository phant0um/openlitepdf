package cli

import (
	"context"
	"errors"
	"flag"
	"path/filepath"
	"strings"
	"time"

	"openlitepdf/internal/anotacoes"
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// exportDeps reúne o que o export-annots recebe de fora. open abre o PDF e now fixa a data do
// frontmatter (AC11.6).
//
// WHY relógio injetado: sem ele o golden mudaria a cada dia e o teste não provaria nada sobre o
// conteúdo. Com ele, o teste fixa o instante e compara o arquivo byte a byte.
type exportDeps struct {
	open openFunc
	now  func() time.Time
}

// exportCommand monta o subcomando export-annots: devolve em stdout o Markdown das Anotações
// (AC11.1 a AC11.6). A CLI não grava arquivo de export; quem grava é a UI, no diálogo de salvar.
//
// WHY o formato é validado antes de abrir o PDF: um --format errado ou um obsidian sem --vault é
// erro de uso, e o usuário deve ver isso mesmo que o PDF nem exista.
func exportCommand(deps exportDeps) Command {
	var formato, vault *string
	return Command{
		Name:  "export-annots",
		Usage: "exporta as anotações do PDF como Markdown (stdout)",
		Flags: func(fs *flag.FlagSet) {
			formato = fs.String("format", "simple", "simple ou obsidian")
			vault = fs.String("vault", "", "pasta do vault Obsidian (só com --format obsidian)")
		},
		Run: func(ctx context.Context, env Env, args []string) error {
			if len(args) != 1 {
				return usageError("export-annots", "informe um PDF: export-annots <pdf> [--format simple|obsidian --vault DIR]")
			}
			if *formato != "simple" && *formato != "obsidian" {
				return usageError("export-annots", "formato desconhecido: "+*formato+" (use simple ou obsidian)")
			}
			// WHY resolver o vault antes de abrir: o caminho é entrada do usuário, então um vault que não
			// existe é erro de uso (exit 2), não falha do motor.
			var vaultReal string
			if *formato == "obsidian" {
				if *vault == "" {
					return usageError("export-annots", "--format obsidian exige --vault DIR")
				}
				v, err := filepath.EvalSymlinks(*vault)
				if err != nil {
					return usageError("export-annots", "vault inacessível: "+*vault)
				}
				vaultReal = v
			}

			doc, err := deps.open(ctx, args[0])
			if err != nil {
				return err
			}
			defer func() { _ = doc.Close() }()

			n, err := doc.PageCount()
			if err != nil {
				return err
			}
			// WHY ler as páginas antes de anotacoes.Linhas: a montagem precisa da MediaBox e da
			// rotação de cada uma para girar o retângulo (ParaVisual), e o motor não entrega isso sozinho.
			paginas := make([]engine.PageInfo, 0, n)
			for p := 1; p <= n; p++ {
				pi, err := doc.PageInfo(p)
				if err != nil {
					return err
				}
				paginas = append(paginas, pi)
			}

			// Pendentes ficam vazias: o export lê só o que está gravado no arquivo.
			linhas, err := anotacoes.Linhas(doc, paginas, nil)
			cortou := false
			if errors.Is(err, engine.ErrAnnotsTruncated) {
				// WHY aviso em stderr e exit 0: a lista parcial é um export útil, e o corte já fica
				// escrito no corpo do .md (ExportaAnotacoes). O stderr é para quem roda a CLI agora.
				cortou = true
				env.WriteErr("aviso: " + err.Error() + " (10.000 anotações); o restante não entrou no export\n")
			} else if err != nil {
				return err
			}

			meta := domain.MetaExporta{
				Fonte:     filepath.Base(args[0]),
				Paginas:   n,
				Exportado: deps.now().UTC().Format(time.RFC3339),
			}
			if *formato == "obsidian" {
				rel, dentro := relVault(args[0], vaultReal)
				if dentro {
					meta.RelVault = rel
				} else {
					// WHY cai no simples e avisa, como o AC10.2: o PDF fora do vault não tem link válido.
					env.WriteErr("aviso: o PDF está fora de " + *vault + "; saiu no formato simples\n")
				}
			}
			env.WriteOut(domain.ExportaAnotacoes(meta, linhas, cortou))
			return nil
		},
	}
}

// relVault calcula o caminho do PDF relativo ao vault, em barras "/", com os links resolvidos dos
// dois lados. Devolve false quando o PDF cai fora do vault.
//
// WHY EvalSymlinks nos dois: sem ele um link simbólico dentro do vault apontando para fora passaria
// como "dentro" e o wikilink quebraria. A CLI é headless e não importa internal/vault, então a regra
// fica aqui, mais simples que a da UI (AC10.7), mas com o mesmo critério de link.
func relVault(pdf, vaultReal string) (string, bool) {
	pdfReal, err := filepath.EvalSymlinks(pdf)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(vaultReal, pdfReal)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

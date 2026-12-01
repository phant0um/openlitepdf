package cli

import (
	"context"
	"flag"
	"fmt"
	"strconv"
	"strings"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/store"
	"openlitepdf/internal/worker"
)

// saverFunc monta o Saver do save. WHY injetável: em produção o Saver leva o writer real
// (processo filho sob sandbox) e o Inspector pdfium; o teste unitário passa um Saver fake e
// prova o fluxo sem processo nem PDFium.
type saverFunc func(allowDuplicate bool) (store.Saver, error)

// annotDeps reúne o que o annotate recebe de fora. open lê a MediaBox para validar os quads
// antes de qualquer gravação, newSaver monta o Saver, e now fixa a data do pedido.
type annotDeps struct {
	open     openFunc
	newSaver saverFunc
	now      func() time.Time
}

// annotResultJSON é a forma do --json. Os nomes são o contrato de quem roda a CLI em script.
type annotResultJSON struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	Backup    string `json:"backup"`
	Rewritten bool   `json:"rewritten"`
	Duplicate bool   `json:"duplicate"`
}

// annotateCommand monta o subcomando annotate: grava uma marca no PDF pelo núcleo de save (AC4.1 a AC4.16).
//
// WHY o fluxo é esse: a validação roda antes do Saver, porque o Saver cria o backup antes do
// worker, e um erro de quad depois do backup deixaria um arquivo de backup por nada (AC4.9).
func annotateCommand(deps annotDeps) Command {
	var page *int
	var typ, quads, text *string
	var rewrite, force, allowDup *bool
	return Command{
		Name:  "annotate",
		Usage: "grava uma anotação (highlight, underline ou note) no PDF, de forma incremental",
		Flags: func(fs *flag.FlagSet) {
			page = fs.Int("page", 1, "página onde a anotação vai")
			typ = fs.String("type", "", "tipo: highlight, underline ou note")
			quads = fs.String("quads", "", "coordenadas x1,y1,... em pontos, 8 valores por quad")
			text = fs.String("text", "", "texto da nota (só com --type note)")
			rewrite = fs.Bool("rewrite", false, "reescreve PDF anterior a 1.4 (cria backup antes)")
			force = fs.Bool("force", false, "aceita reescrever PDF assinado; exige --rewrite")
			allowDup = fs.Bool("allow-duplicate", false, "grava mesmo se a mesma anotação já está visível")
		},
		Run: func(ctx context.Context, env Env, args []string) error {
			if len(args) != 1 {
				return usageError("annotate", "informe um PDF: annotate <pdf> --page N --type T --quads Q [--text X]")
			}
			// WHY recusar --force sem --rewrite: sem a recusa a flag seria ignorada em silêncio, e
			// numa CLI de segurança o usuário acharia que a assinatura estava liberada. (Fecha o achado da T036.)
			if *force && !*rewrite {
				return usageError("annotate", "--force só vale junto com --rewrite")
			}

			// Forma do pedido pela regra do worker (tipo, texto, página, data). Erro sem sentinela
			// do catálogo vira uso, porque é entrada do usuário e não falha de execução.
			q, err := parseQuadList(*quads)
			if err != nil {
				return usageError("annotate", err.Error())
			}
			req, err := normalizaPedido(*page, *typ, q, *text, deps.now(), *rewrite, *force)
			if err != nil {
				return comoUso("annotate", err)
			}

			// WHY abrir antes do sha: o opener já devolve o erro de caminho (arquivo inexistente,
			// pasta, FIFO) com exit 2. Depois o sha é lido do mesmo caminho, na abertura (openSHA).
			doc, err := deps.open(ctx, args[0])
			if err != nil {
				return err
			}
			openSHA, err := store.FileSHA256(args[0])
			if err != nil {
				_ = doc.Close()
				return err
			}
			// WHY fechar antes do Save: o Inspector do Saver abre o documento de novo, e o motor
			// não precisa de dois documentos vivos ao mesmo tempo.
			err = validaGeometria(doc, req)
			_ = doc.Close()
			if err != nil {
				return err
			}

			saver, err := deps.newSaver(*allowDup)
			if err != nil {
				return err
			}
			res, err := saver.Save(ctx, args[0], openSHA, req)
			if err != nil {
				return err
			}
			return mostraResultadoAnnotate(env, res, *force)
		},
	}
}

// normalizaPedido monta o pedido do worker e valida a forma pela regra dele (worker.Normalize).
// WHY a data vem do relógio injetado e no formato D:YYYYMMDDHHmmSSZ: o worker recusa qualquer
// outra forma, e o teste fixa o instante para comparar o /M.
func normalizaPedido(page int, typ string, quads []float64, text string, agora time.Time, rewrite, force bool) (worker.Request, error) {
	req := worker.Request{
		Page:    page,
		Type:    typ,
		Quads:   quads,
		Text:    text,
		Date:    agora.UTC().Format("D:20060102150405Z"),
		Rewrite: rewrite,
		Force:   force,
	}
	norm, _, err := worker.Normalize(req)
	return norm, err
}

// validaGeometria confere página e quads contra o documento, com a MediaBox real. Usa
// domain.ParseQuads, a mesma função que o worker e o dedup usam, então o limite é um só.
// WHY antes do Saver: quad fora da MediaBox deve dar exit 2 sem criar backup (AC4.9).
func validaGeometria(doc engine.Engine, req worker.Request) error {
	n, err := doc.PageCount()
	if err != nil {
		return err
	}
	if req.Page > n {
		return fmt.Errorf("%w: página %d de %d", domain.ErrPageRange, req.Page, n)
	}
	pi, err := doc.PageInfo(req.Page)
	if err != nil {
		return err
	}
	_, err = domain.ParseQuads(req.Quads, pi.MediaBox)
	return err
}

// parseQuadList lê "x1,y1,..." para floats. A contagem, a finitude e o teto ficam com
// domain.ParseQuads; aqui só se confere a forma do texto. NaN e Inf passam o ParseFloat e
// caem na finitude do domínio, o que dá o erro do catálogo, e não um erro de parse.
func parseQuadList(s string) ([]float64, error) {
	if s == "" {
		return nil, nil
	}
	partes := strings.Split(s, ",")
	out := make([]float64, 0, len(partes))
	for _, p := range partes {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return nil, fmt.Errorf("coordenada de quad inválida: %q", p)
		}
		out = append(out, v)
	}
	return out, nil
}

// comoUso garante exit 2 para erro de validação do pedido. WHY: alguns erros do worker não têm
// sentinela (ex.: texto só vale para nota), e o catálogo os classificaria como falha interna
// (exit 1). Erro que o catálogo já mapeia para uso passa intacto, com a causa do catálogo.
func comoUso(cmd string, err error) error {
	if domain.Classify(err).Exit == domain.ExitUsage {
		return err
	}
	return usageError(cmd, err.Error())
}

// mostraResultadoAnnotate imprime o resultado. Aviso vai para o stderr e o stdout fica para o
// resultado. Em duplicata nada é gravado, então o stdout sai vazio e o aviso diz o motivo.
//
// WHY o aviso de assinatura é genérico: o Result não diz se o PDF era assinado. Mas o worker só
// reescreve assinado com Force, então Rewritten com --force pode ter invalidado uma assinatura,
// e Rewritten sem --force é PDF antigo sem assinatura (com assinatura o worker já teria recusado).
func mostraResultadoAnnotate(env Env, res store.Result, force bool) error {
	if env.JSON {
		if err := env.WriteJSON(annotResultJSON{
			Path:      res.Canonical,
			SHA256:    res.SHA256,
			Backup:    res.Backup,
			Rewritten: res.Rewritten,
			Duplicate: res.Duplicate,
		}); err != nil {
			return err
		}
	}
	switch {
	case res.Duplicate:
		// AC4.15: a segunda marca igual sai com 0 e avisa, sem gravar nada.
		env.WriteErr("aviso: a anotação já existe nesta página; nada foi gravado. Use --allow-duplicate para gravar mesmo assim.\n")
	case res.Rewritten:
		env.WriteErr("aviso: o PDF foi reescrito por inteiro (versão anterior a 1.4); o original está no backup " + res.Backup + "\n")
		if force {
			env.WriteErr("aviso: se o PDF tinha assinatura digital, ela foi invalidada.\n")
		}
	}
	if !env.JSON && !res.Duplicate {
		env.WriteOut("anotação gravada em " + res.Canonical + "\n")
	}
	return nil
}

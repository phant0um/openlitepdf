package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// outlineJSON é um item do sumário. Children nunca é nil: sai [] e não null, para o
// consumidor do JSON não precisar tratar dois casos.
type outlineJSON struct {
	Title    string        `json:"title"`
	Page     int           `json:"page"`
	Children []outlineJSON `json:"children"`
}

// annotJSON é uma anotação lida da página. Quads sai só para Highlight e Underline, que
// usam QuadPoints na chave de duplicata (ADR 0005); as outras usam só o rect.
type annotJSON struct {
	Page     int          `json:"page"`
	Subtype  string       `json:"subtype"`
	Rect     [4]float64   `json:"rect"`
	Quads    [][8]float64 `json:"quads,omitempty"`
	Contents string       `json:"contents"`
}

// infoJSON é a forma do --json. Annotations é ponteiro para que --annots sem anotações
// saia como [] e não some do objeto: ausência e lista vazia significam coisas diferentes.
type infoJSON struct {
	Pages       int           `json:"pages"`
	Outline     []outlineJSON `json:"outline"`
	Annotations *[]annotJSON  `json:"annotations,omitempty"`
}

// infoCommand monta o subcomando info: número de páginas e sumário (AC2.1, AC2.2), e as
// anotações com --annots (AC5.1).
func infoCommand(open openFunc) Command {
	var annots *bool
	return Command{
		Name:  "info",
		Usage: "número de páginas, sumário e (com --annots) anotações",
		Flags: func(fs *flag.FlagSet) {
			annots = fs.Bool("annots", false, "lista as anotações de todas as páginas")
		},
		Run: func(ctx context.Context, env Env, args []string) error {
			if len(args) != 1 {
				return usageError("info", "informe um PDF: info <pdf> [--json] [--annots]")
			}
			doc, err := open(ctx, args[0])
			if err != nil {
				return err
			}
			defer func() { _ = doc.Close() }()

			n, err := doc.PageCount()
			if err != nil {
				return err
			}
			items, err := doc.Outline()
			if err := tolerarAviso(env, err, engine.ErrOutlineTruncated); err != nil {
				return err
			}

			var anots *[]annotJSON
			if *annots {
				lista := []annotJSON{}
				for p := 1; p <= n; p++ {
					as, err := doc.Annotations(p)
					if err := tolerarAviso(env, err, engine.ErrAnnotsTruncated); err != nil {
						return err
					}
					for _, a := range as {
						lista = append(lista, annotParaJSON(a))
					}
				}
				anots = &lista
			}

			if env.JSON {
				return env.WriteJSON(infoJSON{Pages: n, Outline: sumarioJSON(items), Annotations: anots})
			}
			env.WriteOut(infoTexto(n, items, anots))
			return nil
		},
	}
}

// tolerarAviso separa aviso de falha. Os sentinelas *Truncated significam que o motor
// devolveu a lista parcial junto com o erro; a lista parcial ainda é útil e a falha
// fatal não. WHY o aviso vai para stderr e não some: quem lê o JSON precisa saber que a
// lista está cortada no teto.
func tolerarAviso(env Env, err error, aviso error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, aviso) {
		env.WriteErr("aviso: " + err.Error() + "\n")
		return nil
	}
	return err
}

// sumarioJSON converte o sumário do motor para o formato do JSON, recursivo. Nunca
// devolve nil: sem sumário sai lista vazia.
func sumarioJSON(items []engine.OutlineItem) []outlineJSON {
	out := make([]outlineJSON, 0, len(items))
	for _, it := range items {
		out = append(out, outlineJSON{Title: it.Title, Page: it.Page, Children: sumarioJSON(it.Children)})
	}
	return out
}

// annotParaJSON converte uma anotação do motor. Quads só vai para Highlight e Underline,
// que são as duas que o ADR 0005 compara pelos QuadPoints.
func annotParaJSON(a engine.AnnotInfo) annotJSON {
	j := annotJSON{
		Page:     a.Page,
		Subtype:  a.Subtype,
		Rect:     [4]float64{a.Rect.X0, a.Rect.Y0, a.Rect.X1, a.Rect.Y1},
		Contents: a.Contents,
	}
	if a.Subtype == "Highlight" || a.Subtype == "Underline" {
		for _, q := range a.Quads {
			j.Quads = append(j.Quads, q)
		}
	}
	return j
}

// infoTexto monta a saída legível. O texto passa por WriteOut no comando, então um título
// com ESC ou bidi sai sanitizado (AC7.4); aqui só se monta a string.
func infoTexto(n int, items []engine.OutlineItem, anots *[]annotJSON) string {
	var b strings.Builder
	fmt.Fprintf(&b, "páginas: %d\n", n)
	if len(items) == 0 {
		b.WriteString("sumário: nenhum\n")
	} else {
		b.WriteString("sumário:\n")
		sumarioTexto(&b, items, 1)
	}
	if anots != nil {
		fmt.Fprintf(&b, "anotações: %d\n", len(*anots))
		for _, a := range *anots {
			// WHY SingleLine: o subtipo vem do PDF hostil; sem sanitizar, quebra de linha forjada
			// monta linhas falsas no relatório (F-18).
			fmt.Fprintf(&b, "  página %d: %s\n", a.Page, domain.Sanitize(a.Subtype, domain.SingleLine))
		}
	}
	return b.String()
}

// sumarioTexto indenta cada nível do sumário. A profundidade vira espaço, não número,
// para a leitura humana não precisar contar colchetes.
func sumarioTexto(b *strings.Builder, items []engine.OutlineItem, nivel int) {
	for _, it := range items {
		// WHY SingleLine: título de bookmark vem do PDF hostil; MultiLine deixaria um \n forjado
		// virar uma linha de sumário falsa (F-18).
		fmt.Fprintf(b, "%s%s (página %d)\n", strings.Repeat("  ", nivel), domain.Sanitize(it.Title, domain.SingleLine), it.Page)
		sumarioTexto(b, it.Children, nivel+1)
	}
}

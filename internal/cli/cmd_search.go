package cli

import (
	"context"
	"fmt"
	"strings"

	"openlitepdf/internal/engine"
)

// searchJSON é o formato de testdata/golden/search.json, sem o campo derivation (que é
// só documentação do golden). Os rects vêm como [x0,y0,x1,y1], o mesmo formato do golden.
//
// Desvio do AC3.1: a spec fala em QuadPoints, mas o golden que ela manda comparar usa
// retângulos por ocorrência. Segue o golden, porque é ele que o teste compara.
type searchJSON struct {
	Version int             `json:"version"`
	Query   string          `json:"query"`
	Hits    []searchHitJSON `json:"hits"`
}

type searchHitJSON struct {
	Page  int          `json:"page"`
	Rects [][4]float64 `json:"rects"`
}

// searchCommand monta o subcomando search (AC3.1 a AC3.3). A busca ignora caixa no motor
// (AC3.2), então a CLI não normaliza o termo: a regra fica num lugar só.
func searchCommand(open openFunc) Command {
	return Command{
		Name:  "search",
		Usage: "acha um termo e lista página e retângulo de cada ocorrência",
		Run: func(ctx context.Context, env Env, args []string) error {
			if len(args) != 2 {
				return usageError("search", "informe o PDF e o termo: search <pdf> <termo> [--json]")
			}
			doc, err := open(ctx, args[0])
			if err != nil {
				return err
			}
			defer func() { _ = doc.Close() }()

			hits, err := doc.Search(ctx, args[1])
			if err := tolerarAviso(env, err, engine.ErrSearchTruncated); err != nil {
				return err
			}

			if env.JSON {
				// WHY make e não nil: um termo ausente tem que sair como [] e não como null
				// (AC3.3). Um consumidor que itera sobre null quebra.
				out := searchJSON{Version: 1, Query: args[1], Hits: make([]searchHitJSON, 0, len(hits))}
				for _, h := range hits {
					hj := searchHitJSON{Page: h.Page, Rects: make([][4]float64, 0, len(h.Rects))}
					for _, r := range h.Rects {
						hj.Rects = append(hj.Rects, [4]float64{r.X0, r.Y0, r.X1, r.Y1})
					}
					out.Hits = append(out.Hits, hj)
				}
				return env.WriteJSON(out)
			}

			if len(hits) == 0 {
				env.WriteOut("nenhuma ocorrência\n")
				return nil
			}
			var b strings.Builder
			for _, h := range hits {
				for _, r := range h.Rects {
					fmt.Fprintf(&b, "página %d: %g %g %g %g\n", h.Page, r.X0, r.Y0, r.X1, r.Y1)
				}
			}
			env.WriteOut(b.String())
			return nil
		},
	}
}

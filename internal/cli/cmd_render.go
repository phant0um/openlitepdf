package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"math"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// pdfPorPolegada converte dpi em fator de escala do motor. O motor mede em pontos (1 pt =
// 1/72 polegada), então 144 dpi são escala 2 (o golden basic-p1 do AC1.2 usa escala 2).
const pdfPorPolegada = 72.0

// dpiPadrao é a resolução padrão do render, usada também para decidir de quem é a culpa de
// um erro de tamanho (ver culpaDoDPI).
const dpiPadrao = 144.0

// culpaDoDPI diz se o erro de tamanho vem do --dpi do usuário e não da página.
//
// HOW: a mesma página no dpi padrão cabe no teto de 64 MP? Se cabe, foi o --dpi pedido que
// estourou, e isso é uso inválido (AC2.4, exit 2). Se nem no padrão cabe, a página é que é
// grande demais (AC6.1, exit 1), qualquer que seja o --dpi.
// WHY não só "dpi > padrão": uma página hostil gigante pedida a 200 dpi sairia como erro de
// uso, e o usuário iria mexer no --dpi quando o problema é o arquivo.
// A rotação não entra na conta porque troca largura por altura e o produto fica igual.
func culpaDoDPI(doc engine.Engine, page int, dpi float64) bool {
	if dpi <= dpiPadrao {
		return false
	}
	info, err := doc.PageInfo(page)
	if err != nil {
		return false
	}
	escala := dpiPadrao / pdfPorPolegada
	w := math.Ceil(math.Abs(info.MediaBox.X1-info.MediaBox.X0) * escala)
	h := math.Ceil(math.Abs(info.MediaBox.Y1-info.MediaBox.Y0) * escala)
	// WHY o teto antes do int64: um MediaBox absurdo daria float acima do int64, e a conversão
	// em Go não falha, só devolve lixo. Acima de MaxInt32 já é página grande demais.
	if w > math.MaxInt32 || h > math.MaxInt32 {
		return false
	}
	return domain.CheckRenderSize(int64(w), int64(h)) == nil
}

// renderCommand monta o subcomando render: uma página em PNG, só no stdout (AC1.1).
//
// Padrões: --page 1 e --dpi 144. A spec não proíbe o padrão de página (AC1.1 só mostra o
// caso com --page 1), e 144 dpi é a resolução do golden basic-p1 (AC1.2). Assim
// `render arquivo.pdf` já devolve a primeira página legível.
func renderCommand(open openFunc) Command {
	var page *int
	var dpi *float64
	return Command{
		Name:  "render",
		Usage: "gera o PNG de uma página no stdout",
		Flags: func(fs *flag.FlagSet) {
			page = fs.Int("page", 1, "página, de 1 até o total")
			dpi = fs.Float64("dpi", 144, "resolução em pontos por polegada")
		},
		Run: func(ctx context.Context, env Env, args []string) error {
			if len(args) != 1 {
				return usageError("render", "informe um PDF e só um: render <pdf> [--page N] [--dpi D]")
			}
			// WHY recusar antes de abrir: NaN, infinito e zero não viram escala. Negativo
			// deixaria o motor com tamanho sem sentido, e o erro sairia longe da causa.
			if math.IsNaN(*dpi) || math.IsInf(*dpi, 0) || *dpi <= 0 {
				return usageError("render", fmt.Sprintf("valor inválido para --dpi: %v", *dpi))
			}

			doc, err := open(ctx, args[0])
			if err != nil {
				return err
			}
			defer func() { _ = doc.Close() }()

			// Página validada contra PageCount antes de qualquer render (AC2.3): página 0 ou
			// N+1 sai com 2 e o motor nunca é chamado para ela.
			n, err := doc.PageCount()
			if err != nil {
				return err
			}
			if *page < 1 || *page > n {
				return fmt.Errorf("%w: página %d de %d", domain.ErrPageRange, *page, n)
			}

			// WHY Annotations true: o AC5.2 pede que o render desenhe as anotações existentes,
			// e o golden do AC1.2 foi feito com elas ligadas.
			img, err := doc.RenderPage(ctx, *page, engine.RenderOptions{Scale: *dpi / pdfPorPolegada, Annotations: true})
			if err != nil {
				// AC2.4 pede exit 2 para --dpi 100000, mas AC6.1 pede exit 1 para página gigante
				// hostil. Os dois chegam como o mesmo erro de tamanho, então culpaDoDPI decide
				// pela causa. Nada foi escrito no stdout em nenhum dos dois casos.
				if culpaDoDPI(doc, *page, *dpi) && (errors.Is(err, domain.ErrPageTooLarge) || errors.Is(err, domain.ErrRenderSize)) {
					return usageError("render", fmt.Sprintf("--dpi %g gera imagem acima do limite de 64 megapixels nesta página", *dpi))
				}
				return err
			}

			// WHY codificar num buffer antes de escrever: se a codificação falhar no meio, o
			// stdout ficaria com PNG truncado, que um script leria como imagem válida.
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				return fmt.Errorf("codificar PNG: %w", err)
			}
			// WHY Stdout direto e não WriteOut: WriteOut sanitiza C0/C1/bidi, e o PNG é binário.
			// Sanitizar corromperia os bytes da imagem.
			_, err = env.Stdout.Write(buf.Bytes())
			return err
		},
	}
}

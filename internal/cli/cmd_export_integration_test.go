//go:build integration

package cli

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"openlitepdf/internal/domain"
)

// atualizaGoldenExport regrava testdata/golden/export-annots.md com a saída atual. WHY uma flag
// explícita e não regravar sempre: um golden que se regrava sozinho aprova qualquer saída, e
// o arquivo gerado precisa de revisão humana antes de virar referência.
var atualizaGoldenExport = flag.Bool("update-golden-export", false, "regrava testdata/golden/export-annots.md com a saída atual (depois revisar)")

// quadDoTextoDaPagina devolve, no formato de --quads, o retângulo de uma ocorrência de texto
// real da página. WHY Search e não coordenadas fixas: um quad que não cai sobre letra dá
// "Trecho indisponível" e o golden não exercitaria o trecho. O motor diz onde estão as letras
// (SearchHit.Rects), então o teste não adivinha posição. A ordem dos 8 valores segue
// quadsValidos (topo-esquerda, topo-direita, base-esquerda, base-direita).
func quadDoTextoDaPagina(t *testing.T, p int, pdf string) string {
	t.Helper()
	eng, err := openDocument(context.Background(), pdf)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = eng.Close() }()
	// WHY "pagina": é o texto que testdata/gen/fixtures.go põe em todas as páginas de basic.pdf
	// ("pagina 1", "termo-conhecido na pagina 2", "pagina 3"). Uma busca sem hit na página dá erro.
	hits, err := eng.Search(context.Background(), "pagina")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hits {
		if h.Page != p || len(h.Rects) == 0 {
			continue
		}
		r := h.Rects[0]
		vals := []float64{r.X0, r.Y1, r.X1, r.Y1, r.X0, r.Y0, r.X1, r.Y0}
		partes := make([]string, len(vals))
		for i, v := range vals {
			partes[i] = strconv.FormatFloat(v, 'f', -1, 64)
		}
		return strings.Join(partes, ",")
	}
	t.Fatalf("nenhuma ocorrência de texto na página %d de basic.pdf: sem quad para o teste", p)
	return ""
}

// TestIntegExportAnotacoesGolden cobre AC11.1: o teste copia basic.pdf para um diretório novo,
// anota com o próprio comando annotate (highlight na página 1, sublinhado na 2, nota na 3), exporta
// e compara com o golden. Sem fixture feita à mão: o arquivo anotado é produzido pelo binário real.
//
// WHY anota pelo binário e não pela função: o writer real é processo filho (Supervisor), e o worker
// só existe no binário com a tag integration. Por isso a anotação roda por anRoda, e o export
// roda in-process com openDocument, como o comando faria.
func TestIntegExportAnotacoesGolden(t *testing.T) {
	bin, home := anConstroiBin(t), t.TempDir()
	fonte := fixture(t, "basic.pdf")
	doc := filepath.Join(t.TempDir(), "basic.pdf")
	dados, err := os.ReadFile(fonte)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(doc, dados, 0o600); err != nil {
		t.Fatal(err)
	}

	// Os quads de realce e sublinhado vêm do texto real da página (ver quadDoTextoDaPagina).
	// A nota só precisa de um quad válido: o texto dela não entra no trecho.
	quadRealce := quadDoTextoDaPagina(t, 1, fonte)
	quadSublinhado := quadDoTextoDaPagina(t, 2, fonte)
	pedidos := [][]string{
		{"--page", "1", "--type", "highlight", "--quads", quadRealce},
		{"--page", "2", "--type", "underline", "--quads", quadSublinhado},
		{"--page", "3", "--type", "note", "--text", "revisar", "--quads", anQuads},
	}
	for _, p := range pedidos {
		args := append([]string{"annotate", doc}, p...)
		if code, _, errb := anRoda(t, bin, home, nil, args...); code != 0 {
			t.Fatalf("annotate exit %d: %s", code, errb)
		}
	}

	var out, errb bytes.Buffer
	cmd := exportCommand(exportDeps{open: openDocument, now: relogioFixo})
	code := dispatch(context.Background(), newRegistry(cmd), []string{"export-annots", doc}, &out, &errb)
	if code != 0 {
		t.Fatalf("export-annots exit %d: %s", code, errb.String())
	}

	// Asserção explícita: realce e sublinhado precisam de trecho real. Quad fora do texto cai em
	// ExcerptUnavailable, e este teste reprova (negativo plantado: quads fixos fora do texto).
	secoes := strings.Split(out.String(), "\n## ")
	if len(secoes) != 4 {
		t.Fatalf("esperadas 3 seções de anotação, veio %d:\n%s", len(secoes)-1, out.String())
	}
	for _, sec := range secoes[1:] {
		if !strings.Contains(sec, "· Realce") && !strings.Contains(sec, "· Sublinhado") {
			continue
		}
		if strings.Contains(sec, domain.ExcerptUnavailable) {
			t.Errorf("realce/sublinhado sem trecho (quad fora do texto):\n%s", sec)
		}
		if !strings.Contains(sec, "\n> ") {
			t.Errorf("seção de realce/sublinhado sem linha de citação:\n%s", sec)
		}
	}

	golden := fixture(t, filepath.Join("golden", "export-annots.md"))
	if *atualizaGoldenExport {
		if err := os.WriteFile(golden, out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("golden ausente: %v (gere com -update-golden-export e revise)", err)
	}
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatalf("export difere do golden:\n--- obtido ---\n%s\n--- golden ---\n%s", out.String(), want)
	}
}

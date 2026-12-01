//go:build integration

package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// WHY este pacote: depguard (.golangci.yml, regra pdfcpu-so-no-worker) proíbe import de pdfcpu
// fora de internal/worker. O teste de interop precisa do pdfcpu de verdade para ler o que o
// OpenLitePDF gravou, então mora aqui e não na CLI.

// ipNMRe é o formato do /NM pelo ADR 0005: "olp-" mais 32 hex da chave (domain.DedupKey), com
// sufixo "-N" opcional quando a página já tinha o rótulo (nm.go, escolheNM).
var ipNMRe = regexp.MustCompile(`^olp-[0-9a-f]{32}(-[0-9]+)?$`)

// ipEsperado é o que AC4.8 exige: os três tipos gravados na página 1 e nada mais. Ordenado,
// porque a comparação é por multiconjunto e a ordem de saída de cada leitor não é contrato.
var ipEsperado = []string{"1/highlight", "1/text", "1/underline"}

// ipAnotacao é a visão comum das duas leituras: página, subtipo e /NM. O info --json do PDFium
// não expõe /NM, então esse campo fica vazio do lado do PDFium e a comparação de /NM é só
// com o pdfcpu.
type ipAnotacao struct {
	Pagina  int
	Subtipo string
	NM      string
}

// ipChave reduz a anotação a "página/subtipo minúsculo". WHY minúsculo: o PDFium devolve
// "Highlight" e o pdfcpu também, mas o teste anterior da CLI já compara em EqualFold; a
// chave normaliza para não depender de caixa.
func ipChave(a ipAnotacao) string {
	return fmt.Sprintf("%d/%s", a.Pagina, strings.ToLower(a.Subtipo))
}

// ipVerifica é o comparador do AC4.8. Devolve erro se as duas leituras não concordam ou se
// a lista não é exatamente a esperada. WHY exigir o conjunto exato e não "contém": um PDF
// vazio ou uma lista truncada passaria num "contém" verde de graça.
func ipVerifica(pdfium, pdfcpu []ipAnotacao, contagemListagem int) error {
	kp := make([]string, 0, len(pdfium))
	for _, a := range pdfium {
		kp = append(kp, ipChave(a))
	}
	kc := make([]string, 0, len(pdfcpu))
	for _, a := range pdfcpu {
		kc = append(kc, ipChave(a))
	}
	slices.Sort(kp)
	slices.Sort(kc)

	if !slices.Equal(kp, ipEsperado) {
		return fmt.Errorf("PDFium viu %v, quer %v", kp, ipEsperado)
	}
	if !slices.Equal(kc, ipEsperado) {
		return fmt.Errorf("pdfcpu viu %v, quer %v", kc, ipEsperado)
	}
	// WHY esta checagem: é a linha "N annotations available" que o `pdfcpu annotations list`
	// imprime. Se ela divergir da lista que a API devolveu, a leitura do usuário mente.
	if contagemListagem != len(pdfcpu) {
		return fmt.Errorf("ListAnnotations diz %d, API devolveu %d", contagemListagem, len(pdfcpu))
	}
	nms := map[string]bool{}
	for _, a := range pdfcpu {
		if !ipNMRe.MatchString(a.NM) {
			return fmt.Errorf("/NM %q da página %d (%s) fora do padrão olp-<chave> do ADR 0005", a.NM, a.Pagina, a.Subtipo)
		}
		if nms[a.NM] {
			return fmt.Errorf("/NM %q repetido na mesma leitura", a.NM)
		}
		nms[a.NM] = true
	}
	return nil
}

// ipLe lê o arquivo pelos dois caminhos que o usuário usa: `info --annots --json` (PDFium,
// via binário real) e a API do pdfcpu que o `pdfcpu annotations list` chama.
func ipLe(t *testing.T, bin, home, path string) ([]ipAnotacao, []ipAnotacao, int, error) {
	t.Helper()

	// Caminho PDFium: binário real com HOME temporário, como a CLI faz no teste de annotate.
	cmd := exec.Command(bin, "info", path, "--annots", "--json")
	cmd.Env = append(os.Environ(), "HOME="+home)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return nil, nil, 0, fmt.Errorf("info --annots: %v: %s", err, errb.String())
	}
	var info struct {
		Annotations []struct {
			Page    int    `json:"page"`
			Subtype string `json:"subtype"`
		} `json:"annotations"`
	}
	if err := json.Unmarshal(out.Bytes(), &info); err != nil {
		return nil, nil, 0, fmt.Errorf("info não é JSON: %v", err)
	}
	var pdfium []ipAnotacao
	for _, a := range info.Annotations {
		pdfium = append(pdfium, ipAnotacao{Pagina: a.Page, Subtipo: a.Subtype})
	}

	// Caminho pdfcpu: mesmo par de chamadas do `pdfcpu annotations list` (api.Annotations +
	// pdfcpu.ListAnnotations). Selected pages nil = todas, como o comando sem -p.
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, 0, err
	}
	// WHY o descarte explícito: o arquivo é só de leitura, e um erro de Close não muda o veredito.
	defer func() { _ = f.Close() }()
	annots, err := api.Annotations(context.Background(), f, nil, nil)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("api.Annotations: %w", err)
	}
	contagem, _, err := pdfcpu.ListAnnotations(context.Background(), annots)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("ListAnnotations: %w", err)
	}
	var lista []ipAnotacao
	for pagina, pa := range annots {
		for tipo, anot := range pa {
			for _, r := range anot.Map {
				lista = append(lista, ipAnotacao{Pagina: pagina, Subtipo: model.AnnotTypeStrings[tipo], NM: r.ID()})
			}
		}
	}
	return pdfium, lista, contagem, nil
}

// ipCopia põe uma cópia do fixture num diretório novo. Nunca grava em testdata.
func ipCopia(t *testing.T) string {
	t.Helper()
	dados, err := os.ReadFile(filepath.Join("..", "..", "testdata", "basic.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "doc.pdf")
	if err := os.WriteFile(p, dados, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// ipGrava grava os três tipos pelo caminho de produção (o subcomando annotate do binário).
func ipGrava(t *testing.T, bin, home, doc string) {
	t.Helper()
	const quads = "72,700,200,700,72,688,200,688"
	pedidos := [][]string{
		{"--type", "highlight", "--quads", quads},
		{"--type", "underline", "--quads", quads},
		{"--type", "note", "--text", "oi", "--quads", quads},
	}
	for _, p := range pedidos {
		args := append([]string{"annotate", doc, "--page", "1"}, p...)
		cmd := exec.Command(bin, args...)
		cmd.Env = append(os.Environ(), "HOME="+home)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("annotate %v: %v\n%s", p, err, out)
		}
	}
}

// TestIntegInteropAnnotationsPdfiumEPdfcpu cobre AC4.8: o que o OpenLitePDF grava é lido igual
// pelo PDFium e pelo pdfcpu, com página, subtipo e /NM coerentes.
func TestIntegInteropAnnotationsPdfiumEPdfcpu(t *testing.T) {
	bin := buildBinario(t)
	home, doc := t.TempDir(), ipCopia(t)
	ipGrava(t, bin, home, doc)

	pdfium, lista, contagem, err := ipLe(t, bin, home, doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := ipVerifica(pdfium, lista, contagem); err != nil {
		t.Fatalf("interop reprovou: %v", err)
	}
}

// TestIntegInteropNegativoPlantado prova que o comparador reprova quando deve. WHY: sem este
// teste, o comparador poderia estar sempre verde e o positivo nunca provaria nada.
func TestIntegInteropNegativoPlantado(t *testing.T) {
	bin := buildBinario(t)

	t.Run("original sem anotação reprova", func(t *testing.T) {
		home, doc := t.TempDir(), ipCopia(t)
		pdfium, lista, contagem, err := ipLe(t, bin, home, doc)
		if err != nil {
			t.Fatal(err)
		}
		if ipVerifica(pdfium, lista, contagem) == nil {
			t.Fatal("comparador aprovou o basic.pdf sem nenhuma anotação")
		}
	})

	t.Run("lista sem uma anotação reprova", func(t *testing.T) {
		home, doc := t.TempDir(), ipCopia(t)
		ipGrava(t, bin, home, doc)
		pdfium, lista, _, err := ipLe(t, bin, home, doc)
		if err != nil {
			t.Fatal(err)
		}
		// Adultera só o lado pdfcpu, como uma leitura que perdeu uma anotação. A contagem
		// acompanha a lista truncada: o que se quer provar é a diferença de conjunto.
		truncada := slices.Clone(lista[:len(lista)-1])
		if ipVerifica(pdfium, truncada, len(truncada)) == nil {
			t.Fatal("comparador aprovou lista pdfcpu com uma anotação a menos")
		}
	})

	t.Run("/NM fora do padrão reprova", func(t *testing.T) {
		home, doc := t.TempDir(), ipCopia(t)
		ipGrava(t, bin, home, doc)
		pdfium, lista, contagem, err := ipLe(t, bin, home, doc)
		if err != nil {
			t.Fatal(err)
		}
		adulterada := slices.Clone(lista)
		adulterada[0].NM = "highlight-falso"
		if ipVerifica(pdfium, adulterada, contagem) == nil {
			t.Fatal("comparador aprovou /NM que não segue olp-<chave>")
		}
	})
}

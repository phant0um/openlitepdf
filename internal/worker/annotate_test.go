package worker

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"openlitepdf/internal/domain"
)

// basicPDF é o fixture de referência do spike (AC4.1). Caminho relativo ao pacote de teste.
const basicPDF = "../../testdata/basic.pdf"

// anotar roda Annotate com o basic.pdf de entrada e um temporário RDWR de saída, como o pai faz.
// Devolve o original em bytes, o caminho do temporário e o erro do núcleo.
func anotar(t *testing.T, req Request) ([]byte, string, error) {
	t.Helper()
	orig, err := os.ReadFile(basicPDF)
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(basicPDF)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()

	saida := filepath.Join(t.TempDir(), "saida.pdf")
	out, err := os.Create(saida)
	if err != nil {
		t.Fatal(err)
	}
	_, errAnnot := Annotate(in, out, req)
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return orig, saida, errAnnot
}

// anotacao é o que o teste lê de volta do PDF gravado, com o pdfcpu como leitor independente.
type anotacao struct {
	Subtype  string
	NM       string
	Contents string
}

// listarAnotacoes lê a página do arquivo com pdfcpu e devolve as anotações do /Annots.
func listarAnotacoes(t *testing.T, caminho string, page int) []anotacao {
	t.Helper()
	f, err := os.Open(caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	ctx := context.Background()
	// ReadAndValidate: PageDict só acha a página depois da validação preencher a árvore.
	rc, err := api.ReadAndValidate(ctx, f, model.NewDefaultConfiguration())
	if err != nil {
		t.Fatalf("pdfcpu não leu a saída: %v", err)
	}
	d, _, _, err := rc.PageDict(ctx, page, false)
	if err != nil {
		t.Fatalf("página %d: %v", page, err)
	}
	var lista []anotacao
	for _, o := range d.ArrayEntry("Annots") {
		dict, err := rc.DereferenceDict(o)
		if err != nil {
			t.Fatalf("anotação ilegível: %v", err)
		}
		a := anotacao{}
		if s := dict.NameEntry("Subtype"); s != nil {
			a.Subtype = *s
		}
		if s := dict.StringEntry("NM"); s != nil {
			a.NM = *s
		}
		if s := dict.StringEntry("Contents"); s != nil {
			a.Contents = textoPDF(*s)
		}
		lista = append(lista, a)
	}
	return lista
}

// textoPDF desfaz a codificação de texto do PDF. WHY: com BOM FE FF o texto é UTF-16BE,
// que é como o pdfcpu grava Contents; sem essa volta o teste compararia bytes, não letras.
func textoPDF(s string) string {
	if !strings.HasPrefix(s, "\xfe\xff") {
		return s
	}
	b := []byte(s[2:])
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		units = append(units, uint16(b[i])<<8|uint16(b[i+1]))
	}
	return string(utf16.Decode(units))
}

// verificaIncremental cobre AC4.3: o original é prefixo exato do resultado e há um %%EOF a mais.
func verificaIncremental(t *testing.T, orig []byte, caminho string) {
	t.Helper()
	after, err := os.ReadFile(caminho)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(after, orig) {
		t.Fatal("AC4.3: original não é prefixo exato do resultado")
	}
	if got, want := bytes.Count(after, []byte("%%EOF")), bytes.Count(orig, []byte("%%EOF"))+1; got != want {
		t.Fatalf("AC4.3: %%%%EOF: got %d, want %d", got, want)
	}
}

// quadAC41 é o quad do AC4.1 em basic.pdf, na página 1.
var quadAC41 = []float64{72, 700, 200, 700, 72, 688, 200, 688}

func TestAnnotate_Highlight(t *testing.T) {
	req := Request{Page: 1, Type: "highlight", Quads: quadAC41, Date: "D:20261117000000Z"}
	orig, saida, err := anotar(t, req)
	if err != nil {
		t.Fatalf("Annotate: %v", err)
	}
	verificaIncremental(t, orig, saida)

	lista := listarAnotacoes(t, saida, 1)
	esperado := domain.NMLabel(domain.KeyFields{Page: 1, Subtype: "Highlight", Coords: quadAC41})
	if len(lista) != 1 || lista[0].Subtype != "Highlight" || lista[0].NM != esperado {
		t.Fatalf("highlight: got %+v, want Highlight com NM %s", lista, esperado)
	}
}

func TestAnnotate_Underline(t *testing.T) {
	req := Request{Page: 1, Type: "underline", Quads: quadAC41, Date: "D:20261117000000Z"}
	orig, saida, err := anotar(t, req)
	if err != nil {
		t.Fatalf("Annotate: %v", err)
	}
	verificaIncremental(t, orig, saida)

	lista := listarAnotacoes(t, saida, 1)
	esperado := domain.NMLabel(domain.KeyFields{Page: 1, Subtype: "Underline", Coords: quadAC41})
	if len(lista) != 1 || lista[0].Subtype != "Underline" || lista[0].NM != esperado {
		t.Fatalf("underline: got %+v, want Underline com NM %s", lista, esperado)
	}
}

func TestAnnotate_Note(t *testing.T) {
	// A nota fica no canto superior esquerdo do primeiro quad, com lado de 20 pt (buildRenderer).
	req := Request{Page: 1, Type: "note", Quads: quadAC41, Text: "revisar", Date: "D:20261117000000Z"}
	orig, saida, err := anotar(t, req)
	if err != nil {
		t.Fatalf("Annotate: %v", err)
	}
	verificaIncremental(t, orig, saida)

	lista := listarAnotacoes(t, saida, 1)
	rect := []float64{72, 680, 92, 700}
	esperado := domain.NMLabel(domain.KeyFields{Page: 1, Subtype: "Text", Coords: rect, Text: "revisar"})
	if len(lista) != 1 || lista[0].Subtype != "Text" || lista[0].NM != esperado || lista[0].Contents != "revisar" {
		t.Fatalf("note: got %+v, want Text com NM %s e Contents revisar", lista, esperado)
	}
}

func TestAnnotate_QuadForaDoMediaBoxReprova(t *testing.T) {
	// Coordenada fora da página: o núcleo recusa e o original fica intacto no temporário,
	// que o pai descarta. O erro de domínio precisa ser o sentinela, não uma string.
	req := Request{Page: 1, Type: "highlight", Quads: []float64{5000, 5000, 5100, 5000, 5000, 4990, 5100, 4990}, Date: "D:20261117000000Z"}
	_, _, err := anotar(t, req)
	if !errors.Is(err, domain.ErrQuadOutOfBounds) {
		t.Fatalf("quad fora do MediaBox: esperado ErrQuadOutOfBounds, got %v", err)
	}
}

func TestAnnotate_PaginaForaDoDocumentoReprova(t *testing.T) {
	req := Request{Page: 999, Type: "highlight", Quads: quadAC41, Date: "D:20261117000000Z"}
	_, _, err := anotar(t, req)
	if !errors.Is(err, domain.ErrPageRange) {
		t.Fatalf("página 999: esperado ErrPageRange, got %v", err)
	}
}

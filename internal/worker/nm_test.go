package worker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// TestEscolheNM cobre a regra da Emenda 3 com a tabela completa. O negativo sem colisão é o caso
// comum: sem ID repetido, o rótulo tem de sair puro, sem sufixo.
func TestEscolheNM(t *testing.T) {
	const base = "olp-abc"
	casos := []struct {
		nome   string
		usados map[string]bool
		want   string
	}{
		{"sem colisão sai o rótulo puro (negativo: nada de sufixo)", map[string]bool{}, base},
		{"outro ID não colide", map[string]bool{"olp-outra": true}, base},
		{"base presente sai -2", map[string]bool{base: true}, base + "-2"},
		{"base e -2 presentes sai -3", map[string]bool{base: true, base + "-2": true}, base + "-3"},
		{"lacuna no meio: -3 livre com -2 ocupado não é pulado", map[string]bool{base: true, base + "-2": true, base + "-4": true}, base + "-3"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got, err := escolheNM(base, c.usados)
			if err != nil {
				t.Fatalf("erro inesperado: %v", err)
			}
			if got != c.want {
				t.Fatalf("escolheNM = %q, quer %q", got, c.want)
			}
		})
	}
}

// TestEscolheNMTeto prova que o teto existe: com todos os IDs de base até -1000 ocupados (um PDF
// hostil faria isso), a escolha falha com erro claro e não entra em laço.
func TestEscolheNMTeto(t *testing.T) {
	const base = "olp-abc"
	usados := map[string]bool{base: true}
	for n := 2; n <= maxSufixoNM; n++ {
		usados[base+"-"+strconv.Itoa(n)] = true
	}
	if _, err := escolheNM(base, usados); !errors.Is(err, ErrNMEsgotado) {
		t.Fatalf("erro = %v, quer ErrNMEsgotado", err)
	}
}

// TestAnnotateSegundaIgualGanhaSufixo é o teste de ponta a ponta do worker: anota basic.pdf duas
// vezes com o mesmo pedido. A segunda não pode falhar no pdfcpu, e tem de sair com -2. Lemos os
// IDs de volta com nmsDaPagina, o mesmo leitor que o worker usa.
func TestAnnotateSegundaIgualGanhaSufixo(t *testing.T) {
	ctx := context.Background()
	req := Request{Page: 1, Type: "highlight", Quads: []float64{72, 700, 200, 700, 72, 688, 200, 688}, Date: "D:20261117000000Z"}
	dir := t.TempDir()

	primeiro := anotaArquivo(t, filepath.Join("..", "..", "testdata", "basic.pdf"), filepath.Join(dir, "um.pdf"), req)
	segundo := anotaArquivo(t, primeiro, filepath.Join(dir, "dois.pdf"), req)

	ids := idsDaPagina(t, ctx, segundo, 1)
	base := ids[0]
	if len(ids) != 2 || base == "" {
		t.Fatalf("IDs na página = %v, quer dois IDs", ids)
	}
	if ids[1] != base+"-2" {
		t.Fatalf("segundo ID = %q, quer %q", ids[1], base+"-2")
	}
}

// anotaArquivo lê in do disco, anota com req e grava em out. Devolve o caminho de out.
func anotaArquivo(t *testing.T, in, out string, req Request) string {
	t.Helper()
	src, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	dst, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dst.Close() }()
	if _, err := Annotate(src, dst, req); err != nil {
		t.Fatalf("Annotate: %v", err)
	}
	return out
}

// idsDaPagina devolve os /NM das anotações da página, na ordem do array /Annots. A ordem importa
// para o teste: a primeira anotação tem o rótulo puro e a segunda o sufixo.
func idsDaPagina(t *testing.T, ctx context.Context, path string, page int) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rc, err := api.ReadAndValidate(ctx, f, model.NewDefaultConfiguration())
	if err != nil {
		t.Fatalf("ReadAndValidate: %v", err)
	}
	d, _, _, err := rc.PageDict(ctx, page, false)
	if err != nil {
		t.Fatal(err)
	}
	o, err := rc.DereferenceDictEntry(d, "Annots")
	if err != nil || o == nil {
		t.Fatalf("Annots: %v", err)
	}
	arr, err := rc.DereferenceArray(o)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, item := range arr {
		ad, err := rc.DereferenceDict(item)
		if err != nil {
			t.Fatal(err)
		}
		s, _, err := rc.DereferenceStringEntry(ad, "NM")
		if err != nil {
			t.Fatal(err)
		}
		if s != nil {
			ids = append(ids, *s)
		}
	}
	return ids
}

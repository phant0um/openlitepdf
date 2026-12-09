package worker

import (
	"context"
	"os"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// corDoAnnot lê o /C da primeira anotação da página 1 do arquivo gravado, com o pdfcpu como leitor
// independente. Devolve os componentes e se a anotação tem /C. WHY ler do PDF: o teste prova o que
// foi gravado, não o que o worker pretendia gravar.
func corDoAnnot(t *testing.T, caminho string) []float64 {
	t.Helper()
	f, err := os.Open(caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	ctx := context.Background()
	rc, err := api.ReadAndValidate(ctx, f, model.NewDefaultConfiguration())
	if err != nil {
		t.Fatalf("pdfcpu não leu a saída: %v", err)
	}
	d, _, _, err := rc.PageDict(ctx, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	anns := d.ArrayEntry("Annots")
	if len(anns) == 0 {
		t.Fatal("nenhuma anotação na página 1")
	}
	dict, err := rc.DereferenceDict(anns[len(anns)-1])
	if err != nil {
		t.Fatal(err)
	}
	var out []float64
	for _, v := range dict.ArrayEntry("C") {
		switch n := v.(type) {
		case types.Float:
			out = append(out, float64(n))
		case types.Integer:
			out = append(out, float64(n))
		}
	}
	return out
}

// TestAnnotate_RealceVerdeGravaCorVerde: AC17.4. Um realce com a cor verde grava /C com o verde, e não
// com o amarelo fixo de antes. Negativo plantado: cor fixa em amarelo reprova aqui.
func TestAnnotate_RealceVerdeGravaCorVerde(t *testing.T) {
	req := Request{Page: 1, Type: "highlight", Quads: quadAC41, Date: "D:20261117000000Z", Cor: 2}
	_, saida, err := anotar(t, req)
	if err != nil {
		t.Fatalf("Annotate: %v", err)
	}
	c := corDoAnnot(t, saida)
	if len(c) != 3 {
		t.Fatalf("/C = %v; esperado três componentes", c)
	}
	// WHY tolerância: o pdfcpu grava /C em float32, então 0.55 volta como 0.55000001; a comparação exata
	// reprovaria uma cor certa.
	if !perto(c[0], 0.55) || !perto(c[1], 0.90) || !perto(c[2], 0.35) {
		t.Fatalf("/C = %v; esperado o verde [0.55 0.9 0.35]", c)
	}
}

// perto compara componentes de /C com a folga de float32.
func perto(a, b float64) bool {
	d := a - b
	return d < 1e-6 && d > -1e-6
}

// TestAnnotate_RealceSemCorGravaAmarelo: pendente antiga, sem cor, segue amarela.
func TestAnnotate_RealceSemCorGravaAmarelo(t *testing.T) {
	req := Request{Page: 1, Type: "highlight", Quads: quadAC41, Date: "D:20261117000000Z"}
	_, saida, err := anotar(t, req)
	if err != nil {
		t.Fatalf("Annotate: %v", err)
	}
	c := corDoAnnot(t, saida)
	if len(c) != 3 || c[0] != 1 || c[1] != 1 || c[2] != 0 {
		t.Fatalf("/C = %v; esperado amarelo [1 1 0]", c)
	}
}

// TestAnnotate_CorEmSublinhadoReprova: AC17.5. Sublinhado não aceita cor escolhida, e a recusa vem antes
// de o PDF ser aberto.
func TestAnnotate_CorEmSublinhadoReprova(t *testing.T) {
	req := Request{Page: 1, Type: "underline", Quads: quadAC41, Date: "D:20261117000000Z", Cor: 2}
	if _, _, err := anotar(t, req); err == nil {
		t.Fatal("sublinhado com cor foi aceito; esperado recusa")
	}
}

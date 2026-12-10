package worker

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Achado T407-3: o pdfcpu cai num fallback que remove a anotação cujo /NM é o número do objeto do
// Popup, mesmo quando esse Popup não está em /Annots. Por isso o Popup só pode entrar em alvos se o
// número dele estiver em /Annots da página. Estes testes montam o caso: um Popup fora de /Annots e
// uma nota B cujo /NM é exatamente o número desse Popup.

// popupForaDeAnnots põe um Popup de A (Annots[0]) que NÃO está em /Annots, e dá a B (Annots[1]) o /NM
// igual ao número do objeto do Popup. Devolve o caminho e o número do Popup.
func popupForaDeAnnots(t *testing.T, entrada string) (string, int) {
	t.Helper()
	ctx := context.Background()
	f, err := os.Open(entrada)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rc, err := api.ReadAndValidate(ctx, f, model.NewDefaultConfiguration())
	if err != nil {
		t.Fatalf("ler: %v", err)
	}
	d, _, _, err := rc.PageDict(ctx, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	arr, err := rc.DereferenceArray(d["Annots"])
	if err != nil || len(arr) < 2 {
		t.Fatalf("precisa de 2 anotações na página 1: %v", err)
	}
	aRef, ok1 := arr[0].(types.IndirectRef)
	bRef, ok2 := arr[1].(types.IndirectRef)
	if !ok1 || !ok2 {
		t.Fatal("anotações não são referências indiretas")
	}
	aDict, err := rc.DereferenceDict(aRef)
	if err != nil {
		t.Fatal(err)
	}
	bDict, err := rc.DereferenceDict(bRef)
	if err != nil {
		t.Fatal(err)
	}
	popup := types.Dict(map[string]types.Object{
		"Type":    types.Name("Annot"),
		"Subtype": types.Name("Popup"),
		"Open":    types.Boolean(false),
		"Parent":  aRef,
	})
	popRef, err := rc.IndRefForNewObject(popup)
	if err != nil {
		t.Fatal(err)
	}
	aDict.Update("Popup", *popRef)
	// WHY NM igual ao número do Popup: é o gatilho do fallback do pdfcpu (findAnnotByID). Sem essa
	// coincidência o teste não distingue o bug do comportamento certo.
	bDict.Update("NM", types.StringLiteral(strconv.Itoa(popRef.ObjectNumber.Value())))
	// WHY Popup não entra em /Annots: é o caso em que o pdfcpu não o acha pelo array e cai no fallback.

	var buf bytes.Buffer
	if err := api.WriteContext(ctx, rc, &buf); err != nil {
		t.Fatalf("gravar: %v", err)
	}
	saida := filepath.Join(t.TempDir(), "popup-fora.pdf")
	if err := os.WriteFile(saida, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return saida, popRef.ObjectNumber.Value()
}

// TestExcluir_PopupForaDeAnnotsNaoAcertaOutraAnotacao: excluir A não pode remover B só porque o /NM de B
// é o número do Popup que ficou fora de /Annots. Sem o fix, B sai pelo fallback do pdfcpu.
func TestExcluir_PopupForaDeAnnotsNaoAcertaOutraAnotacao(t *testing.T) {
	base := anotarEm(t, basicPDF, Request{Page: 1, Type: "highlight", Quads: quadAC41, Date: dataExclusao})
	base = anotarEm(t, base, Request{Page: 1, Type: "note", Quads: []float64{300, 500, 310, 500, 300, 490, 310, 490}, Text: "outra", Date: dataExclusao})
	caso, _ := popupForaDeAnnots(t, base)

	saida, err := excluirEm(t, caso, reqDaMarca())
	if err != nil {
		t.Fatalf("Excluir: %v", err)
	}
	depois := listarAnotacoes(t, saida, 1)
	if len(depois) != 1 || depois[0].Subtype != "Text" {
		t.Fatalf("depois %+v; quer só a nota B (Text) intacta", depois)
	}
}

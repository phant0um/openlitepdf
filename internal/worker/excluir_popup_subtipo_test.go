package worker

import (
	"context"
	"os"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Achado T407-2: popupDaAnotacao aceitava qualquer dicionário apontado por /Popup desde que o /Parent
// dele voltasse para a anotação. Um PDF hostil põe em /Popup de A um realce B com /Parent=A, e excluir A
// levava B junto. O fix exige /Subtype /Popup no dicionário apontado.
//
// WHY teste de função e não de Excluir: a validação do pdfcpu recusa esse arquivo na leitura ("Subtype
// invalid: Highlight" em markupAnnot), então a exclusão nunca chega a popupDaAnotacao com ele. O caso
// só existe se a leitura for permissiva, e o teste fixa a função nesse caso.

// popupHostilRC lê sem validar um PDF com A (Annots[0]) e B (Annots[1]); põe /Popup de A em B e
// /Parent de B em A. Devolve o contexto e as referências de A e B.
func popupHostilRC(t *testing.T, entrada string) (*model.Context, types.IndirectRef, types.IndirectRef) {
	t.Helper()
	ctx := context.Background()
	f, err := os.Open(entrada)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rc, err := api.ReadContext(ctx, f, model.NewDefaultConfiguration())
	if err != nil {
		t.Fatalf("ler sem validar: %v", err)
	}
	// WHY EnsurePageCount: a leitura sem validação não monta a árvore de páginas; sem isso PageDict falha.
	if err := rc.EnsurePageCount(); err != nil {
		t.Fatal(err)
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
	aDict.Update("Popup", bRef)
	bDict.Update("Parent", aRef)
	return rc, aRef, bRef
}

// TestPopupDaAnotacao_RealceNaoEPopup: o /Popup de A aponta para o realce B, e B tem /Parent=A. A função
// tem de devolver nil: B não é Popup, então não pode entrar na remoção. Sem o fix ela devolve B.
func TestPopupDaAnotacao_RealceNaoEPopup(t *testing.T) {
	base := anotarEm(t, basicPDF, Request{Page: 1, Type: "highlight", Quads: quadAC41, Date: dataExclusao})
	base = anotarEm(t, base, Request{Page: 1, Type: "highlight", Quads: []float64{300, 600, 400, 600, 300, 588, 400, 588}, Date: dataExclusao})
	rc, aRef, _ := popupHostilRC(t, base)

	aDict, err := rc.DereferenceDict(aRef)
	if err != nil {
		t.Fatal(err)
	}
	if got := popupDaAnotacao(rc, aDict, aRef); got != nil {
		t.Fatalf("popupDaAnotacao devolveu %v; quer nil, porque o alvo de /Popup é um realce, não um Popup", got)
	}
}

// TestPopupDaAnotacao_PopupDeVerdadeSai: controle positivo. Um Popup de subtipo Popup com /Parent=A
// continua sendo devolvido, para que o fix não tenha virado "nunca devolve Popup".
func TestPopupDaAnotacao_PopupDeVerdadeSai(t *testing.T) {
	com, _ := comPopup(t, anotarEm(t, basicPDF, reqDaMarca()))
	f, err := os.Open(com)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	ctx := context.Background()
	rc, err := api.ReadContext(ctx, f, model.NewDefaultConfiguration())
	if err != nil {
		t.Fatal(err)
	}
	if err := rc.EnsurePageCount(); err != nil {
		t.Fatal(err)
	}
	d, _, _, err := rc.PageDict(ctx, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	arr, _ := rc.DereferenceArray(d["Annots"])
	aRef := arr[0].(types.IndirectRef)
	aDict, _ := rc.DereferenceDict(aRef)
	if popupDaAnotacao(rc, aDict, aRef) == nil {
		t.Fatal("Popup de verdade com /Parent=A não foi devolvido")
	}
}

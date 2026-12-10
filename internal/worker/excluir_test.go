package worker

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"openlitepdf/internal/domain"
)

// dataExclusao é a data de todo pedido destes testes. O normalize exige formato válido, e a
// exclusão não grava /M, então qualquer data válida serve.
const dataExclusao = "D:20261117000000Z"

// anotarEm grava a anotação do pedido sobre o arquivo de caminho entrada e devolve o caminho
// novo. Cada passo vira um arquivo próprio, para o teste poder olhar o antes e o depois.
func anotarEm(t *testing.T, entrada string, req Request) string {
	t.Helper()
	in, err := os.Open(entrada)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	saida := filepath.Join(t.TempDir(), "anotado.pdf")
	out, err := os.Create(saida)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Annotate(in, out, req); err != nil {
		t.Fatalf("Annotate: %v", err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return saida
}

// comPopup põe um Popup filho na primeira anotação da página 1, como um leitor de PDF faz. O Popup
// é objeto próprio com /Parent apontando para a anotação, e a anotação aponta para ele em /Popup.
// Devolve o caminho do arquivo novo e o número do objeto do Popup, para o teste conferir que sumiu.
func comPopup(t *testing.T, entrada string) (string, int) {
	t.Helper()
	ctx := context.Background()
	f, err := os.Open(entrada)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rc, err := api.ReadAndValidate(ctx, f, model.NewDefaultConfiguration())
	if err != nil {
		t.Fatalf("ler para pôr Popup: %v", err)
	}
	d, _, _, err := rc.PageDict(ctx, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	arr, err := rc.DereferenceArray(d["Annots"])
	if err != nil || len(arr) == 0 {
		t.Fatalf("página sem anotações: %v", err)
	}
	annotRef, ok := arr[0].(types.IndirectRef)
	if !ok {
		t.Fatal("anotação não é referência indireta")
	}
	annot, err := rc.DereferenceDict(annotRef)
	if err != nil {
		t.Fatal(err)
	}
	popup := types.Dict(map[string]types.Object{
		"Type":    types.Name("Annot"),
		"Subtype": types.Name("Popup"),
		"Open":    types.Boolean(false),
		"Parent":  annotRef,
	})
	popRef, err := rc.IndRefForNewObject(popup)
	if err != nil {
		t.Fatal(err)
	}
	annot.Update("Popup", *popRef)
	// WHY o Popup também entra em /Annots: é como o PDF real do usuário grava (PDFium conta o Popup
	// como anotação). Sem isso o fixture não reproduz a falha em que a referência do Popup fica no array.
	d.Update("Annots", append(arr, *popRef))

	var buf bytes.Buffer
	if err := api.WriteContext(ctx, rc, &buf); err != nil {
		t.Fatalf("gravar com Popup: %v", err)
	}
	saida := filepath.Join(t.TempDir(), "popup.pdf")
	if err := os.WriteFile(saida, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return saida, popRef.ObjectNumber.Value()
}

// excluirEm roda Excluir sobre o arquivo entrada com o pedido e devolve o caminho do resultado e o
// erro. Com erro, o arquivo de saída é descartado pelo chamador, como o store faz.
func excluirEm(t *testing.T, entrada string, req Request) (string, error) {
	t.Helper()
	in, err := os.Open(entrada)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	saida := filepath.Join(t.TempDir(), "excluido.pdf")
	out, err := os.Create(saida)
	if err != nil {
		t.Fatal(err)
	}
	_, errExcl := Excluir(in, out, req)
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return saida, errExcl
}

// popupInalcancavel diz se o Popup nr não é alcançável no arquivo: não está em /Annots de nenhuma página e
// nenhuma anotação restante aponta para ele em /Popup. É o que o leitor vê. O objeto em si pode continuar
// no arquivo como órfão (aceito; ver excluir.go).
func popupInalcancavel(t *testing.T, caminho string, nr int) bool {
	t.Helper()
	ctx := context.Background()
	f, err := os.Open(caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rc, err := api.ReadAndValidate(ctx, f, model.NewDefaultConfiguration())
	if err != nil {
		t.Fatalf("pdfcpu não leu o arquivo: %v", err)
	}
	for pagina := 1; pagina <= rc.PageCount; pagina++ {
		d, _, _, err := rc.PageDict(ctx, pagina, false)
		if err != nil {
			t.Fatal(err)
		}
		arr, err := rc.DereferenceArray(d["Annots"])
		if err != nil {
			continue
		}
		for _, item := range arr {
			if ir, ok := item.(types.IndirectRef); ok && ir.ObjectNumber.Value() == nr {
				return false
			}
			ad, err := rc.DereferenceDict(item)
			if err != nil {
				continue
			}
			if pr := ad.IndirectRefEntry("Popup"); pr != nil && pr.ObjectNumber.Value() == nr {
				return false
			}
		}
	}
	return true
}

// excluirComOutcome roda Excluir e devolve o Outcome, para o teste ler Removidas.
func excluirComOutcome(t *testing.T, entrada string, req Request) (Outcome, error) {
	t.Helper()
	in, err := os.Open(entrada)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(filepath.Join(t.TempDir(), "excl.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	return Excluir(in, out, req)
}

// reqDaMarca é o pedido de exclusão da highlight do AC4.1: chave = página, tipo, quads, texto.
func reqDaMarca() Request {
	return Request{Page: 1, Type: "highlight", Quads: quadAC41, Date: dataExclusao, Excluir: true}
}

// TestExcluir_RemoveAnotacaoEPopup cobre AC19.5: depois de excluir, a anotação e o Popup somem, e
// as outras anotações ficam iguais, comparadas chave a chave antes e depois.
func TestExcluir_RemoveAnotacaoEPopup(t *testing.T) {
	base := anotarEm(t, basicPDF, Request{Page: 1, Type: "highlight", Quads: quadAC41, Date: dataExclusao})
	// A nota fica fora da marca, para o teste ter outra anotação cuja chave precisa sobreviver.
	base = anotarEm(t, base, Request{Page: 1, Type: "note", Quads: []float64{300, 500, 310, 500, 300, 490, 310, 490}, Text: "outra", Date: dataExclusao})
	com, popNr := comPopup(t, base)

	// Em /Annots: highlight, nota e o Popup da highlight (o PDF real também lista o Popup ali).
	antes := listarAnotacoes(t, com, 1)
	if len(antes) != 3 {
		t.Fatalf("antes: %d anotações, quer 3 (highlight, nota e Popup)", len(antes))
	}

	saida, err := excluirEm(t, com, reqDaMarca())
	if err != nil {
		t.Fatalf("Excluir: %v", err)
	}

	// WHY conta /Annots e não só o Popup solto: a referência do Popup não pode ficar no array, que é o
	// que o PDFium conta. Sobrar o Popup aqui é a falha que o usuário viu.
	depois := listarAnotacoes(t, saida, 1)
	if len(depois) != 1 {
		t.Fatalf("depois: %d anotações em /Annots, quer 1 (só a nota)", len(depois))
	}
	if depois[0].NM != antes[1].NM || depois[0].Subtype != antes[1].Subtype {
		t.Fatalf("a outra anotação mudou: antes %+v, depois %+v", antes[1], depois[0])
	}
	if !popupInalcancavel(t, saida, popNr) {
		t.Fatalf("Popup %d ainda é alcançável depois da exclusão (em /Annots ou via /Popup)", popNr)
	}
}

// TestExcluir_ChaveSemCorrespondencia cobre o caso sem alvo: erro claro, e o arquivo de entrada
// continua intacto.
func TestExcluir_ChaveSemCorrespondencia(t *testing.T) {
	base := anotarEm(t, basicPDF, Request{Page: 1, Type: "highlight", Quads: quadAC41, Date: dataExclusao})
	antes, err := os.ReadFile(base)
	if err != nil {
		t.Fatal(err)
	}
	req := reqDaMarca()
	req.Quads = []float64{300, 600, 400, 600, 300, 588, 400, 588}
	_, errExcl := excluirEm(t, base, req)
	if !errors.Is(errExcl, domain.ErrAnotacaoNaoEncontrada) {
		t.Fatalf("erro = %v, quer ErrAnotacaoNaoEncontrada", errExcl)
	}
	depois, err := os.ReadFile(base)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(antes, depois) {
		t.Fatal("a entrada mudou numa exclusão sem alvo")
	}
}

// TestExcluir_ChaveAmbiguaNaoExclui cobre o caso de chave que casa com duas anotações: nenhuma sai.
func TestExcluir_ChaveAmbiguaNaoExclui(t *testing.T) {
	um := anotarEm(t, basicPDF, Request{Page: 1, Type: "highlight", Quads: quadAC41, Date: dataExclusao})
	dois := anotarEm(t, um, Request{Page: 1, Type: "highlight", Quads: quadAC41, Date: dataExclusao})
	if n := len(listarAnotacoes(t, dois, 1)); n != 2 {
		t.Fatalf("setup: %d anotações, quer 2 com a mesma chave", n)
	}
	_, errExcl := excluirEm(t, dois, reqDaMarca())
	if !errors.Is(errExcl, domain.ErrChaveAmbigua) {
		t.Fatalf("erro = %v, quer ErrChaveAmbigua", errExcl)
	}
}

// comNM troca o /NM da primeira anotação da página 1 por nm, como um PDF de outro app traz. Devolve o
// caminho do arquivo novo. WHY: a exclusão não pode depender do /NM do app (AC19.6); este arquivo
// prova isso com um /NM que nunca seria gerado pelo worker.
func comNM(t *testing.T, entrada, nm string) string {
	t.Helper()
	ctx := context.Background()
	f, err := os.Open(entrada)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rc, err := api.ReadAndValidate(ctx, f, model.NewDefaultConfiguration())
	if err != nil {
		t.Fatalf("ler para trocar /NM: %v", err)
	}
	d, _, _, err := rc.PageDict(ctx, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	arr, err := rc.DereferenceArray(d["Annots"])
	if err != nil || len(arr) == 0 {
		t.Fatalf("página sem anotações: %v", err)
	}
	annot, err := rc.DereferenceDict(arr[0])
	if err != nil {
		t.Fatal(err)
	}
	annot.Update("NM", types.StringLiteral(nm))
	var buf bytes.Buffer
	if err := api.WriteContext(ctx, rc, &buf); err != nil {
		t.Fatalf("gravar com /NM novo: %v", err)
	}
	saida := filepath.Join(t.TempDir(), "nm.pdf")
	if err := os.WriteFile(saida, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return saida
}

// TestExcluir_AchaPorCamposComNMDeOutroApp cobre AC19.6: a anotação gravada com /NM UUID (não olp-) é
// achada pelos campos e excluída. Com o casamento por /NM, esta exclusão reprovaria.
func TestExcluir_AchaPorCamposComNMDeOutroApp(t *testing.T) {
	base := anotarEm(t, basicPDF, Request{Page: 1, Type: "highlight", Quads: quadAC41, Date: dataExclusao})
	uuid := comNM(t, base, "3f2a9c1e-7b4d-4e8a-9f10-2c6d5a8b1e47")
	if n := len(listarAnotacoes(t, uuid, 1)); n != 1 {
		t.Fatalf("setup: %d anotações, quer 1", n)
	}
	saida, err := excluirEm(t, uuid, reqDaMarca())
	if err != nil {
		t.Fatalf("Excluir com /NM UUID: %v", err)
	}
	if n := len(listarAnotacoes(t, saida, 1)); n != 0 {
		t.Fatalf("depois: %d anotações, quer 0", n)
	}
}

// TestExcluir_Removidas cobre Outcome.Removidas, que o pai usa no delta do verify: 2 quando a exclusão
// tira a anotação e o Popup de /Annots, e 1 quando não há Popup.
func TestExcluir_Removidas(t *testing.T) {
	base := anotarEm(t, basicPDF, Request{Page: 1, Type: "highlight", Quads: quadAC41, Date: dataExclusao})
	com, _ := comPopup(t, base)

	o, err := excluirComOutcome(t, com, reqDaMarca())
	if err != nil {
		t.Fatalf("Excluir com Popup: %v", err)
	}
	if o.Removidas != 2 {
		t.Fatalf("com Popup: Removidas = %d, quer 2", o.Removidas)
	}

	o, err = excluirComOutcome(t, base, reqDaMarca())
	if err != nil {
		t.Fatalf("Excluir sem Popup: %v", err)
	}
	if o.Removidas != 1 {
		t.Fatalf("sem Popup: Removidas = %d, quer 1", o.Removidas)
	}
}

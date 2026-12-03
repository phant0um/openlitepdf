package ui

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/ui/macbridge"
)

// AC8.7(b): com alteração não salva, Cmd+P devolve a pergunta e nenhuma página vai ao painel antes do
// save. A decisão pura é a parte que o teste prova; o fluxo abaixo cobre a ordem com portas.
func TestDecidePrint(t *testing.T) {
	if got := decidePrint(true); got != perguntaSalvar {
		t.Fatalf("pendente: decidePrint = %v; quer perguntaSalvar", got)
	}
	if got := decidePrint(false); got != imprimeDireto {
		t.Fatalf("limpo: decidePrint = %v; quer imprimeDireto", got)
	}
}

// registro grava a ordem dos passos do fluxo: a prova de que o save vem antes do painel.
type registro struct {
	passos []string
}

// portas monta um fluxo falso. pergunta e salva dizem o que a pessoa e o save fazem; o Imprime do
// fake só anota que o painel foi chamado, como a porta real chamaria o NSPrintOperation.
func (r *registro) portas(resposta int, salvou bool) portasImprime {
	return portasImprime{
		Pergunta: func() int { r.passos = append(r.passos, "pergunta"); return resposta },
		Salva:    func() bool { r.passos = append(r.passos, "salva"); return salvou },
		Imprime:  func() error { r.passos = append(r.passos, "imprime"); return nil },
	}
}

// AC8.7(b): Cancelar não deixa nada sair. Nem o save roda, nem o painel abre.
func TestFluxoImprimeCancelar(t *testing.T) {
	r := &registro{}
	err := fluxoImprime(true, r.portas(1, true))
	if !errors.Is(err, errNaoImprimiu) {
		t.Fatalf("cancelar: err = %v; quer errNaoImprimiu", err)
	}
	if want := []string{"pergunta"}; !reflect.DeepEqual(r.passos, want) {
		t.Fatalf("passos = %v; quer %v (nada de save nem de painel)", r.passos, want)
	}
}

// AC8.7(b): salvar com sucesso mostra o painel só depois do save.
func TestFluxoImprimeSalvaAntesDoPainel(t *testing.T) {
	r := &registro{}
	if err := fluxoImprime(true, r.portas(0, true)); err != nil {
		t.Fatalf("salvar e imprimir: err = %v", err)
	}
	if want := []string{"pergunta", "salva", "imprime"}; !reflect.DeepEqual(r.passos, want) {
		t.Fatalf("passos = %v; quer %v", r.passos, want)
	}
}

// AC8.7(b): falha no save não imprime. O painel nunca vê uma página que não está no arquivo.
func TestFluxoImprimeFalhaDoSaveNaoImprime(t *testing.T) {
	r := &registro{}
	err := fluxoImprime(true, r.portas(0, false))
	if !errors.Is(err, errNaoImprimiu) {
		t.Fatalf("falha do save: err = %v; quer errNaoImprimiu", err)
	}
	for _, p := range r.passos {
		if p == "imprime" {
			t.Fatalf("painel chamado com save falho: passos = %v", r.passos)
		}
	}
}

// Sem pendência, o painel abre direto e a pergunta nunca aparece.
func TestFluxoImprimeLimpoNaoPergunta(t *testing.T) {
	r := &registro{}
	if err := fluxoImprime(false, r.portas(0, true)); err != nil {
		t.Fatalf("limpo: err = %v", err)
	}
	if want := []string{"imprime"}; !reflect.DeepEqual(r.passos, want) {
		t.Fatalf("passos = %v; quer %v", r.passos, want)
	}
}

// A geometria da página segue o MediaBox com a rotação, igual ao tamanho que o motor usa.
func TestTamanhosDasPaginas(t *testing.T) {
	infos := []engine.PageInfo{
		{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 595, Y1: 842}},
		{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 595, Y1: 842}, Rotation: 90},
		{MediaBox: domain.Rect{X0: 100, Y0: 100, X1: 0, Y1: 0}},
	}
	got := tamanhosDasPaginas(infos)
	quer := []struct{ w, h float64 }{{595, 842}, {842, 595}, {100, 100}}
	for i, q := range quer {
		if math.Abs(got[i].W-q.w) > 1e-9 || math.Abs(got[i].H-q.h) > 1e-9 {
			t.Errorf("página %d = %vx%v; quer %vx%v", i+1, got[i].W, got[i].H, q.w, q.h)
		}
	}
}

// Item de menu e Cmd+P sem documento aberto: nada a imprimir, então nenhuma página sai e a flag
// de impressão não fica presa. WHY teste no estado zero: tentaImprimir devolve antes de tocar na
// pergunta do AppKit, então o teste roda sem a main thread e sem NSAlert. O painel fake conta as
// chamadas; zero chamadas é a prova de que a ação virou no-op.
func TestImprimeSemDocumentoEhNoOp(t *testing.T) {
	chamadas := 0
	e := &estado{impressora: func(string, []macbridge.Tamanho, macbridge.Desenho) error {
		chamadas++
		return nil
	}}
	e.tentaImprimir()
	if chamadas != 0 {
		t.Fatalf("painel chamado %d vezes sem documento; quer 0", chamadas)
	}
	if e.imprimindo.Load() {
		t.Fatal("flag imprimindo ficou presa depois de Cmd+P sem documento")
	}
}

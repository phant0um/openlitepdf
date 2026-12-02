package ui

import (
	"context"
	"errors"
	"sync"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/ui/edicao"
)

// gravadorNaTrava simula o store com a trava real da janela (um sync.Mutex no lugar de e.mu). Em
// cada Grava, tenta pegar a trava com TryLock: se a trava estiver presa, o Grava não consegue e o
// teste reprova. WHY TryLock: o worker leva até 30 s por anotação, e com e.mu presa o laço de quadros
// e o menu esperariam esse tempo todo. Também aceita a duplicata só com AllowDuplicate, como o store.
type gravadorNaTrava struct {
	t        *testing.T
	mu       *sync.Mutex
	dupX     float64
	gravadas []domain.Annotation
}

func (g *gravadorNaTrava) Grava(_ context.Context, p edicao.Pedido) (edicao.Resposta, error) {
	if !g.mu.TryLock() {
		g.t.Error("Grava rodou com e.mu presa: o worker de até 30 s travaria o laço de quadros")
		return edicao.Resposta{}, errors.New("trava presa")
	}
	g.mu.Unlock()
	if p.Anotacao.Quads[0][0] == g.dupX && !p.AllowDuplicate {
		return edicao.Resposta{Duplicata: true}, nil
	}
	g.gravadas = append(g.gravadas, p.Anotacao)
	return edicao.Resposta{}, nil
}

// anotaFora monta uma marcação válida na página 1, com o primeiro quad em x, para os testes da janela.
func anotaFora(x float64) domain.Annotation {
	q := domain.Quad{x, 700, x + 50, 700, x, 712, x + 50, 712}
	return domain.Annotation{Page: 1, Type: domain.Highlight, Quads: []domain.Quad{q}}
}

// TestGravaFicaForaDaTravaReal roda o save inteiro, com duplicata e confirmação, com a trava real.
// Prova que cada Grava roda com a trava livre e que o save termina com tudo gravado.
func TestGravaFicaForaDaTravaReal(t *testing.T) {
	var mu sync.Mutex
	travado := func(f func()) {
		mu.Lock()
		defer mu.Unlock()
		f()
	}
	ed := edicao.NovoEditor()
	for _, x := range []float64{10, 100} {
		if err := ed.Adiciona(anotaFora(x), 1, domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}); err != nil {
			t.Fatal(err)
		}
	}
	g := &gravadorNaTrava{t: t, mu: &mu, dupX: 10}
	perguntas := 0
	err := salvaComConfirmacao(context.Background(), ed, g, func() int { perguntas++; return 0 }, travado)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if perguntas != 1 {
		t.Errorf("perguntou %d vezes, quer 1", perguntas)
	}
	if len(g.gravadas) != 2 || ed.Editado() {
		t.Errorf("gravadas %d (quer 2), editado %v (quer false)", len(g.gravadas), ed.Editado())
	}
}

// TestSegundoSaveEnquantoGravaEhRecusado simula o Cmd+S repetido: dentro do Grava, chama o save de
// novo. O segundo tem de sair com ErrSalvandoEmAndamento, e a primeira gravação segue sem interferência.
func TestSegundoSaveEnquantoGravaEhRecusado(t *testing.T) {
	ed := edicao.NovoEditor()
	if err := ed.Adiciona(anotaFora(10), 1, domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}); err != nil {
		t.Fatal(err)
	}
	semTrava := func(f func()) { f() }
	var errSegundo error
	g := &gravadorSegundoSave{ed: ed, errSegundo: &errSegundo, semTrava: semTrava}
	if err := salvaComConfirmacao(context.Background(), ed, g, func() int { return 0 }, semTrava); err != nil {
		t.Fatalf("primeiro save: %v", err)
	}
	if !errors.Is(errSegundo, edicao.ErrSalvandoEmAndamento) {
		t.Errorf("segundo save: erro %v, quer ErrSalvandoEmAndamento", errSegundo)
	}
	if ed.Editado() {
		t.Error("o primeiro save não terminou: ainda há pendência")
	}
}

// gravadorSegundoSave dispara um segundo save de dentro do primeiro Grava, como um Cmd+S repetido.
type gravadorSegundoSave struct {
	ed         *edicao.Editor
	errSegundo *error
	semTrava   func(func())
}

func (g *gravadorSegundoSave) Grava(ctx context.Context, p edicao.Pedido) (edicao.Resposta, error) {
	*g.errSegundo = salvaComConfirmacao(ctx, g.ed, &gravadorFalso{}, func() int { return 0 }, g.semTrava)
	return edicao.Resposta{}, nil
}

// TestGravaPendentesDocumentoTrocadoNaoAplica prova a regra de troca de documento: se a janela abriu
// outro PDF enquanto o Grava rodava, o save termina no arquivo antigo, mas o resultado não é aplicado
// ao documento novo (ok falso, e a marca de não salvo do novo não é mexida). Não toca o macbridge:
// com a geração trocada, o caminho que chama SetEdited não roda.
func TestGravaPendentesDocumentoTrocadoNaoAplica(t *testing.T) {
	edAntigo := edicao.NovoEditor()
	if err := edAntigo.Adiciona(anotaFora(10), 1, domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}); err != nil {
		t.Fatal(err)
	}
	edNovo := edicao.NovoEditor()
	if err := edNovo.Adiciona(anotaFora(50), 1, domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}); err != nil {
		t.Fatal(err)
	}
	antigo := &anotacao{ed: edAntigo}
	e := &estado{anota: antigo, geracao: 1}
	g := &gravadorTrocaDoc{e: e, novo: &anotacao{ed: edNovo}}
	ok, err := e.gravaPendentesCom(antigo, g)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if ok {
		t.Error("save aplicado ao documento novo: devolveu limpo para o doc trocado")
	}
	if g.gravadasNoAntigo != 1 {
		t.Errorf("gravou %d no documento antigo, quer 1", g.gravadasNoAntigo)
	}
	if !edNovo.Editado() {
		t.Error("o documento novo foi mexido pelo save do antigo")
	}
}

// gravadorTrocaDoc grava no documento antigo e, no meio, troca a janela para o documento novo, como
// uma abertura de PDF faria (sobe geracao e troca e.anota).
type gravadorTrocaDoc struct {
	e                *estado
	novo             *anotacao
	gravadasNoAntigo int
}

func (g *gravadorTrocaDoc) Grava(_ context.Context, p edicao.Pedido) (edicao.Resposta, error) {
	g.gravadasNoAntigo++
	g.e.geracao++
	g.e.anota = g.novo
	return edicao.Resposta{}, nil
}

package ui

import (
	"context"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/ui/edicao"
)

// gravadorFalso simula o store: uma anotação cujo primeiro quad começa em dupX é duplicata e só
// grava com AllowDuplicate. As demais gravam sempre. Assim o teste controla quando o save para.
type gravadorFalso struct {
	dupX     float64
	gravadas []domain.Annotation
}

func (g *gravadorFalso) Grava(_ context.Context, p edicao.Pedido) (edicao.Resposta, error) {
	x := p.Anotacao.Quads[0][0]
	if x == g.dupX && !p.AllowDuplicate {
		return edicao.Resposta{Duplicata: true}, nil
	}
	g.gravadas = append(g.gravadas, p.Anotacao)
	return edicao.Resposta{}, nil
}

// anotacaoEm monta uma marcação válida numa página de 612x792 pt, com o primeiro quad em x.
func anotacaoEm(x float64) domain.Annotation {
	q := domain.Quad{x, 700, x + 50, 700, x, 712, x + 50, 712}
	return domain.Annotation{Page: 1, Type: domain.Highlight, Quads: []domain.Quad{q}}
}

var mediaPagina = domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}

// TestFerramentaDeAcao fixa quais atalhos trocam a ferramenta. Um H que virasse U, ou Escape que
// deixasse de voltar à seleção, muda o que o usuário grava sem aviso.
func TestFerramentaDeAcao(t *testing.T) {
	casos := []struct {
		act  domain.Action
		want edicao.Ferramenta
		ok   bool
	}{
		{domain.ActHighlight, edicao.FerramentaHighlight, true},
		{domain.ActUnderline, edicao.FerramentaUnderline, true},
		{domain.ActNote, edicao.FerramentaNota, true},
		{domain.ActCancelSelection, edicao.FerramentaSelecao, true},
		{domain.ActOpen, 0, false},
	}
	for _, c := range casos {
		got, ok := ferramentaDeAcao(c.act)
		if ok != c.ok || got != c.want {
			t.Errorf("ferramentaDeAcao(%v) = (%v, %v), quer (%v, %v)", c.act, got, ok, c.want, c.ok)
		}
	}
}

// TestSalvaComConfirmacaoAnotaMesmoAssim prova que "Anotar mesmo assim" grava a duplicata e segue
// com as próximas. Sem a confirmação, o save pararia e nada seria gravado.
func TestSalvaComConfirmacaoAnotaMesmoAssim(t *testing.T) {
	ed := edicao.NovoEditor()
	if err := ed.Adiciona(anotacaoEm(10), 1, mediaPagina); err != nil {
		t.Fatal(err)
	}
	if err := ed.Adiciona(anotacaoEm(100), 1, mediaPagina); err != nil {
		t.Fatal(err)
	}
	g := &gravadorFalso{dupX: 10}
	perguntas := 0
	err := salvaComConfirmacao(context.Background(), ed, g, func() int { perguntas++; return 0 }, semTrava)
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

// TestSalvaComConfirmacaoCancela prova que "Cancelar" deixa a duplicata pendente e não grava nada.
func TestSalvaComConfirmacaoCancela(t *testing.T) {
	ed := edicao.NovoEditor()
	if err := ed.Adiciona(anotacaoEm(10), 1, mediaPagina); err != nil {
		t.Fatal(err)
	}
	g := &gravadorFalso{dupX: 10}
	if err := salvaComConfirmacao(context.Background(), ed, g, func() int { return 1 }, semTrava); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(g.gravadas) != 0 || !ed.Editado() {
		t.Errorf("gravadas %d (quer 0), editado %v (quer true)", len(g.gravadas), ed.Editado())
	}
}

// semTrava roda o trecho direto: nos testes acima não há janela nem trava.
func semTrava(f func()) { f() }

// TestPerguntaRodaForaDaTrava protege contra o deadlock do Cmd+S: a pergunta de duplicata é um
// NSAlert que precisa da main thread, e a main thread pode estar esperando e.mu. Se escolhe rodar
// com a trava presa, o teste reprova. HOW: travado marca "dentro" enquanto roda o trecho.
func TestPerguntaRodaForaDaTrava(t *testing.T) {
	ed := edicao.NovoEditor()
	if err := ed.Adiciona(anotacaoEm(10), 1, mediaPagina); err != nil {
		t.Fatal(err)
	}
	g := &gravadorFalso{dupX: 10}
	dentro := false
	travado := func(f func()) { dentro = true; f(); dentro = false }
	perguntas := 0
	escolhe := func() int {
		perguntas++
		if dentro {
			t.Error("pergunta rodou com a trava presa: deadlock com a main thread")
		}
		return 0
	}
	if err := salvaComConfirmacao(context.Background(), ed, g, escolhe, travado); err != nil {
		t.Fatal(err)
	}
	if perguntas != 1 {
		t.Fatalf("perguntou %d vezes, quer 1", perguntas)
	}
}

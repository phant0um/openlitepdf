package edicao

import (
	"context"
	"errors"
	"testing"

	"openlitepdf/internal/domain"
)

// gravadorStub grava as chamadas e responde na ordem da fila. Fila vazia responde "gravou".
// Erro, se setado, é devolvido em toda chamada.
type gravadorStub struct {
	pedidos []Pedido
	fila    []Resposta
	erro    error
}

func (g *gravadorStub) Grava(_ context.Context, p Pedido) (Resposta, error) {
	g.pedidos = append(g.pedidos, p)
	if g.erro != nil {
		return Resposta{}, g.erro
	}
	if len(g.fila) == 0 {
		return Resposta{}, nil
	}
	r := g.fila[0]
	g.fila = g.fila[1:]
	return r, nil
}

var dup = Resposta{Duplicata: true}
var ok = Resposta{}

// quadNaPagina cabe no MediaBox de paginaCarta, então Adiciona aceita.
func marcacao(txt string) domain.Annotation {
	return domain.Annotation{
		Page:  1,
		Type:  domain.Highlight,
		Quads: []domain.Quad{{10, 10, 50, 10, 10, 20, 50, 20}},
		Text:  txt,
	}
}

// novoComDuas devolve um editor com duas anotações pendentes válidas.
func novoComDuas(t *testing.T) *Editor {
	t.Helper()
	e := NovoEditor()
	media := paginaCarta(0).MediaBox
	for _, txt := range []string{"a", "b"} {
		if err := e.Adiciona(marcacao(txt), 1, media); err != nil {
			t.Fatalf("Adiciona: %v", err)
		}
	}
	return e
}

// Sem pendência, Salvar não chama o gravador e não grava nada.
func TestSalvarSemPendencia(t *testing.T) {
	e := NovoEditor()
	g := &gravadorStub{}
	res, err := e.Salvar(context.Background(), g)
	if err != nil || res.Gravadas != 0 || len(g.pedidos) != 0 {
		t.Fatalf("Salvar vazio = %+v, %v, chamadas %d; quer 0 gravadas e 0 chamadas", res, err, len(g.pedidos))
	}
}

// Duas pendências sem duplicata: as duas saem, na ordem, sem AllowDuplicate, e a pilha fica limpa.
func TestSalvarGravaTodasEmOrdem(t *testing.T) {
	e := novoComDuas(t)
	g := &gravadorStub{}
	res, err := e.Salvar(context.Background(), g)
	if err != nil {
		t.Fatalf("Salvar: %v", err)
	}
	if res.Gravadas != 2 || res.AguardaDuplicata {
		t.Fatalf("res = %+v; quer 2 gravadas sem duplicata", res)
	}
	if len(g.pedidos) != 2 || g.pedidos[0].Anotacao.Text != "a" || g.pedidos[1].Anotacao.Text != "b" {
		t.Fatalf("ordem dos pedidos = %+v", g.pedidos)
	}
	if e.Editado() {
		t.Fatal("Editado = true depois de gravar tudo")
	}
}

// Negativo central (AC4.15): a primeira duplicata para o save, nada é gravado a partir dali, a
// anotação fica pendente e o save não pede a segunda.
func TestSalvarParaNaDuplicata(t *testing.T) {
	e := novoComDuas(t)
	g := &gravadorStub{fila: []Resposta{dup}}
	res, err := e.Salvar(context.Background(), g)
	if err != nil {
		t.Fatalf("Salvar: %v", err)
	}
	if !res.AguardaDuplicata || res.Gravadas != 0 {
		t.Fatalf("res = %+v; quer aguarda duplicata e 0 gravadas", res)
	}
	if len(g.pedidos) != 1 {
		t.Fatalf("chamadas = %d; quer 1 (para na duplicata)", len(g.pedidos))
	}
	if g.pedidos[0].AllowDuplicate {
		t.Fatal("primeira chamada saiu com AllowDuplicate = true sem confirmação")
	}
	if len(e.Pendentes()) != 2 {
		t.Fatalf("pendentes = %d; quer 2, a duplicata não sai da pilha", len(e.Pendentes()))
	}
	if a, ok := e.AguardaDuplicata(); !ok || a.Text != "a" {
		t.Fatalf("AguardaDuplicata = %q, %v; quer a anotação parada", a.Text, ok)
	}
}

// "Anotar mesmo assim": a anotação parada grava com AllowDuplicate, e as seguintes gravam sem essa
// permissão. Negativo: a permissão não vaza para a segunda.
func TestConfirmaDuplicataGravaComPermissao(t *testing.T) {
	e := novoComDuas(t)
	g := &gravadorStub{fila: []Resposta{dup, ok, ok}}
	if _, err := e.Salvar(context.Background(), g); err != nil {
		t.Fatalf("Salvar: %v", err)
	}
	res, err := e.ConfirmaDuplicata(context.Background(), g)
	if err != nil {
		t.Fatalf("ConfirmaDuplicata: %v", err)
	}
	if res.Gravadas != 2 {
		t.Fatalf("gravadas = %d; quer 2", res.Gravadas)
	}
	if len(g.pedidos) != 3 {
		t.Fatalf("chamadas = %d; quer 3 (1 dup, 1 confirmada, 1 seguinte)", len(g.pedidos))
	}
	if !g.pedidos[1].AllowDuplicate {
		t.Fatal("anotação confirmada saiu sem AllowDuplicate")
	}
	if g.pedidos[2].AllowDuplicate {
		t.Fatal("a permissão da confirmação vazou para a anotação seguinte")
	}
	if e.Editado() {
		t.Fatal("Editado = true depois de confirmar e gravar tudo")
	}
}

// Negativo: salvar de novo sem confirmar pergunta outra vez e não grava a duplicata com permissão.
func TestSalvarDeNovoNaoPassaPermissao(t *testing.T) {
	e := novoComDuas(t)
	g := &gravadorStub{fila: []Resposta{dup, dup}}
	if _, err := e.Salvar(context.Background(), g); err != nil {
		t.Fatalf("Salvar 1: %v", err)
	}
	if _, err := e.Salvar(context.Background(), g); err != nil {
		t.Fatalf("Salvar 2: %v", err)
	}
	for i, p := range g.pedidos {
		if p.AllowDuplicate {
			t.Fatalf("pedido %d saiu com AllowDuplicate sem confirmação", i)
		}
	}
}

// Negativo: confirmar sem duplicata pendente é erro e o gravador não é chamado.
func TestConfirmaSemDuplicataErra(t *testing.T) {
	e := novoComDuas(t)
	g := &gravadorStub{}
	if _, err := e.ConfirmaDuplicata(context.Background(), g); !errors.Is(err, ErrSemDuplicataPendente) {
		t.Fatalf("err = %v; quer ErrSemDuplicataPendente", err)
	}
	if len(g.pedidos) != 0 {
		t.Fatal("gravador chamado sem duplicata pendente")
	}
}

// Cancelar a duplicata deixa as pendências como estavam e não grava nada.
func TestCancelaDuplicataMantemPendentes(t *testing.T) {
	e := novoComDuas(t)
	g := &gravadorStub{fila: []Resposta{dup}}
	_, _ = e.Salvar(context.Background(), g)
	e.CancelaDuplicata()
	if _, aguarda := e.AguardaDuplicata(); aguarda {
		t.Fatal("ainda aguarda duplicata depois de cancelar")
	}
	if len(e.Pendentes()) != 2 || !e.Editado() {
		t.Fatalf("pendentes = %d, editado = %v; quer 2 e true", len(e.Pendentes()), e.Editado())
	}
}

// Erro do gravador: o save devolve o erro, nada sai da pilha e a janela continua com tudo pendente.
func TestErroDoGravadorMantemPendentes(t *testing.T) {
	e := novoComDuas(t)
	g := &gravadorStub{erro: errors.New("disco cheio")}
	res, err := e.Salvar(context.Background(), g)
	if err == nil || res.Gravadas != 0 {
		t.Fatalf("Salvar = %+v, %v; quer erro e 0 gravadas", res, err)
	}
	if len(e.Pendentes()) != 2 {
		t.Fatalf("pendentes = %d; quer 2 depois de erro", len(e.Pendentes()))
	}
}

// Negativo: anotação inválida (quad fora do MediaBox) é recusada e a pilha não muda.
func TestAdicionaInvalidaNaoEmpilha(t *testing.T) {
	e := NovoEditor()
	ruim := marcacao("x")
	ruim.Quads = []domain.Quad{{500, 500, 510, 500, 500, 510, 510, 510}}
	if err := e.Adiciona(ruim, 1, paginaCarta(0).MediaBox); err == nil {
		t.Fatal("Adiciona aceitou quad fora da página")
	}
	if e.Editado() {
		t.Fatal("anotação recusada entrou na pilha")
	}
}

// Ferramenta começa na seleção, troca para as quatro válidas e recusa a fora da lista. Negativo:
// a recusa não muda a ferramenta ativa.
func TestFerramenta(t *testing.T) {
	e := NovoEditor()
	if e.Ferramenta() != FerramentaSelecao {
		t.Fatalf("inicial = %v; quer seleção", e.Ferramenta())
	}
	for _, f := range []Ferramenta{FerramentaHighlight, FerramentaUnderline, FerramentaNota} {
		if err := e.DefineFerramenta(f); err != nil || e.Ferramenta() != f {
			t.Fatalf("DefineFerramenta(%v) = %v; ferramenta %v", f, err, e.Ferramenta())
		}
	}
	if err := e.DefineFerramenta(0); !errors.Is(err, ErrFerramenta) {
		t.Fatalf("ferramenta 0: err = %v; quer ErrFerramenta", err)
	}
	if e.Ferramenta() != FerramentaNota {
		t.Fatal("ferramenta recusada mudou a ativa")
	}
}

// Sem pendência, fechar fecha direto. Com pendência, pergunta.
func TestAoFechar(t *testing.T) {
	e := NovoEditor()
	if e.AoFechar() != DecisaoFechar {
		t.Fatal("sem pendência, AoFechar não fecha direto")
	}
	_ = e.Adiciona(marcacao("a"), 1, paginaCarta(0).MediaBox)
	if e.AoFechar() != DecisaoPerguntar {
		t.Fatal("com pendência, AoFechar não pergunta")
	}
}

// Salvar na pergunta fecha só quando tudo foi gravado. Com duplicata, a janela fica aberta.
func TestRespondeSalvar(t *testing.T) {
	e := novoComDuas(t)
	fecha, err := e.Responde(context.Background(), &gravadorStub{}, EscolhaSalvar)
	if err != nil || !fecha {
		t.Fatalf("Salvar sem duplicata: fecha = %v, err = %v; quer true", fecha, err)
	}

	e = novoComDuas(t)
	fecha, err = e.Responde(context.Background(), &gravadorStub{fila: []Resposta{dup}}, EscolhaSalvar)
	if err != nil || fecha {
		t.Fatalf("Salvar com duplicata: fecha = %v, err = %v; quer false (negativo)", fecha, err)
	}
}

// Descartar fecha sem gravar nada e zera a pilha.
func TestRespondeDescartar(t *testing.T) {
	e := novoComDuas(t)
	g := &gravadorStub{}
	fecha, err := e.Responde(context.Background(), g, EscolhaDescartar)
	if err != nil || !fecha {
		t.Fatalf("Descartar: fecha = %v, err = %v", fecha, err)
	}
	if len(g.pedidos) != 0 || e.Editado() {
		t.Fatalf("Descartar gravou %d ou deixou pendência", len(g.pedidos))
	}
}

// Cancelar não fecha, não grava e mantém as pendências.
func TestRespondeCancelar(t *testing.T) {
	e := novoComDuas(t)
	g := &gravadorStub{}
	fecha, err := e.Responde(context.Background(), g, EscolhaCancelar)
	if err != nil || fecha {
		t.Fatalf("Cancelar: fecha = %v, err = %v; quer false", fecha, err)
	}
	if len(g.pedidos) != 0 || len(e.Pendentes()) != 2 {
		t.Fatal("Cancelar gravou ou mexeu nas pendências")
	}
}

// Desfazer até zerar faz Editado voltar a falso, então o fechar não pergunta de novo.
func TestDesfazerZeraEditado(t *testing.T) {
	e := novoComDuas(t)
	e.Desfaz()
	e.Desfaz()
	if e.Editado() || e.AoFechar() != DecisaoFechar {
		t.Fatal("pilha zerada por Desfaz ainda marca alteração")
	}
}

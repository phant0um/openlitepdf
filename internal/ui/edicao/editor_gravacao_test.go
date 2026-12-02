package edicao

import (
	"context"
	"errors"
	"testing"

	"openlitepdf/internal/domain"
)

// seamMedia é a página de 612x792 pt que os testes do seam usam para validar as anotações.
var seamMedia = domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}

// seamAnotacao monta uma marcação válida na página 1, com o primeiro quad em x. Mesmo formato do
// gravadorStub de editor_test.go, mas local a este arquivo para o seam não depender do stub.
func seamAnotacao(x float64) domain.Annotation {
	q := domain.Quad{x, 700, x + 50, 700, x, 712, x + 50, 712}
	return domain.Annotation{Page: 1, Type: domain.Highlight, Quads: []domain.Quad{q}}
}

// TestIniciaSalvarRecusaSegundoSave prova que um segundo save enquanto o primeiro grava é recusado.
// É o caso do Cmd+S repetido: sem a recusa, a mesma anotação sairia duas vezes para o worker.
func TestIniciaSalvarRecusaSegundoSave(t *testing.T) {
	ed := NovoEditor()
	if err := ed.Adiciona(seamAnotacao(10), 1, seamMedia); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := ed.IniciaSalvar(); !ok || err != nil {
		t.Fatalf("primeiro IniciaSalvar: ok %v, err %v", ok, err)
	}
	if _, _, err := ed.IniciaSalvar(); !errors.Is(err, ErrSalvandoEmAndamento) {
		t.Errorf("segundo IniciaSalvar: erro %v, quer ErrSalvandoEmAndamento", err)
	}
}

// TestEdicaoEnquantoGravaFicaRecusadaOuNoFim prova a regra do que o usuário faz durante o save:
// Desfaz, Refaz e Descartar são recusados (mexeriam na frente da fila que está sendo gravada);
// Adiciona entra no fim e não some.
func TestEdicaoEnquantoGravaFicaRecusadaOuNoFim(t *testing.T) {
	ed := NovoEditor()
	if err := ed.Adiciona(seamAnotacao(10), 1, seamMedia); err != nil {
		t.Fatal(err)
	}
	p, ok, err := ed.IniciaSalvar()
	if !ok || err != nil {
		t.Fatalf("IniciaSalvar: ok %v, err %v", ok, err)
	}
	if ed.Desfaz() {
		t.Error("Desfaz aceito enquanto grava: mexe na anotação que está no worker")
	}
	if ed.Refaz() {
		t.Error("Refaz aceito enquanto grava")
	}
	if fecha, err := ed.Responde(context.Background(), &gravadorStub{}, EscolhaDescartar); fecha || !errors.Is(err, ErrSalvandoEmAndamento) {
		t.Errorf("Descartar enquanto grava: fecha %v, err %v; quer recusa", fecha, err)
	}
	if err := ed.Adiciona(seamAnotacao(100), 1, seamMedia); err != nil {
		t.Fatalf("Adiciona enquanto grava recusado: %v", err)
	}
	if _, err := ed.RegistraSalvar(p, Resposta{}, nil); err != nil {
		t.Fatalf("RegistraSalvar: %v", err)
	}
	// A nova anotação ficou no fim: a que foi gravada saiu e a segunda continua pendente.
	if n := len(ed.Pendentes()); n != 1 {
		t.Fatalf("pendentes %d, quer 1 (a nova)", n)
	}
	if x := ed.Pendentes()[0].Quads[0][0]; x != 100 {
		t.Errorf("sobrou a anotação em x=%v, quer a nova em x=100", x)
	}
}

// TestSeamGravaTudoEmDuasMetades roda o seam à mão (IniciaSalvar, Grava, RegistraSalvar) e prova que
// o resultado é o mesmo de Salvar: as anotações saem na ordem, a pilha fica limpa e nada sobra.
func TestSeamGravaTudoEmDuasMetades(t *testing.T) {
	ed := NovoEditor()
	for _, x := range []float64{10, 100, 200} {
		if err := ed.Adiciona(seamAnotacao(x), 1, seamMedia); err != nil {
			t.Fatal(err)
		}
	}
	var gravadas []float64
	for {
		p, ok, err := ed.IniciaSalvar()
		if err != nil {
			t.Fatalf("IniciaSalvar: %v", err)
		}
		if !ok {
			break
		}
		gravadas = append(gravadas, p.Anotacao.Quads[0][0])
		if dup, err := ed.RegistraSalvar(p, Resposta{}, nil); err != nil || dup {
			t.Fatalf("RegistraSalvar: dup %v, err %v", dup, err)
		}
	}
	if len(gravadas) != 3 || gravadas[0] != 10 || gravadas[2] != 200 {
		t.Errorf("ordem gravada %v, quer [10 100 200]", gravadas)
	}
	if ed.Editado() {
		t.Error("editado depois de salvar tudo: o save não zerou a pilha")
	}
}

// TestSeamErroMantemPendenteELibera prova que um erro do Grava deixa a anotação pendente e libera o
// save: o próximo IniciaSalvar entrega a mesma anotação, sem ficar preso em "gravando".
func TestSeamErroMantemPendenteELibera(t *testing.T) {
	ed := NovoEditor()
	if err := ed.Adiciona(seamAnotacao(10), 1, seamMedia); err != nil {
		t.Fatal(err)
	}
	p, _, _ := ed.IniciaSalvar()
	falha := errors.New("worker caiu")
	if _, err := ed.RegistraSalvar(p, Resposta{}, falha); !errors.Is(err, falha) {
		t.Fatalf("RegistraSalvar: erro %v, quer %v", err, falha)
	}
	if !ed.Editado() {
		t.Error("erro de gravação tirou a anotação da pendência")
	}
	again, ok, err := ed.IniciaSalvar()
	if !ok || err != nil || again.Anotacao.Quads[0][0] != 10 {
		t.Errorf("depois do erro, IniciaSalvar: ok %v, err %v; quer a mesma anotação de volta", ok, err)
	}
}

// TestSeamDuplicataConfirmadaSaiComPermissao prova o caminho "Anotar mesmo assim" pelo seam: a
// duplicata para, Confirma marca a permissão, e o próximo pedido sai com AllowDuplicate.
func TestSeamDuplicataConfirmadaSaiComPermissao(t *testing.T) {
	ed := NovoEditor()
	if err := ed.Adiciona(seamAnotacao(10), 1, seamMedia); err != nil {
		t.Fatal(err)
	}
	p, _, _ := ed.IniciaSalvar()
	if dup, err := ed.RegistraSalvar(p, Resposta{Duplicata: true}, nil); !dup || err != nil {
		t.Fatalf("RegistraSalvar da duplicata: dup %v, err %v", dup, err)
	}
	if err := ed.Confirma(); err != nil {
		t.Fatalf("Confirma: %v", err)
	}
	p2, ok, err := ed.IniciaSalvar()
	if !ok || err != nil || !p2.AllowDuplicate {
		t.Errorf("pedido depois de confirmar: ok %v, err %v, AllowDuplicate %v; quer permissão", ok, err, p2.AllowDuplicate)
	}
}

// TestRegistraSalvarRecusaFrenteTrocada prova que a conferência da frente pega uma resposta de outra
// anotação. Não dá para chegar lá pela API pública (Desfaz é recusado), então o teste entrega um
// pedido falso, e o erro tem de aparecer em vez de tirar a anotação errada da pendência.
func TestRegistraSalvarRecusaFrenteTrocada(t *testing.T) {
	ed := NovoEditor()
	if err := ed.Adiciona(seamAnotacao(10), 1, seamMedia); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ed.IniciaSalvar(); err != nil {
		t.Fatal(err)
	}
	falso := Pedido{Anotacao: seamAnotacao(999)}
	if _, err := ed.RegistraSalvar(falso, Resposta{}, nil); !errors.Is(err, ErrPendenciaMudou) {
		t.Errorf("RegistraSalvar com pedido de outra anotação: erro %v, quer ErrPendenciaMudou", err)
	}
	if n := len(ed.Pendentes()); n != 1 {
		t.Errorf("pendentes %d, quer 1: nada deveria ter saído", n)
	}
}

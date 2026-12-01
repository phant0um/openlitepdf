package ui

import (
	"context"
	"testing"

	"openlitepdf/internal/ui/edicao"
)

// TestEscolheTroca fixa o mapa de botão para escolha. WHY o -1 cai em Cancelar: sem resposta, o
// documento atual não pode ser descartado nem gravado sem a pessoa ter dito isso.
func TestEscolheTroca(t *testing.T) {
	casos := []struct {
		i    int
		want edicao.Escolha
	}{
		{-1, edicao.EscolhaCancelar},
		{0, edicao.EscolhaSalvar},
		{1, edicao.EscolhaDescartar},
		{2, edicao.EscolhaCancelar},
	}
	for _, c := range casos {
		if got := escolheTroca(c.i); got != c.want {
			t.Errorf("escolheTroca(%d) = %v, quer %v", c.i, got, c.want)
		}
	}
}

// nuncaDuplicata é a pergunta de duplicata que não deve ser chamada nos testes de troca: os casos
// abaixo não geram duplicata, então o teste falha se o salvamento pedir confirmação à toa.
func nuncaDuplicata(t *testing.T) func() int {
	return func() int { t.Error("pergunta de duplicata inesperada"); return -1 }
}

// TestPodeTrocarSemPendenciaNaoPergunta prova que um documento sem alteração troca sem incomodar a
// pessoa. Perguntar aqui seria ruído em todo Cmd+O.
func TestPodeTrocarSemPendenciaNaoPergunta(t *testing.T) {
	ed := edicao.NovoEditor()
	g := &gravadorFalso{dupX: -1}
	perguntas := 0
	ok, err := podeTrocar(context.Background(), ed, g, func() edicao.Escolha { perguntas++; return edicao.EscolhaCancelar }, nuncaDuplicata(t), semTrava)
	if err != nil || !ok {
		t.Fatalf("podeTrocar = (%v, %v), quer (true, nil)", ok, err)
	}
	if perguntas != 0 {
		t.Errorf("perguntou %d vezes sem pendência, quer 0", perguntas)
	}
}

// TestPodeTrocarDescartaSegue prova que Descartar troca o documento e joga a pendência fora sem
// gravar nada.
func TestPodeTrocarDescartaSegue(t *testing.T) {
	ed := edicao.NovoEditor()
	if err := ed.Adiciona(anotacaoEm(100), 1, mediaPagina); err != nil {
		t.Fatal(err)
	}
	g := &gravadorFalso{dupX: -1}
	ok, err := podeTrocar(context.Background(), ed, g, func() edicao.Escolha { return edicao.EscolhaDescartar }, nuncaDuplicata(t), semTrava)
	if err != nil || !ok {
		t.Fatalf("podeTrocar = (%v, %v), quer (true, nil)", ok, err)
	}
	if len(g.gravadas) != 0 || ed.Editado() {
		t.Errorf("gravadas %d (quer 0), editado %v (quer false)", len(g.gravadas), ed.Editado())
	}
}

// TestPodeTrocarCancelaMantemDocumento prova que Cancelar não troca o documento e não grava nada:
// as pendências continuam no editor para a pessoa decidir depois.
func TestPodeTrocarCancelaMantemDocumento(t *testing.T) {
	ed := edicao.NovoEditor()
	if err := ed.Adiciona(anotacaoEm(100), 1, mediaPagina); err != nil {
		t.Fatal(err)
	}
	g := &gravadorFalso{dupX: -1}
	ok, err := podeTrocar(context.Background(), ed, g, func() edicao.Escolha { return edicao.EscolhaCancelar }, nuncaDuplicata(t), semTrava)
	if err != nil || ok {
		t.Fatalf("podeTrocar = (%v, %v), quer (false, nil)", ok, err)
	}
	if len(g.gravadas) != 0 || !ed.Editado() {
		t.Errorf("gravadas %d (quer 0), editado %v (quer true)", len(g.gravadas), ed.Editado())
	}
}

// TestPodeTrocarSalvaGrava prova que Salvar grava a pendência antes de liberar a troca. Sem a
// gravação, a troca descartaria o trabalho que a pessoa mandou salvar.
func TestPodeTrocarSalvaGrava(t *testing.T) {
	ed := edicao.NovoEditor()
	if err := ed.Adiciona(anotacaoEm(100), 1, mediaPagina); err != nil {
		t.Fatal(err)
	}
	g := &gravadorFalso{dupX: -1}
	ok, err := podeTrocar(context.Background(), ed, g, func() edicao.Escolha { return edicao.EscolhaSalvar }, nuncaDuplicata(t), semTrava)
	if err != nil || !ok {
		t.Fatalf("podeTrocar = (%v, %v), quer (true, nil)", ok, err)
	}
	if len(g.gravadas) != 1 || ed.Editado() {
		t.Errorf("gravadas %d (quer 1), editado %v (quer false)", len(g.gravadas), ed.Editado())
	}
}

// TestPodeTrocarSalvarComDuplicataCancelada prova que, se a pessoa cancela o aviso de duplicata
// durante o Salvar da troca, o documento atual fica aberto com a anotação ainda pendente.
func TestPodeTrocarSalvarComDuplicataCancelada(t *testing.T) {
	ed := edicao.NovoEditor()
	if err := ed.Adiciona(anotacaoEm(10), 1, mediaPagina); err != nil {
		t.Fatal(err)
	}
	g := &gravadorFalso{dupX: 10}
	ok, err := podeTrocar(context.Background(), ed, g, func() edicao.Escolha { return edicao.EscolhaSalvar }, func() int { return 1 }, semTrava)
	if err != nil || ok {
		t.Fatalf("podeTrocar = (%v, %v), quer (false, nil)", ok, err)
	}
	if len(g.gravadas) != 0 || !ed.Editado() {
		t.Errorf("gravadas %d (quer 0), editado %v (quer true)", len(g.gravadas), ed.Editado())
	}
}

// TestPerguntaTrocaRodaForaDaTrava protege contra o mesmo deadlock do Cmd+S, agora na troca: a
// pergunta é NSAlert e precisa da main thread, que pode estar esperando e.mu. Se escolhe rodar com
// a trava presa, o teste reprova. HOW: travado marca "dentro" enquanto roda o trecho.
func TestPerguntaTrocaRodaForaDaTrava(t *testing.T) {
	ed := edicao.NovoEditor()
	if err := ed.Adiciona(anotacaoEm(100), 1, mediaPagina); err != nil {
		t.Fatal(err)
	}
	g := &gravadorFalso{dupX: -1}
	dentro := false
	travado := func(f func()) { dentro = true; f(); dentro = false }
	perguntas := 0
	escolhe := func() edicao.Escolha {
		perguntas++
		if dentro {
			t.Error("pergunta de troca rodou com a trava presa: deadlock com a main thread")
		}
		return edicao.EscolhaCancelar
	}
	if _, err := podeTrocar(context.Background(), ed, g, escolhe, nuncaDuplicata(t), travado); err != nil {
		t.Fatal(err)
	}
	if perguntas != 1 {
		t.Fatalf("perguntou %d vezes, quer 1", perguntas)
	}
}

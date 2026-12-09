package ui

import (
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/ui/edicao"
)

// Tabela da regra de habilitação (AC13.3). Cada caso fixa o estado da janela e diz quais ações têm
// de ficar ativas e quais têm de ficar apagadas. A regra real tem de bater com a tabela inteira.
// WHY a tabela escrita à mão e não derivada da regra: se a tabela copiasse a regra, um erro na regra
// passaria igual nos dois lados. Cada linha aqui é uma afirmação do que a pessoa vê.

// acoesSempre são as ações que não mudam com o estado: Abrir, Salvar e Fechar (AC13.3), e as que
// nunca foram gated (copiar texto, cancelar Seleção, voltar e avançar Cmd+[/]). Qualquer regra tem de
// deixá-las ativas, com ou sem documento.
var acoesSempre = []domain.Action{
	domain.ActOpen, domain.ActSave, domain.ActClose,
	domain.ActCopy, domain.ActCancelSelection, domain.ActBack, domain.ActForward,
}

// acoesComDocumento pedem só documento aberto: navegação, zoom, anotação de nota, busca, exportação
// e impressão. Nota não pede Seleção porque é colocada no ponto clicado.
var acoesComDocumento = []domain.Action{
	domain.ActPrevPage, domain.ActNextPage, domain.ActZoomOut, domain.ActZoomIn,
	domain.ActHighlight, domain.ActUnderline, domain.ActNote, domain.ActFind,
	domain.ActExportAnnots, domain.ActPrint,
}

// acoesComSelecao pedem documento e Seleção: copiar a citação lê o texto selecionado. Destacar e
// Sublinhar não entram: trocam a ferramenta de arrasto e funcionam sem Seleção.
var acoesComSelecao = []domain.Action{domain.ActCopyCitation}

// caso é uma linha da tabela: um estado e as ações que ele deixa ativas e apagadas.
type caso struct {
	nome     string
	s        estadoAcoes
	ativas   []domain.Action
	apagadas []domain.Action
}

// junta concatena listas de ações sem mexer nelas. Cada caso monta a sua lista, e um append direto
// na lista compartilhada corromperia o caso seguinte.
func junta(listas ...[]domain.Action) []domain.Action {
	var out []domain.Action
	for _, l := range listas {
		out = append(out, l...)
	}
	return out
}

func casosHabilitada() []caso {
	return []caso{
		{
			nome:     "sem documento",
			s:        estadoAcoes{},
			ativas:   acoesSempre,
			apagadas: junta(acoesComDocumento, acoesComSelecao, []domain.Action{domain.ActUndo, domain.ActRedo}),
		},
		{
			nome:     "documento sem seleção e sem pilha",
			s:        estadoAcoes{temDocumento: true},
			ativas:   junta(acoesSempre, acoesComDocumento),
			apagadas: junta(acoesComSelecao, []domain.Action{domain.ActUndo, domain.ActRedo}),
		},
		{
			nome:     "documento com seleção, sem pilha",
			s:        estadoAcoes{temDocumento: true, temSelecao: true},
			ativas:   junta(acoesSempre, acoesComDocumento, acoesComSelecao),
			apagadas: []domain.Action{domain.ActUndo, domain.ActRedo},
		},
		{
			nome:     "documento com pilha de desfazer, sem seleção",
			s:        estadoAcoes{temDocumento: true, podeDesfazer: true},
			ativas:   junta(acoesSempre, acoesComDocumento, []domain.Action{domain.ActUndo}),
			apagadas: junta(acoesComSelecao, []domain.Action{domain.ActRedo}),
		},
		{
			nome:     "documento com pilha de refazer, sem seleção",
			s:        estadoAcoes{temDocumento: true, podeRefazer: true},
			ativas:   junta(acoesSempre, acoesComDocumento, []domain.Action{domain.ActRedo}),
			apagadas: junta(acoesComSelecao, []domain.Action{domain.ActUndo}),
		},
		{
			nome:     "documento com seleção e as duas pilhas",
			s:        estadoAcoes{temDocumento: true, temSelecao: true, podeDesfazer: true, podeRefazer: true},
			ativas:   junta(acoesSempre, acoesComDocumento, acoesComSelecao, []domain.Action{domain.ActUndo, domain.ActRedo}),
			apagadas: nil,
		},
		{
			// Estado inconsistente de propósito: as flags de edição estão acesas, mas não há documento.
			// Prova que temDocumento é condição obrigatória e que Undo/Redo/Seleção não furam a regra.
			nome:     "sem documento, com seleção e pilhas acesas",
			s:        estadoAcoes{temSelecao: true, podeDesfazer: true, podeRefazer: true},
			ativas:   acoesSempre,
			apagadas: junta(acoesComDocumento, acoesComSelecao, []domain.Action{domain.ActUndo, domain.ActRedo}),
		},
	}
}

// divergenciasHabilitada roda a regra contra a tabela inteira e devolve cada linha que não bate.
// Devolve lista em vez de falhar direto: o negativo plantado precisa de um resultado que possa ser
// conferido (vazio ou não), e um t.Errorf não se confere de dentro de outro teste.
func divergenciasHabilitada(regra func(domain.Action, estadoAcoes) bool) []string {
	var out []string
	for _, c := range casosHabilitada() {
		for _, a := range c.ativas {
			if !regra(a, c.s) {
				out = append(out, c.nome+": "+nomeAcao(a)+" deveria estar ativa")
			}
		}
		for _, a := range c.apagadas {
			if regra(a, c.s) {
				out = append(out, c.nome+": "+nomeAcao(a)+" deveria estar apagada")
			}
		}
	}
	return out
}

// nomeAcao dá um rótulo legível para a mensagem de erro. Número cru do iota não diz nada a quem lê o
// relatório.
func nomeAcao(a domain.Action) string {
	return map[domain.Action]string{
		domain.ActOpen: "Abrir", domain.ActSave: "Salvar", domain.ActClose: "Fechar",
		domain.ActUndo: "Desfazer", domain.ActRedo: "Refazer",
		domain.ActHighlight: "Destacar", domain.ActUnderline: "Sublinhar",
		domain.ActCopyCitation: "Copiar como citação", domain.ActNote: "Nota",
		domain.ActPrevPage: "Página anterior", domain.ActNextPage: "Próxima página",
		domain.ActZoomOut: "Diminuir zoom", domain.ActZoomIn: "Aumentar zoom",
		domain.ActFind: "Buscar", domain.ActExportAnnots: "Exportar anotações",
		domain.ActPrint: "Imprimir", domain.ActCopy: "Copiar",
		domain.ActCancelSelection: "Cancelar seleção", domain.ActBack: "Voltar",
		domain.ActForward: "Avançar",
	}[a]
}

// TestAcaoHabilitadaEmTabela é o teste principal: a regra real bate com a tabela em todos os estados.
func TestAcaoHabilitadaEmTabela(t *testing.T) {
	if d := divergenciasHabilitada(acaoHabilitadaEm); len(d) > 0 {
		for _, linha := range d {
			t.Error(linha)
		}
	}
}

// TestNegativoPlantadoSempreAtiva: uma regra que devolve sempre ativo tem de reprovar o verificador.
// Sem isso, a tabela poderia estar verde mesmo com um verificador que não confere nada.
func TestNegativoPlantadoSempreAtiva(t *testing.T) {
	sempre := func(domain.Action, estadoAcoes) bool { return true }
	if len(divergenciasHabilitada(sempre)) == 0 {
		t.Fatal("regra que devolve sempre ativo passou pela tabela: o verificador não confere nada")
	}
}

// TestNegativoPlantadoSemPilhaDesfazer: a regra que esquece podeDesfazer (o mutante da task) tem de
// reprovar. Desfazer ficaria ativo sem nada a desfazer.
func TestNegativoPlantadoSemPilhaDesfazer(t *testing.T) {
	semPilha := func(a domain.Action, s estadoAcoes) bool {
		if a == domain.ActUndo {
			return s.temDocumento
		}
		return acaoHabilitadaEm(a, s)
	}
	if len(divergenciasHabilitada(semPilha)) == 0 {
		t.Fatal("regra sem a condição de podeDesfazer passou pela tabela")
	}
}

// TestHabilitadaLeAtomicos prova que o Habilitada do AppKit lê as flags atômicas e não um valor
// fixo. Negativo plantado: sem o estadoAcoesAtomico, a citação ficaria sempre apagada ou sempre ativa.
func TestHabilitadaLeAtomicos(t *testing.T) {
	e := &estado{}
	cb := e.callbacksMac()
	if cb.Habilitada(domain.ActCopyCitation) {
		t.Fatal("Copiar como citação ativo sem documento e sem Seleção")
	}
	e.temDocumento.Store(true)
	if cb.Habilitada(domain.ActCopyCitation) {
		t.Fatal("Copiar como citação ativo com documento e sem Seleção")
	}
	e.temSelecao.Store(true)
	if !cb.Habilitada(domain.ActCopyCitation) {
		t.Fatal("Copiar como citação apagado com documento e com Seleção")
	}
}

// TestAtomicosSeguemSelecaoEPilha prova que os atômicos mudam quando a Seleção muda e quando uma
// anotação é desfeita e refeita, pelo caminho que a janela usa de verdade (aplicaSelecaoLocked,
// Adiciona, aplicaEdicao e sincronizaEditadoLocked). Sem janela: sincronizaEditadoLocked com view zero
// não toca o AppKit. Negativo plantado: tirar a gravação de temSelecao reprova o primeiro bloco.
func TestAtomicosSeguemSelecaoEPilha(t *testing.T) {
	media := domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}
	e := &estado{anota: &anotacao{
		ed:    edicao.NovoEditor(),
		infos: []engine.PageInfo{{MediaBox: media}},
	}}
	// WHY o quad dentro do MediaBox: Adiciona valida o quad contra a página; um quad fora seria recusado
	// e o teste não chegaria a mudar a pilha.
	quad := domain.Quad{10, 10, 100, 10, 100, 20, 10, 20}
	e.sincronizaAcoesLocked()

	// Seleção: o arrasto que pega texto grava quads e acende temSelecao.
	e.aplicaSelecaoLocked(1, []domain.Quad{quad}, nil)
	if !e.temSelecao.Load() {
		t.Fatal("temSelecao apagado depois de uma Seleção com quads")
	}
	// WHY erro do motor também apaga: texto que não se pôde ler não pode deixar o botão aceso.
	e.aplicaSelecaoLocked(1, nil, errTesteSelecao{})
	if e.temSelecao.Load() {
		t.Fatal("temSelecao aceso depois de erro do motor")
	}

	// Pilha: uma marcação entra na pilha e acende Desfazer.
	ann := domain.Annotation{Page: 1, Type: domain.Highlight, Quads: []domain.Quad{quad}}
	if err := e.anota.ed.Adiciona(ann, 1, media); err != nil {
		t.Fatalf("Adiciona recusou quad válido: %v", err)
	}
	e.sincronizaEditadoLocked()
	if !e.podeDesfazer.Load() || e.podeRefazer.Load() {
		t.Fatal("após Adiciona: Desfazer devia estar aceso e Refazer apagado")
	}

	// Desfazer: a anotação sai da pilha e vai para o ramo de refazer. Mesmo caminho que aplicaAcao.
	e.anota.aplicaEdicao(domain.ActUndo)
	e.sincronizaEditadoLocked()
	if e.podeDesfazer.Load() || !e.podeRefazer.Load() {
		t.Fatal("após Desfazer: Desfazer devia apagar e Refazer acender")
	}

	// Refazer: a anotação volta e o ramo de refazer esvazia.
	e.anota.aplicaEdicao(domain.ActRedo)
	e.sincronizaEditadoLocked()
	if !e.podeDesfazer.Load() || e.podeRefazer.Load() {
		t.Fatal("após Refazer: Desfazer devia acender e Refazer apagar")
	}
}

// errTesteSelecao é o erro de motor que o teste injeta em aplicaSelecaoLocked.
type errTesteSelecao struct{}

func (errTesteSelecao) Error() string { return "erro de teste" }

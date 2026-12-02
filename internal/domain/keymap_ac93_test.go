package domain

import "testing"

// atalhoAC93 fixa a tecla principal de cada ação do AC9.3, escrita à mão a partir da spec. HOW: o
// teste não lê DefaultKeymap para montar a lista. WHY: se o default trocasse um atalho e o teste
// acompanhasse a troca, nenhum gate reprovaria a mudança; a verdade mora na spec.
var atalhoAC93 = []struct {
	nome string
	acao Action
	k    Key
}{
	{"abrir", ActOpen, Key{ModCmd, "O"}},
	{"salvar", ActSave, Key{ModCmd, "S"}},
	{"fechar", ActClose, Key{ModCmd, "W"}},
	{"buscar", ActFind, Key{ModCmd, "F"}},
	{"próxima ocorrência", ActNextMatch, Key{ModCmd, "G"}},
	{"ocorrência anterior", ActPrevMatch, Key{ModCmd | ModShift, "G"}},
	{"página seguinte", ActNextPage, Key{Name: "Right"}},
	{"página anterior", ActPrevPage, Key{Name: "Left"}},
	{"início", ActHome, Key{Name: "Home"}},
	{"fim", ActEnd, Key{Name: "End"}},
	{"rolar acima", ActScrollUp, Key{Name: "Up"}},
	{"rolar abaixo", ActScrollDown, Key{Name: "Down"}},
	{"zoom mais", ActZoomIn, Key{ModCmd, "="}},
	{"zoom menos", ActZoomOut, Key{ModCmd, "-"}},
	{"zoom real", ActZoomActual, Key{ModCmd, "0"}},
	{"highlight", ActHighlight, Key{Name: "H"}},
	{"sublinhado", ActUnderline, Key{Name: "U"}},
	{"nota", ActNote, Key{Name: "N"}},
	{"desfazer", ActUndo, Key{ModCmd, "Z"}},
	{"refazer", ActRedo, Key{ModCmd | ModShift, "Z"}},
	{"cancelar seleção", ActCancelSelection, Key{Name: "Escape"}},
	{"voltar", ActBack, Key{ModCmd, "["}},
	{"avançar", ActForward, Key{ModCmd, "]"}},
	{"copiar", ActCopy, Key{ModCmd, "C"}},
	{"imprimir", ActPrint, Key{ModCmd, "P"}},
}

// TestAtalhoPrincipalDeCadaAcaoAC93 prova a tabela inteira contra o keymap resolvido com foco no
// documento. WHY FocusDocument: é o caso em que toda ação deve disparar; o campo de texto é coberto
// em outro teste, e Cmd+C no campo é da T059.
func TestAtalhoPrincipalDeCadaAcaoAC93(t *testing.T) {
	m := mustKeymap(t)
	for _, c := range atalhoAC93 {
		got, ok := m.Resolve(c.k, FocusDocument)
		if !ok || got != c.acao {
			t.Errorf("%s: Resolve(%s) = (%v, %v); quer (%v, true)", c.nome, c.k, got, ok, c.acao)
		}
	}
}

// TestEdicaoNoCampoNaoChegaAoApp prova que Cmd+Z e Cmd+Shift+Z ficam com o texto do campo quando ele
// tem o foco. WHY: o Editor do Gio desfaz a digitação; se o app tomasse a tecla, o usuário desfaria
// uma anotação ao apagar uma letra da busca (AC9.1 e AC9.3). O negativo é a marca DocumentOnly.
func TestEdicaoNoCampoNaoChegaAoApp(t *testing.T) {
	m := mustKeymap(t)
	for _, k := range []Key{{ModCmd, "Z"}, {ModCmd | ModShift, "Z"}} {
		if act, ok := m.Resolve(k, FocusTextField); ok {
			t.Errorf("%s com campo focado foi para o app como %v; quer false", k, act)
		}
	}
}

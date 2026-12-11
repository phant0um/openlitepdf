package domain

import (
	"errors"
	"strings"
	"testing"
)

// todasAcoes é a lista do AC9.3 escrita à mão, e não lida de requiredActions. Se o teste
// reusasse a lista do código, uma ação esquecida nas duas listas passaria sem ninguém ver.
var todasAcoes = []Action{
	ActOpen, ActSave, ActClose, ActFind, ActNextMatch, ActPrevMatch,
	ActNextPage, ActPrevPage, ActHome, ActEnd, ActScrollUp, ActScrollDown,
	ActZoomIn, ActZoomOut, ActZoomActual, ActHighlight, ActUnderline, ActNote,
	ActUndo, ActRedo, ActCancelSelection, ActBack, ActForward, ActCopy, ActPrint,
	// v0.2 (AC10.6): copiar como citação, Cmd+Shift+C. Liberado por Michel em 2026-12-09.
	ActCopyCitation,
	// v0.4 (AC18.1): mostrar e esconder o painel, Cmd+Option+A. Liberado por Michel em 2026-12-09.
	ActTogglePanel,
	// v0.4 (AC19.3): excluir a Anotação selecionada, Delete. Liberado por Michel em 2026-12-09.
	ActDeleteAnnot,
	// v0.5 (AC23.1): mostrar e esconder o painel de busca, Cmd+Shift+F. Liberado por Michel em 2026-12-10.
	ActToggleSearchPanel,
}

// indiceDe acha a posição do binding de uma ação. Os negativos plantados mexem nele
// pelo índice, então ele precisa existir no default: o teste de presença garante isso.
func indiceDe(bs []Binding, a Action) int {
	for i, b := range bs {
		if b.Action == a {
			return i
		}
	}
	return -1
}

func mustKeymap(t *testing.T) Keymap {
	t.Helper()
	m, err := NewKeymap(DefaultKeymap())
	if err != nil {
		t.Fatalf("NewKeymap(DefaultKeymap()): %v", err)
	}
	return m
}

func TestDefaultKeymapValido(t *testing.T) {
	if _, err := NewKeymap(DefaultKeymap()); err != nil {
		t.Fatalf("DefaultKeymap reprovado: %v", err)
	}
}

func TestDefaultKeymapTemAsVinteESeisAcoes(t *testing.T) {
	presentes := map[Action]bool{}
	for _, b := range DefaultKeymap() {
		presentes[b.Action] = true
	}
	// 29 desde a v0.5 (AC23.1, painel de busca). Liberado por Michel em 2026-12-10.
	if len(todasAcoes) != 29 {
		t.Fatalf("lista de teste tem %d ações, quer 29", len(todasAcoes))
	}
	for _, a := range todasAcoes {
		if !presentes[a] {
			t.Errorf("ação %v sem binding no default", a)
		}
	}
	if len(presentes) != 29 {
		t.Errorf("default tem %d ações distintas, quer 29", len(presentes))
	}
}

// Verificação independente da validação: conta cada tecla (primária e alias) num map
// próprio. Se ValidateKeymap e este teste concordarem, a regra de "uma tecla, uma ação" vale.
func TestNenhumaTeclaDuplicadaNoDefault(t *testing.T) {
	contagem := map[Key]int{}
	for _, b := range DefaultKeymap() {
		contagem[b.Primary]++
		for _, a := range b.Aliases {
			contagem[a]++
		}
	}
	for k, n := range contagem {
		if n != 1 {
			t.Errorf("tecla %s aparece %d vezes; quer 1", k, n)
		}
	}
}

// Negativo plantado (AC9.3): o validador só vale se reprovar cada defeito de verdade.
// Cada caso estraga uma cópia do default de um jeito e exige ErrKeymap.
func TestValidateKeymapNegativoPlantado(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(bs []Binding) []Binding
	}{
		{"H também como alias de fechar", func(bs []Binding) []Binding {
			i := indiceDe(bs, ActClose)
			bs[i].Aliases = append(bs[i].Aliases, Key{Name: "H"})
			return bs
		}},
		{"ação repetida", func(bs []Binding) []Binding {
			bs[1].Action = bs[0].Action
			return bs
		}},
		{"primária vazia", func(bs []Binding) []Binding {
			bs[0].Primary = Key{}
			return bs
		}},
		{"ação removida", func(bs []Binding) []Binding {
			return bs[1:]
		}},
		{"ação zero", func(bs []Binding) []Binding {
			bs[0].Action = 0
			return bs
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateKeymap(c.mutate(DefaultKeymap()))
			if !errors.Is(err, ErrKeymap) {
				t.Fatalf("ValidateKeymap aceitou o defeito %q (err=%v); o gate não reprovou", c.name, err)
			}
		})
	}
}

// A mensagem de conflito precisa dizer qual tecla e quais ações brigam; sem isso o
// desenvolvedor que lê o erro não sabe onde corrigir.
func TestErroDeConflitoNomeiaTeclaEAcoes(t *testing.T) {
	bs := DefaultKeymap()
	i := indiceDe(bs, ActClose)
	bs[i].Aliases = append(bs[i].Aliases, Key{Name: "H"})
	err := ValidateKeymap(bs)
	if err == nil {
		t.Fatal("conflito H não reprovado")
	}
	for _, want := range []string{"H", "close", "highlight"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("erro %q não cita %q", err, want)
		}
	}
}

func TestResolve(t *testing.T) {
	m := mustKeymap(t)
	cases := []struct {
		name string
		k    Key
		f    Focus
		want Action
		ok   bool
	}{
		// Atalho global: o campo de busca não pode engolir Cmd+S.
		{"Cmd+S no campo chega a salvar", Key{Mods: ModCmd, Name: "S"}, FocusTextField, ActSave, true},
		{"H no documento anota", Key{Name: "H"}, FocusDocument, ActHighlight, true},
		// Com foco no campo, digitar h é texto: o widget é que trata.
		{"H no campo não anota", Key{Name: "H"}, FocusTextField, 0, false},
		{"U no campo não anota", Key{Name: "U"}, FocusTextField, 0, false},
		{"N no campo não anota", Key{Name: "N"}, FocusTextField, 0, false},
		{"Cmd+C no campo copia o campo", Key{Mods: ModCmd, Name: "C"}, FocusTextField, 0, false},
		{"Cmd+C no documento copia a seleção", Key{Mods: ModCmd, Name: "C"}, FocusDocument, ActCopy, true},
		{"PageDown é alias de página seguinte", Key{Name: "PageDown"}, FocusDocument, ActNextPage, true},
		{"Cmd+Shift+= é alias de zoom mais", Key{Mods: ModCmd | ModShift, Name: "="}, FocusDocument, ActZoomIn, true},
		{"Cmd+Up é alias de início", Key{Mods: ModCmd, Name: "Up"}, FocusDocument, ActHome, true},
		{"h minúsculo resolve highlight", Key{Name: "h"}, FocusDocument, ActHighlight, true},
		// Shift+H é outra tecla: não está declarada, então não resolve.
		{"Shift+H não é H", Key{Mods: ModShift, Name: "H"}, FocusDocument, 0, false},
		{"tecla não declarada", Key{Mods: ModCmd, Name: "Q"}, FocusDocument, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := m.Resolve(c.k, c.f)
			if ok != c.ok || got != c.want {
				t.Fatalf("Resolve(%s) = (%v, %v), quer (%v, %v)", c.k, got, ok, c.want, c.ok)
			}
		})
	}
}

func TestKeyString(t *testing.T) {
	cases := []struct {
		name string
		k    Key
		want string
	}{
		{"Cmd+Shift+Z", Key{Mods: ModCmd | ModShift, Name: "Z"}, "Cmd+Shift+Z"},
		{"Escape sem modificador", Key{Name: "Escape"}, "Escape"},
		// Ordem fixa Cmd, Ctrl, Alt, Shift: menu e mensagem precisam de string estável.
		{"ordem fixa com todos os modificadores", Key{Mods: ModCtrl | ModAlt | ModShift | ModCmd, Name: "X"}, "Cmd+Ctrl+Alt+Shift+X"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.k.String(); got != c.want {
				t.Fatalf("String() = %q, quer %q", got, c.want)
			}
		})
	}
}

func TestActionStringUnicoENaoVazio(t *testing.T) {
	vistos := map[string]Action{}
	for _, a := range todasAcoes {
		s := a.String()
		if s == "" || strings.HasPrefix(s, "Action(") {
			t.Errorf("ação %d sem nome estável: %q", int(a), s)
		}
		if prev, ok := vistos[s]; ok {
			t.Errorf("nome %q repetido em %d e %d", s, int(prev), int(a))
		}
		vistos[s] = a
	}
}

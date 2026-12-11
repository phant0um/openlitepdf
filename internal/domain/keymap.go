package domain

import (
	"fmt"
	"strings"
)

// Mod é o conjunto de modificadores de uma tecla. É bitmask e não slice: duas
// combinações se comparam com ==, e Key continua comparável, o que deixa usá-la
// como chave de map no índice do Keymap.
type Mod uint8

const (
	ModCtrl Mod = 1 << iota
	ModAlt
	ModShift
	ModCmd
)

// Key é uma tecla com modificadores. Name é o nome lógico ("H", "=", "PageDown"),
// e não o caractere produzido: Shift+H e h são teclas diferentes, e o nome sozinho
// esconderia essa diferença.
type Key struct {
	Mods Mod
	Name string
}

// canon põe a letra em maiúscula antes de comparar. A tecla física é a mesma com ou
// sem Shift; a diferença de Shift já fica em Mods, então "h" e "H" não podem virar
// duas entradas no índice nem dois atalhos distintos na validação.
func (k Key) canon() Key {
	if len(k.Name) == 1 {
		k.Name = strings.ToUpper(k.Name)
	}
	return k
}

// String monta o atalho no estilo de menu ("Cmd+Shift+Z"). A ordem é fixa, Cmd primeiro,
// porque é como o macOS escreve atalhos em menus; a mesma tecla sempre gera a mesma string,
// então teste e mensagem de erro podem comparar texto sem depender da ordem dos bits.
func (k Key) String() string {
	var partes []string
	if k.Mods&ModCmd != 0 {
		partes = append(partes, "Cmd")
	}
	if k.Mods&ModCtrl != 0 {
		partes = append(partes, "Ctrl")
	}
	if k.Mods&ModAlt != 0 {
		partes = append(partes, "Alt")
	}
	if k.Mods&ModShift != 0 {
		partes = append(partes, "Shift")
	}
	partes = append(partes, k.Name)
	return strings.Join(partes, "+")
}

// Action é uma ação do app. Começa em 1 pelo mesmo motivo de AnnotType: o zero value
// não pode virar uma ação válida sem querer, então um Binding esquecido é reprovado.
type Action int

const (
	ActOpen Action = iota + 1
	ActSave
	ActClose
	ActFind
	ActNextMatch
	ActPrevMatch
	ActNextPage
	ActPrevPage
	ActHome
	ActEnd
	ActScrollUp
	ActScrollDown
	ActZoomIn
	ActZoomOut
	ActZoomActual
	ActHighlight
	ActUnderline
	ActNote
	ActUndo
	ActRedo
	ActCancelSelection
	ActBack
	ActForward
	ActCopy
	ActPrint
	ActCopyCitation
	// ActExportAnnots é só de menu (Arquivo > Exportar Anotações…, AC11.7). Não entra em
	// requiredActions: sem binding no keymap, o teclado nunca o dispara, e o item de menu não
	// tem atalho. Assim a contagem de ações com tecla (keymap_test) continua a mesma.
	ActExportAnnots
	// ActTogglePanel mostra e esconde o painel de anotações (AC18.1), com o atalho Cmd+Option+A. Tem
	// binding, então entra em requiredActions: acaoConhecida só aceita o que está nessa lista.
	ActTogglePanel
	// ActDeleteAnnot exclui a Anotação escolhida com Selecionar (AC19.3): Delete e Backspace, e o item
	// Editar > Excluir Anotação. Tem binding, então entra em requiredActions.
	ActDeleteAnnot
	// ActToggleSearchPanel mostra e esconde o painel de busca à esquerda (AC23.1), com Cmd+Shift+F. Tem
	// binding, então entra em requiredActions. WHY separada do ActFind: Cmd+F abre e põe o foco no
	// campo; esta só alterna o painel, como o botão da barra (AC21.4).
	ActToggleSearchPanel
)

// requiredActions é o conjunto obrigatório do AC9.3. Está numa lista própria, e não
// só no switch de String, porque a validação precisa saber quais ações devem ter atalho.
var requiredActions = []Action{
	ActOpen, ActSave, ActClose, ActFind, ActNextMatch, ActPrevMatch,
	ActNextPage, ActPrevPage, ActHome, ActEnd, ActScrollUp, ActScrollDown,
	ActZoomIn, ActZoomOut, ActZoomActual, ActHighlight, ActUnderline, ActNote,
	ActUndo, ActRedo, ActCancelSelection, ActBack, ActForward, ActCopy, ActPrint,
	ActCopyCitation, ActTogglePanel, ActDeleteAnnot, ActToggleSearchPanel,
}

// String devolve o nome estável em snake_case, usado em mensagens de erro e em
// logs. O nome é contrato: mudar um nome quebra quem o procura em texto.
func (a Action) String() string {
	switch a {
	case ActOpen:
		return "open"
	case ActSave:
		return "save"
	case ActClose:
		return "close"
	case ActFind:
		return "find"
	case ActNextMatch:
		return "next_match"
	case ActPrevMatch:
		return "prev_match"
	case ActNextPage:
		return "next_page"
	case ActPrevPage:
		return "prev_page"
	case ActHome:
		return "home"
	case ActEnd:
		return "end"
	case ActScrollUp:
		return "scroll_up"
	case ActScrollDown:
		return "scroll_down"
	case ActZoomIn:
		return "zoom_in"
	case ActZoomOut:
		return "zoom_out"
	case ActZoomActual:
		return "zoom_actual"
	case ActHighlight:
		return "highlight"
	case ActUnderline:
		return "underline"
	case ActNote:
		return "note"
	case ActUndo:
		return "undo"
	case ActRedo:
		return "redo"
	case ActCancelSelection:
		return "cancel_selection"
	case ActBack:
		return "back"
	case ActForward:
		return "forward"
	case ActCopy:
		return "copy"
	case ActPrint:
		return "print"
	case ActCopyCitation:
		return "copy_citation"
	case ActExportAnnots:
		return "export_annots"
	case ActTogglePanel:
		return "toggle_panel"
	case ActDeleteAnnot:
		return "delete_annot"
	case ActToggleSearchPanel:
		return "toggle_search_panel"
	}
	return fmt.Sprintf("Action(%d)", int(a))
}

// Focus diz onde está o foco do teclado. Começa em 1 pelo mesmo motivo de Action.
type Focus int

const (
	FocusDocument Focus = iota + 1
	FocusTextField
)

// Binding liga uma ação à tecla principal e a aliases. Aliases existem para atalhos
// alternativos declarados (PgDn e Cmd++), que o AC9.3 exige listar em vez de deixar implícitos.
type Binding struct {
	Action  Action
	Primary Key
	Aliases []Key
	// DocumentOnly: a tecla vai ao widget quando o foco está num campo de texto. Sem
	// essa marca, num campo de busca digitar "h" anotaria em vez de escrever a letra,
	// e Cmd+Z desfaria a anotação em vez do texto digitado.
	DocumentOnly bool
}

// DefaultKeymap é o mapa do app. Devolve um slice novo a cada chamada: quem o altera
// (os negativos plantados) não contamina o mapa de outro teste.
func DefaultKeymap() []Binding {
	return []Binding{
		{Action: ActOpen, Primary: Key{ModCmd, "O"}},
		{Action: ActSave, Primary: Key{ModCmd, "S"}},
		{Action: ActClose, Primary: Key{ModCmd, "W"}},
		{Action: ActFind, Primary: Key{ModCmd, "F"}},
		{Action: ActNextMatch, Primary: Key{ModCmd, "G"}},
		{Action: ActPrevMatch, Primary: Key{ModCmd | ModShift, "G"}},
		// Página seguinte: PageDown é alias porque leitor de PDF costuma usá-lo; Right é a primária.
		{Action: ActNextPage, Primary: Key{Name: "Right"}, Aliases: []Key{{Name: "PageDown"}}, DocumentOnly: true},
		{Action: ActPrevPage, Primary: Key{Name: "Left"}, Aliases: []Key{{Name: "PageUp"}}, DocumentOnly: true},
		// Início e fim: Cmd+Up/Cmd+Down são o padrão do macOS para ir ao começo e ao fim.
		{Action: ActHome, Primary: Key{Name: "Home"}, Aliases: []Key{{ModCmd, "Up"}}, DocumentOnly: true},
		{Action: ActEnd, Primary: Key{Name: "End"}, Aliases: []Key{{ModCmd, "Down"}}, DocumentOnly: true},
		{Action: ActScrollUp, Primary: Key{Name: "Up"}, DocumentOnly: true},
		{Action: ActScrollDown, Primary: Key{Name: "Down"}, DocumentOnly: true},
		// No teclado US, o "+" sai de Shift+=, então o Cmd++ que o usuário digita chega como
		// Cmd+Shift+=. Por isso o alias é essa Key, e não uma tecla "+" que não existe.
		{Action: ActZoomIn, Primary: Key{ModCmd, "="}, Aliases: []Key{{ModCmd | ModShift, "="}}},
		{Action: ActZoomOut, Primary: Key{ModCmd, "-"}},
		{Action: ActZoomActual, Primary: Key{ModCmd, "0"}},
		{Action: ActHighlight, Primary: Key{Name: "H"}, DocumentOnly: true},
		{Action: ActUnderline, Primary: Key{Name: "U"}, DocumentOnly: true},
		{Action: ActNote, Primary: Key{Name: "N"}, DocumentOnly: true},
		{Action: ActUndo, Primary: Key{ModCmd, "Z"}, DocumentOnly: true},
		{Action: ActRedo, Primary: Key{ModCmd | ModShift, "Z"}, DocumentOnly: true},
		{Action: ActCancelSelection, Primary: Key{Name: "Escape"}},
		{Action: ActBack, Primary: Key{ModCmd, "["}},
		{Action: ActForward, Primary: Key{ModCmd, "]"}},
		// Copiar fica no documento: com foco num campo, Cmd+C tem de copiar o texto do campo.
		{Action: ActCopy, Primary: Key{ModCmd, "C"}, DocumentOnly: true},
		{Action: ActPrint, Primary: Key{ModCmd, "P"}},
		// Cmd+Shift+C é a citação (AC10.6). O Shift é o que separa do Cmd+C: sem ele, as duas ações
		// disputariam a mesma tecla e ValidateKeymap reprovaria o mapa na montagem.
		{Action: ActCopyCitation, Primary: Key{ModCmd | ModShift, "C"}, DocumentOnly: true},
		// Cmd+Option+A (AC18.1). Option no macOS é o bit ModAlt, e o nome que String() mostra para ele é
		// "Alt". Sem DocumentOnly: o painel não depende de foco, e a combinação não colide com nenhuma
		// tecla de campo de texto.
		{Action: ActTogglePanel, Primary: Key{ModCmd | ModAlt, "A"}},
		// Sem DocumentOnly (AC23.1): com o foco no campo de busca, o mesmo atalho fecha o painel.
		{Action: ActToggleSearchPanel, Primary: Key{ModCmd | ModShift, "F"}},
		// Delete e Backspace (AC19.3). Os nomes são os do Gio: a tecla "apagar para trás" é "⌫" e a "apagar
		// para frente" é "⌦". DocumentOnly: num campo de texto a tecla tem de apagar o caractere do campo.
		{Action: ActDeleteAnnot, Primary: Key{Name: "⌫"}, Aliases: []Key{{Name: "⌦"}}, DocumentOnly: true},
	}
}

// ValidateKeymap aplica as regras do AC9.3: cada ação aparece uma vez, tem tecla
// primária, nenhuma tecla serve duas ações e o conjunto obrigatório está completo.
// Erro de conflito cita a tecla e as duas ações, para quem lê saber onde corrigir.
func ValidateKeymap(bs []Binding) error {
	vistas := make(map[Action]bool, len(bs))
	dona := make(map[Key]Action)
	for i, b := range bs {
		if !acaoConhecida(b.Action) {
			return fmt.Errorf("%w: ação inválida na posição %d", ErrKeymap, i)
		}
		if vistas[b.Action] {
			return fmt.Errorf("%w: ação %v repetida", ErrKeymap, b.Action)
		}
		vistas[b.Action] = true
		if b.Primary.Name == "" {
			return fmt.Errorf("%w: ação %v sem tecla primária", ErrKeymap, b.Action)
		}
		for _, k := range append([]Key{b.Primary}, b.Aliases...) {
			if k.Name == "" {
				return fmt.Errorf("%w: alias vazio na ação %v", ErrKeymap, b.Action)
			}
			c := k.canon()
			if prev, ok := dona[c]; ok {
				return fmt.Errorf("%w: tecla %s em %v e %v", ErrKeymap, c, prev, b.Action)
			}
			dona[c] = b.Action
		}
	}
	for _, a := range requiredActions {
		if !vistas[a] {
			return fmt.Errorf("%w: ação %v sem atalho", ErrKeymap, a)
		}
	}
	return nil
}

// acaoConhecida reconhece só as ações do conjunto. Zero e valores fora da faixa são
// rejeitados aqui para não entrar no índice com um nome que ninguém sabe escrever.
func acaoConhecida(a Action) bool {
	for _, r := range requiredActions {
		if r == a {
			return true
		}
	}
	return false
}

// Keymap é o mapa validado e indexado por tecla. O índice torna Resolve O(1) e
// faz a validação acontecer uma vez, na montagem, e não a cada tecla pressionada.
type Keymap struct {
	porTecla map[Key]Binding
}

// NewKeymap valida antes de indexar: um mapa com conflito nunca existe em memória,
// então Resolve não precisa tratar o caso de tecla duas vezes.
func NewKeymap(bs []Binding) (Keymap, error) {
	if err := ValidateKeymap(bs); err != nil {
		return Keymap{}, err
	}
	idx := make(map[Key]Binding, len(bs))
	for _, b := range bs {
		idx[b.Primary.canon()] = b
		for _, a := range b.Aliases {
			idx[a.canon()] = b
		}
	}
	return Keymap{porTecla: idx}, nil
}

// Resolve diz qual ação a tecla dispara no foco dado. Devolve false quando não há
// ação para o app tratar: tecla desconhecida, ou tecla de campo de texto que o widget
// deve receber. Esse "false" não é erro; é o sinal de que o app não deve interceptar.
func (m Keymap) Resolve(k Key, f Focus) (Action, bool) {
	b, ok := m.porTecla[k.canon()]
	if !ok {
		return 0, false
	}
	if b.DocumentOnly && f == FocusTextField {
		return 0, false
	}
	return b.Action, true
}

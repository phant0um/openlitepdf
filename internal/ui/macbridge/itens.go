// Package macbridge liga o app ao macOS: drop de arquivo, menu nativo e marca de não salvo.
// Este arquivo é Go puro, sem cgo. Lista do menu, conversão de atalho e escolha do PDF ficam
// aqui de propósito: testáveis em qualquer sistema, sem precisar de AppKit.
package macbridge

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"openlitepdf/internal/domain"
)

// Callbacks leva os eventos do macOS de volta ao app. São chamados na main thread do AppKit,
// então quem os implementa deve devolver rápido e deixar o trabalho pesado para outra goroutine.
type Callbacks struct {
	OnOpenFile func(caminho string)
	OnAction   func(a domain.Action)
	// OnPinca recebe cada passo da pinça do trackpad: a variação relativa do zoom (0.02 = 2% maior,
	// -0.02 = 2% menor). Vem na main thread do AppKit, então quem recebe não pode travar.
	OnPinca func(variacao float64)
	// OnFechar é chamado quando o botão vermelho da janela é clicado. Não fecha nada sozinho: quem
	// decide (com ou sem pendência) é o Go, que pede a ponte para fechar quando puder.
	OnFechar func()
	// OnSair é o Cmd+Q. Mesmo contrato de OnFechar: o Go pergunta e chama Sai quando puder.
	OnSair func()
	// Habilitada diz se o item de menu da ação aparece ativo. O AppKit pergunta isto toda vez que
	// abre o menu ou testa um atalho (validateMenuItem:), sempre na main thread. Por isso a resposta
	// tem de ser imediata: ler um atômico, nunca pegar trava nem chamar o motor. Nil = tudo ativo.
	Habilitada func(a domain.Action) bool
}

// AcaoHabilitada é a regra da ponte para o validateMenuItem:. WHY função pura separada do export
// cgo: o teste roda em qualquer sistema e sem AppKit. WHY nil vira true: sem resposta do Go o
// item fica ativo, que era o comportamento antes desta função existir; desligar por falta de
// callback deixaria o menu inteiro cinza por um erro de montagem.
func AcaoHabilitada(cb *Callbacks, a domain.Action) bool {
	if cb == nil || cb.Habilitada == nil {
		return true
	}
	return cb.Habilitada(a)
}

// Item é uma entrada do menu. Titulo é o ID do catálogo e nunca o texto: o rótulo que a pessoa
// lê vem de domain.UITexts, para menu e tela não divergirem (AC9.5).
type Item struct {
	Titulo string        // ID do catálogo
	Acao   domain.Action // ação do domínio; zero quando o item é do sistema e usa Sel
	Sel    string        // seletor do AppKit, só nos itens do sistema (ocultar, sair, sobre)
	Tecla  domain.Key    // tecla do keymap que dispara Acao; zero quando não há
	Atalho string        // keyEquivalent enviado ao AppKit; vazio quando o atalho não vai ao menu
	Mods   int           // modificadores do AppKit (NSEventModifierFlags) do Atalho
}

// Menu é um menu da barra superior com seus itens, na ordem em que aparecem.
type Menu struct {
	Titulo string
	Itens  []Item
}

// Flags de modificador do AppKit (NSEventModifierFlags). São valores fixos da API da Apple:
// Shift 1<<17, Control 1<<18, Option 1<<19, Command 1<<20. Ficam como constantes aqui para o
// Go não precisar de cgo para montar a conversão.
const (
	flagShift = 1 << 17
	flagCtrl  = 1 << 18
	flagAlt   = 1 << 19
	flagCmd   = 1 << 20
)

// teclasEspeciais liga o nome lógico da tecla ao caractere de função que o AppKit usa como
// keyEquivalent. WHY: setas e Escape não têm caractere imprimível; o AppKit os identifica por
// esses códigos da faixa de uso privado (0xF700 em diante).
var teclasEspeciais = map[string]rune{
	"Escape": 0x1B,
	"Up":     0xF700,
	"Down":   0xF701,
	"Left":   0xF702,
	"Right":  0xF703,
}

// KeyEquivalente converte uma tecla do domínio no par que o NSMenuItem recebe: o caractere
// do keyEquivalent e a máscara de modificadores. Devolve false se o nome não tem tradução,
// e quem chama reprova o menu em vez de mandar um atalho torto ao AppKit.
func KeyEquivalente(k domain.Key) (string, int, bool) {
	mods := 0
	// WHY: o bit de Cmd tem de existir, senão Cmd+O vira "o" puro e dispara ao digitar a letra.
	if k.Mods&domain.ModCmd != 0 {
		mods |= flagCmd
	}
	if k.Mods&domain.ModShift != 0 {
		mods |= flagShift
	}
	if k.Mods&domain.ModCtrl != 0 {
		mods |= flagCtrl
	}
	if k.Mods&domain.ModAlt != 0 {
		mods |= flagAlt
	}
	if r, ok := teclasEspeciais[k.Name]; ok {
		return string(r), mods, true
	}
	rs := []rune(k.Name)
	if len(rs) != 1 {
		return "", 0, false
	}
	c := rs[0]
	if unicode.IsLetter(c) {
		// WHY: com Shift no atalho, o AppKit espera a letra maiúscula junto da máscara de Shift;
		// sem Shift, a minúscula. Trocar isso faz o atalho não casar com a tecla física.
		if k.Mods&domain.ModShift != 0 {
			c = unicode.ToUpper(c)
		} else {
			c = unicode.ToLower(c)
		}
	}
	return string(c), mods, true
}

// bindingDe acha o binding da ação no keymap. Ação sem binding não existe no mapa validado;
// devolver false aqui deixa a verificação reprovar em vez de inventar uma tecla.
func bindingDe(bs []domain.Binding, a domain.Action) (domain.Binding, bool) {
	for _, b := range bs {
		if b.Action == a {
			return b, true
		}
	}
	return domain.Binding{}, false
}

// itemAcao monta o item de uma ação do domínio. A tecla vem do keymap, a única fonte, para
// menu e teclado nunca divergirem (AC9.3). Ação com DocumentOnly fica sem keyEquivalent:
// WHY: o keyEquivalent do menu é consumido antes de a tecla chegar ao Gio, e Cmd+Z ou a seta
// digitada num campo de texto seriam roubados pelo menu. O atalho continua valendo pelo Gio.
func itemAcao(id string, a domain.Action, bs []domain.Binding) Item {
	it := Item{Titulo: id, Acao: a}
	b, ok := bindingDe(bs, a)
	if !ok {
		return it
	}
	it.Tecla = b.Primary
	if b.DocumentOnly {
		return it
	}
	it.Atalho, it.Mods, _ = KeyEquivalente(b.Primary)
	return it
}

// SelSair é o seletor do item Sair. WHY não "terminate:": terminate: sai sem perguntar, porque o
// delegate do app (do Gio) não implementa applicationShouldTerminate:. pedeSair: passa pelo Go,
// que pergunta sobre as pendências antes (AC8.4).
const SelSair = "pedeSair:"

// itemSistema monta um item que o AppKit resolve sozinho (sobre, ocultar, sair). Não passa
// pelo keymap do app porque o domínio não tem essas ações: são do sistema.
func itemSistema(id, sel string, tecla domain.Key) Item {
	it := Item{Titulo: id, Sel: sel, Tecla: tecla}
	it.Atalho, it.Mods, _ = KeyEquivalente(tecla)
	return it
}

// MenusDoApp devolve os menus na ordem da barra. Cada item de ação aponta para a mesma
// domain.Action que o teclado dispara, então Salvar e Cmd+S chegam ao mesmo lugar.
// Ação sem implementação na UI (salvar, imprimir) entra no menu e é só roteada; quem decide
// o que fazer é aplicaAcao na janela.
func MenusDoApp(bs []domain.Binding) []Menu {
	return []Menu{
		{Titulo: "menu_app", Itens: []Item{
			itemSistema("menu_app_sobre", "orderFrontStandardAboutPanel:", domain.Key{}),
			itemSistema("menu_app_ocultar", "hide:", domain.Key{Mods: domain.ModCmd, Name: "H"}),
			itemSistema("menu_app_sair", SelSair, domain.Key{Mods: domain.ModCmd, Name: "Q"}),
		}},
		{Titulo: "menu_arquivo", Itens: []Item{
			itemAcao("menu_arquivo_abrir", domain.ActOpen, bs),
			itemAcao("menu_arquivo_salvar", domain.ActSave, bs),
			itemAcao("menu_arquivo_fechar", domain.ActClose, bs),
			itemAcao("menu_arquivo_imprimir", domain.ActPrint, bs),
			// Só de menu (AC11.7): sem tecla, então itemAcao não acha binding e o item fica sem atalho.
			itemAcao("menu_arquivo_exportar_anotacoes", domain.ActExportAnnots, bs),
		}},
		{Titulo: "menu_editar", Itens: []Item{
			itemAcao("menu_editar_desfazer", domain.ActUndo, bs),
			itemAcao("menu_editar_refazer", domain.ActRedo, bs),
			itemAcao("menu_editar_copiar", domain.ActCopy, bs),
			// Ao lado do Copiar (AC10.6): a citação é uma cópia com outro formato, e o menu a mostra junto.
			itemAcao("menu_editar_copiar_citacao", domain.ActCopyCitation, bs),
			// Depois do copiar (AC19.3): a exclusão é da Anotação escolhida, e o atalho é Delete, sem keyEquivalent.
			itemAcao("menu_editar_excluir_anotacao", domain.ActDeleteAnnot, bs),
		}},
		{Titulo: "menu_visualizar", Itens: []Item{
			itemAcao("menu_visualizar_zoom_mais", domain.ActZoomIn, bs),
			itemAcao("menu_visualizar_zoom_menos", domain.ActZoomOut, bs),
			itemAcao("menu_visualizar_zoom_real", domain.ActZoomActual, bs),
			itemAcao("menu_visualizar_buscar", domain.ActFind, bs),
			// Ao lado do Buscar (AC15.3): caminhar pelos resultados é a sequência natural da busca.
			itemAcao("menu_visualizar_proxima", domain.ActNextMatch, bs),
			itemAcao("menu_visualizar_anterior", domain.ActPrevMatch, bs),
			// Depois da navegação da busca (AC23.1): alterna o painel de busca, com Cmd+Shift+F.
			itemAcao("menu_visualizar_painel_busca", domain.ActToggleSearchPanel, bs),
			// Último item de Visualizar (AC18.1): mostra e esconde o painel, sem mexer no zoom nem na busca.
			itemAcao("menu_visualizar_painel", domain.ActTogglePanel, bs),
		}},
		{Titulo: "menu_ir", Itens: []Item{
			itemAcao("menu_ir_pagina_seguinte", domain.ActNextPage, bs),
			itemAcao("menu_ir_pagina_anterior", domain.ActPrevPage, bs),
			itemAcao("menu_ir_voltar", domain.ActBack, bs),
			itemAcao("menu_ir_avancar", domain.ActForward, bs),
		}},
	}
}

// acoesSoMenu são ações que existem no menu sem tecla de teclado. WHY lista na ponte e não no
// domínio: o keymap continua sendo a única fonte das teclas; aqui só se registra que a ausência de
// binding é intencional. Quem tiver binding cai na checagem normal, então a lista não afrouxa nada.
var acoesSoMenu = map[domain.Action]bool{
	domain.ActExportAnnots: true,
}

// AcoesSoMenu devolve uma cópia de acoesSoMenu para o pacote ui conferir a barra. WHY cópia e
// não o map: quem lê não pode incluir uma ação aqui e afrouxar o verificador de atalhos. WHY
// exportada: a barra (ui) precisa da mesma lista que o menu usa, senão as duas teriam listas
// de "sem tecla" que divergem sem nenhum teste reclamar.
func AcoesSoMenu() map[domain.Action]bool {
	out := make(map[domain.Action]bool, len(acoesSoMenu))
	for a, v := range acoesSoMenu {
		out[a] = v
	}
	return out
}

// VerificaAtalhos confere cada item de ação contra o keymap. É o gate do AC9.3: um atalho
// que diverge do keymap (tecla, keyEquivalent ou modificador) é reprovado com o nome do item.
// Itens de sistema ficam de fora porque o domínio não os define.
func VerificaAtalhos(menus []Menu, bs []domain.Binding) error {
	for _, m := range menus {
		for _, it := range m.Itens {
			if it.Acao == 0 {
				continue
			}
			b, ok := bindingDe(bs, it.Acao)
			if !ok {
				// WHY exige Atalho vazio e Mods zero: uma ação só de menu com tecla no item é exatamente
				// a divergência que o gate existe para pegar.
				if acoesSoMenu[it.Acao] && it.Atalho == "" && it.Mods == 0 {
					continue
				}
				return fmt.Errorf("item %s: ação %v sem binding no keymap", it.Titulo, it.Acao)
			}
			if it.Tecla != b.Primary {
				return fmt.Errorf("item %s: tecla %v diverge do keymap %v", it.Titulo, it.Tecla, b.Primary)
			}
			want, mods, okK := KeyEquivalente(b.Primary)
			if b.DocumentOnly {
				want, mods, okK = "", 0, true
			}
			if !okK {
				return fmt.Errorf("item %s: tecla %v sem keyEquivalent", it.Titulo, b.Primary)
			}
			if it.Atalho != want || it.Mods != mods {
				return fmt.Errorf("item %s: atalho %q/%d diverge do keymap %q/%d", it.Titulo, it.Atalho, it.Mods, want, mods)
			}
		}
	}
	return nil
}

// Rotulo devolve o texto do catálogo para o ID do item. ID ausente devolve o próprio ID,
// igual a Texto na janela: o defeito aparece na tela em vez de sumir. O teste de rótulos
// garante que isso nunca acontece no menu real.
func Rotulo(id string) string {
	for _, u := range domain.UITexts {
		if u.ID == id {
			return u.Text
		}
	}
	return id
}

// EscolhePDF devolve o primeiro caminho com extensão .pdf, sem diferenciar caixa. O app abre
// um arquivo por vez, então um drop com vários arquivos usa o primeiro PDF e ignora o resto.
// A validação mora aqui, no Go, e não no Objective-C: é a regra do app, não do sistema.
func EscolhePDF(caminhos []string) (string, bool) {
	for _, c := range caminhos {
		if strings.EqualFold(filepath.Ext(c), ".pdf") {
			return c, true
		}
	}
	return "", false
}

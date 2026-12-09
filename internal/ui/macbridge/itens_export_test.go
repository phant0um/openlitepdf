package macbridge

import (
	"testing"

	"openlitepdf/internal/domain"
)

// AC10.6 e AC11.7 no menu: os dois itens novos existem, com rótulo do catálogo, no menu certo, e o
// de exportar não tem tecla. Estes testes não dependem de AppKit, então rodam em qualquer sistema.

// achaItem devolve o menu e o item de uma ação, ou falha se a ação não aparece.
func achaItem(t *testing.T, menus []Menu, a domain.Action) (string, Item) {
	t.Helper()
	for _, m := range menus {
		for _, it := range m.Itens {
			if it.Acao == a {
				return m.Titulo, it
			}
		}
	}
	t.Fatalf("ação %v não está em nenhum menu", a)
	return "", Item{}
}

// TestMenuTemCopiarComoCitacao: o item fica em Editar logo depois de Copiar, com o rótulo do catálogo.
// WHY a posição: a citação é uma cópia com outro formato; o menu a põe ao lado do Copiar.
func TestMenuTemCopiarComoCitacao(t *testing.T) {
	menus := MenusDoApp(domain.DefaultKeymap())
	menu, it := achaItem(t, menus, domain.ActCopyCitation)
	if menu != "menu_editar" {
		t.Fatalf("Copiar como citação está em %q; quer menu_editar", menu)
	}
	if it.Titulo != "menu_editar_copiar_citacao" {
		t.Fatalf("id do item = %q; quer menu_editar_copiar_citacao", it.Titulo)
	}
	if Rotulo(it.Titulo) != "Copiar como citação" {
		t.Fatalf("rótulo = %q; quer %q", Rotulo(it.Titulo), "Copiar como citação")
	}
	for _, m := range menus {
		if m.Titulo != "menu_editar" {
			continue
		}
		for i, x := range m.Itens {
			if x.Acao == domain.ActCopy && i+1 < len(m.Itens) && m.Itens[i+1].Acao != domain.ActCopyCitation {
				t.Fatalf("Copiar como citação não vem logo depois de Copiar")
			}
		}
	}
}

// TestMenuTemExportarAnotacoes: o item fica em Arquivo, com o rótulo "Exportar Anotações…" do catálogo.
func TestMenuTemExportarAnotacoes(t *testing.T) {
	menus := MenusDoApp(domain.DefaultKeymap())
	menu, it := achaItem(t, menus, domain.ActExportAnnots)
	if menu != "menu_arquivo" {
		t.Fatalf("Exportar Anotações está em %q; quer menu_arquivo", menu)
	}
	if it.Titulo != "menu_arquivo_exportar_anotacoes" {
		t.Fatalf("id do item = %q; quer menu_arquivo_exportar_anotacoes", it.Titulo)
	}
	if Rotulo(it.Titulo) != "Exportar Anotações…" {
		t.Fatalf("rótulo = %q; quer %q", Rotulo(it.Titulo), "Exportar Anotações…")
	}
}

// TestExportarSemAtalho: o item de exportar não tem keyEquivalent, e o gate aceita isso. Sem binding
// no keymap, a checagem normal reprovaria; a lista de ações só de menu deixa passar só o caso vazio.
func TestExportarSemAtalho(t *testing.T) {
	bs := domain.DefaultKeymap()
	if err := VerificaAtalhos(MenusDoApp(bs), bs); err != nil {
		t.Fatalf("menu com exportar sem tecla foi reprovado: %v", err)
	}
	_, it := achaItem(t, MenusDoApp(bs), domain.ActExportAnnots)
	if it.Atalho != "" || it.Mods != 0 {
		t.Fatalf("exportar tem keyEquivalent %q/%d; quer vazio", it.Atalho, it.Mods)
	}
}

// TestExportarComTeclaReprova: negativo plantado. Se alguém pintar uma tecla no item de exportar, o
// gate tem de reprovar: a exceção de ação só de menu não pode virar atalho escondido.
func TestExportarComTeclaReprova(t *testing.T) {
	bs := domain.DefaultKeymap()
	menus := MenusDoApp(bs)
	for mi := range menus {
		for ii := range menus[mi].Itens {
			if menus[mi].Itens[ii].Acao == domain.ActExportAnnots {
				menus[mi].Itens[ii].Atalho = "e"
				menus[mi].Itens[ii].Mods = flagCmd
			}
		}
	}
	if err := VerificaAtalhos(menus, bs); err == nil {
		t.Fatal("VerificaAtalhos aceitou exportar com keyEquivalent; o gate não reprovou")
	}
}

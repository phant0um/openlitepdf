package domain

import (
	"strings"
	"testing"
)

// AC13.1: a lista da barra tem os seis grupos na ordem da spec, com os botões de cada um. O
// teste compara a lista inteira, não só o tamanho, porque um grupo trocado de lugar mantém o
// tamanho e a barra fica com a ordem errada sem nenhum outro teste reclamar.
func TestToolbarItemsOrdemEGrupos(t *testing.T) {
	quer := []ToolbarItem{
		{GrupoArquivo, ActOpen, "menu_arquivo_abrir"},
		{GrupoArquivo, ActSave, "menu_arquivo_salvar"},
		{GrupoNavegacao, ActPrevPage, "menu_ir_pagina_anterior"},
		{GrupoNavegacao, ActNextPage, "menu_ir_pagina_seguinte"},
		{GrupoZoom, ActZoomOut, "barra_zoom_menos"},
		{GrupoZoom, ActZoomIn, "barra_zoom_mais"},
		// v0.4 (AC19.1): Selecionar abre o grupo. Liberado por Michel em 2026-12-09.
		{GrupoAnotacao, ActCancelSelection, "barra_selecionar"},
		{GrupoAnotacao, ActHighlight, "barra_destacar"},
		{GrupoAnotacao, ActUnderline, "barra_sublinhar"},
		{GrupoAnotacao, ActNote, "barra_nota"},
		{GrupoEdicao, ActUndo, "menu_editar_desfazer"},
		{GrupoEdicao, ActRedo, "menu_editar_refazer"},
		// v0.5 (AC21.4): o botão de busca alterna o painel. Liberado por Michel em 2026-12-10.
		{GrupoSaida, ActToggleSearchPanel, "menu_visualizar_painel_busca"},
		{GrupoSaida, ActCopyCitation, "menu_editar_copiar_citacao"},
		{GrupoSaida, ActExportAnnots, "menu_arquivo_exportar_anotacoes"},
		// v0.4 (AC18.1). Edição liberada por Michel em 2026-12-09.
		{GrupoSaida, ActTogglePanel, "menu_visualizar_painel"},
	}
	got := ToolbarItems()
	if len(got) != len(quer) {
		t.Fatalf("ToolbarItems tem %d itens; quer %d", len(got), len(quer))
	}
	for i := range quer {
		if got[i] != quer[i] {
			t.Fatalf("item %d = %+v; quer %+v", i, got[i], quer[i])
		}
	}
}

// Os grupos aparecem em blocos contíguos: Arquivo inteiro, depois Navegação, e assim por diante.
// Um grupo repetido depois de outro quebraria o espaçamento entre blocos da barra.
func TestToolbarItemsGruposContiguos(t *testing.T) {
	vistos := map[ToolbarGroup]bool{}
	var atual ToolbarGroup
	for _, it := range ToolbarItems() {
		if it.Group != atual {
			if vistos[it.Group] {
				t.Fatalf("grupo %d aparece em dois blocos separados", it.Group)
			}
			vistos[it.Group] = true
			atual = it.Group
		}
	}
	if len(vistos) != 6 {
		t.Fatalf("%d grupos; quer 6", len(vistos))
	}
}

// AC13.5: o indicador P / N usa a página do usuário, 1-based. O par (1, 1) e o (300, 300)
// da spec pegam uma conversão 0-based: com ela o primeiro quadro sairia "2 / 1".
func TestFormataIndicadorPagina(t *testing.T) {
	casos := []struct {
		p, n int
		quer string
	}{
		{1, 1, "1 / 1"},
		{300, 300, "300 / 300"},
		{1, 12, "1 / 12"},
	}
	for _, c := range casos {
		if got := FormataIndicadorPagina(c.p, c.n); got != c.quer {
			t.Fatalf("FormataIndicadorPagina(%d, %d) = %q; quer %q", c.p, c.n, got, c.quer)
		}
	}
}

// AC13.5: o zoom é fator, 1.0 = 100%. Os casos cobrem o inteiro, o passo ×1,25 que cai em
// fração (33,3%) e o mínimo do modelo. O par 0.3333 pega um arredondamento para inteiro, que
// mostraria "33%".
func TestFormataZoom(t *testing.T) {
	casos := []struct {
		z    float64
		quer string
	}{
		{1.0, "100%"},
		{0.3333, "33,3%"},
		{0.25, "25%"},
		{1.25, "125%"},
		{4.0, "400%"},
	}
	for _, c := range casos {
		if got := FormataZoom(c.z); got != c.quer {
			t.Fatalf("FormataZoom(%v) = %q; quer %q", c.z, got, c.quer)
		}
	}
}

// AC13.4: todo botão tem rótulo no catálogo. Sem a entrada, DicaToolbar devolveria o ID e a
// pessoa leria "barra_nota" na tela.
func TestToolbarTextIDsNoCatalogo(t *testing.T) {
	for _, it := range ToolbarItems() {
		achou := false
		for _, u := range UITexts {
			if u.ID == it.TextID {
				achou = true
				if strings.TrimSpace(u.Text) == "" {
					t.Fatalf("%s tem texto vazio", it.TextID)
				}
			}
		}
		if !achou {
			t.Fatalf("TextID %q do item %v ausente em UITexts", it.TextID, it.Action)
		}
	}
}

// AC13.4: a dica de um item com atalho contém o Key.String() da tecla do DefaultKeymap, e a
// forma é "Texto (Atalho)". Usa o keymap real, não um falso, para que trocar uma tecla no
// keymap quebre a dica aqui.
func TestDicaToolbarComAtalho(t *testing.T) {
	km := DefaultKeymap()
	for _, it := range ToolbarItems() {
		for _, b := range km {
			if b.Action != it.Action {
				continue
			}
			dica := DicaToolbar(it, km)
			if !strings.Contains(dica, b.Primary.String()) {
				t.Fatalf("dica %q de %v não contém o atalho %q", dica, it.Action, b.Primary.String())
			}
			if !strings.HasSuffix(dica, " ("+b.Primary.String()+")") {
				t.Fatalf("dica %q de %v não tem a forma \"Texto (Atalho)\"", dica, it.Action)
			}
		}
	}
}

// Um botão sem binding (ActExportAnnots, só de menu) recebe só o texto, sem parênteses vazios.
// Negativo plantado: se a função sempre anexasse um atalho, esta dica sairia com " ()" e o teste
// reprova.
func TestDicaToolbarSemAtalho(t *testing.T) {
	it := ToolbarItem{GrupoSaida, ActExportAnnots, "menu_arquivo_exportar_anotacoes"}
	got := DicaToolbar(it, DefaultKeymap())
	if strings.Contains(got, "(") {
		t.Fatalf("dica sem atalho = %q; não deveria ter parênteses", got)
	}
	if got != textoDoCatalogo("menu_arquivo_exportar_anotacoes") {
		t.Fatalf("dica sem atalho = %q; quer só o texto do catálogo", got)
	}
}

// ToolbarItems devolve slice novo: quem reordenar o resultado não pode mudar a lista da próxima
// chamada. Negativo plantado: se a função devolvesse uma var global, a alteração abaixo
// apareceria na segunda chamada e o teste reprova.
func TestToolbarItemsSliceNovo(t *testing.T) {
	a := ToolbarItems()
	a[0].Action = ActBack
	b := ToolbarItems()
	if b[0].Action != ActOpen {
		t.Fatalf("segunda chamada veio alterada: %v; a lista deve ser nova a cada chamada", b[0].Action)
	}
}

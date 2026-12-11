package domain

import (
	"fmt"
	"math"
	"strings"
)

// ToolbarGroup separa os botões da barra em blocos. Começa em 1 pelo mesmo motivo de
// Action e AnnotType: o zero value não pode virar um grupo válido por engano.
type ToolbarGroup int

const (
	GrupoArquivo ToolbarGroup = iota + 1
	GrupoNavegacao
	GrupoZoom
	GrupoAnotacao
	GrupoEdicao
	GrupoSaida
)

// ToolbarItem é um botão da barra. Action é a ação que o clique dispara; o clique passa
// pelo mesmo ponto do teclado e do menu (aplicaAcao), então o botão não tem lógica própria.
// TextID aponta para o rótulo em UITexts, e a dica sai do mesmo texto mais o atalho.
type ToolbarItem struct {
	Group  ToolbarGroup
	Action Action
	TextID string
}

// ToolbarItems devolve a lista da barra na ordem do AC13.1. Cada chamada monta um slice novo:
// um teste ou a tela que reordenar o resultado não muda a barra de outra chamada. WHY lista
// em código e não em tabela externa: a ordem é um dado pequeno e revisado junto com o teste
// que a compara.
//
// Os indicadores P / N e Z% NÃO são itens aqui. Um item sem Action seria um botão sem ação,
// e o verificador de atalhos o reprovaria. A tela os encaixa pela posição no grupo, não por
// dado: P / N fica entre o 1º e o 2º item de Navegação; Z% fica entre o 1º e o 2º item de Zoom
// (desenho em barra.go, T203). Mudar a posição é mudar o desenho, não a lista de ações.
func ToolbarItems() []ToolbarItem {
	return []ToolbarItem{
		{GrupoArquivo, ActOpen, "menu_arquivo_abrir"},
		{GrupoArquivo, ActSave, "menu_arquivo_salvar"},

		{GrupoNavegacao, ActPrevPage, "menu_ir_pagina_anterior"},
		{GrupoNavegacao, ActNextPage, "menu_ir_pagina_seguinte"},

		{GrupoZoom, ActZoomOut, "barra_zoom_menos"},
		{GrupoZoom, ActZoomIn, "barra_zoom_mais"},

		// Selecionar vem primeiro no grupo (AC19.1): é a ferramenta de escolher, antes de marcar. Mesma
		// ação do Escape, então o botão e a tecla não divergem.
		{GrupoAnotacao, ActCancelSelection, "barra_selecionar"},
		{GrupoAnotacao, ActHighlight, "barra_destacar"},
		{GrupoAnotacao, ActUnderline, "barra_sublinhar"},
		{GrupoAnotacao, ActNote, "barra_nota"},

		{GrupoEdicao, ActUndo, "menu_editar_desfazer"},
		{GrupoEdicao, ActRedo, "menu_editar_refazer"},

		// O botão de busca alterna o painel (AC21.4), em vez de só abrir: o mesmo clique fecha.
		{GrupoSaida, ActToggleSearchPanel, "menu_visualizar_painel_busca"},
		{GrupoSaida, ActCopyCitation, "menu_editar_copiar_citacao"},
		{GrupoSaida, ActExportAnnots, "menu_arquivo_exportar_anotacoes"},
		// No fim do grupo Saída (AC18.1): o painel é a última coisa da barra, e o fim do grupo não muda
		// a contiguidade de TestToolbarItemsGruposContiguos.
		{GrupoSaida, ActTogglePanel, "menu_visualizar_painel"},
	}
}

// FormataIndicadorPagina monta "P / N". A entrada é a Página do usuário, 1-based: a pessoa
// lê "1 / 300" no primeiro quadro. WHY não converter aqui de 0-based: quem converte é quem
// conhece o índice do modelo; este formato só mostra o que recebe, para não haver dois +1.
func FormataIndicadorPagina(p, n int) string {
	return fmt.Sprintf("%d / %d", p, n)
}

// FormataZoom monta o zoom em porcentagem. O modelo guarda fator, em que 1.0 é 100%
// (ZoomReal grava 1.0), então a conta é z × 100.
// WHY uma casa decimal e vírgula: AC13.5 pede "33,3%", e o zoom passo a passo (×1,25) cai em
// frações. Arredondar para inteiro mostraria 33% para 33,3% e a pessoa não veria a diferença
// entre dois passos. A vírgula segue a convenção pt-BR do app.
func FormataZoom(z float64) string {
	// Arredonda a décima de ponto de porcentagem antes de decidir o formato, para que 100,0
	// saia "100%" e não "100,0%".
	pct := math.Round(z*1000) / 10
	if pct == math.Trunc(pct) {
		return fmt.Sprintf("%d%%", int(pct))
	}
	return strings.Replace(fmt.Sprintf("%.1f%%", pct), ".", ",", 1)
}

// DicaToolbar monta a dica de um botão: "Texto (Atalho)", com o atalho de Key.String() do
// keymap. Sem binding para a ação, devolve só o texto. WHY o atalho vem do keymap e não de
// uma string escrita à mão: se a tecla mudar, a dica muda junto e nenhuma tela mente sobre ela.
func DicaToolbar(it ToolbarItem, keymap []Binding) string {
	texto := textoDoCatalogo(it.TextID)
	for _, b := range keymap {
		if b.Action == it.Action {
			return texto + " (" + b.Primary.String() + ")"
		}
	}
	return texto
}

// textoDoCatalogo acha o texto de um ID em UITexts. Devolve o próprio ID quando não acha,
// o mesmo contrato do Texto da ui; o teste de catálogo garante que isso não acontece na prática.
func textoDoCatalogo(id string) string {
	for _, u := range UITexts {
		if u.ID == id {
			return u.Text
		}
	}
	return id
}

package ui

import (
	"openlitepdf/internal/domain"
	"openlitepdf/internal/ui/icones"
)

// iconePorAcao liga cada botão da barra ao seu ícone (AC16.1). WHY fica na UI e não no domain: o
// domain não importa Gio nem guarda bytes de desenho; a escolha visual é coisa de tela. WHY um mapa
// e não um campo em domain.ToolbarItem: a lista do domain é dado de ordem e o teste a compara; o
// ícone muda com o visual sem mexer nela. Item sem entrada aqui não tem ícone, e
// TestTodoItemDaBarraTemIcone reprova.
var iconePorAcao = map[domain.Action][]byte{
	domain.ActOpen:              icones.FileFolderOpen,
	domain.ActSave:              icones.ContentSave,
	domain.ActPrevPage:          icones.NavigationChevronLeft,
	domain.ActNextPage:          icones.NavigationChevronRight,
	domain.ActZoomOut:           icones.ActionZoomOut,
	domain.ActZoomIn:            icones.ActionZoomIn,
	domain.ActCancelSelection:   icones.ActionTouchApp,
	domain.ActHighlight:         icones.EditorBorderColor,
	domain.ActUnderline:         icones.EditorFormatUnderlined,
	domain.ActNote:              icones.EditorInsertComment,
	domain.ActUndo:              icones.ContentUndo,
	domain.ActRedo:              icones.ContentRedo,
	domain.ActFind:              icones.ActionSearch,
	domain.ActToggleSearchPanel: icones.ActionSearch,
	domain.ActCopyCitation:      icones.EditorFormatQuote,
	domain.ActExportAnnots:      icones.FileFileDownload,
	domain.ActTogglePanel:       icones.ActionChromeReaderMode,
}

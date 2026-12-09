package ui

import (
	"testing"

	"gioui.org/widget"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/ui/icones"
)

// TestTodoItemDaBarraTemIcone percorre domain.ToolbarItems e exige um ícone para cada ação (AC16.3).
// WHY: um item novo sem entrada em iconePorAcao sairia com um botão vazio, e o app ainda compilaria.
// Negativo plantado: tirar uma entrada de iconePorAcao reprova aqui, com o nome da ação faltante.
func TestTodoItemDaBarraTemIcone(t *testing.T) {
	for _, it := range domain.ToolbarItems() {
		if len(iconePorAcao[it.Action]) == 0 {
			t.Errorf("item %q (ação %d) da barra não tem ícone em iconePorAcao", it.TextID, it.Action)
		}
	}
}

// TestTodoIconeDoPacoteDecodifica prova que todo ícone copiado para internal/ui/icones é IconVG válido:
// widget.NewIcon lê o cabeçalho e falha se o byte copiado estiver errado (AC16.3). WHY percorrer
// icones.Todos e não uma lista à mão: um ícone novo no pacote entra no teste sem lembrar de editá-lo.
func TestTodoIconeDoPacoteDecodifica(t *testing.T) {
	if len(icones.Todos) == 0 {
		t.Fatal("icones.Todos vazio: o pacote não expõe nenhum ícone")
	}
	for nome, dados := range icones.Todos {
		if _, err := widget.NewIcon(dados); err != nil {
			t.Errorf("ícone %s não decodifica: %v", nome, err)
		}
	}
}

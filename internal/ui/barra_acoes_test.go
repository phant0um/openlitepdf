package ui

import (
	"fmt"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/ui/macbridge"
)

// verificaAcoesDaBarra é a regra do AC13.2: cada botão leva a uma ação que tem tecla no keymap
// ou que é de menu sem tecla. WHY fica no teste e não na tela: o gate precisa rodar sem Gio nem
// janela, e a barra só guarda a lista; a checagem é só a conferência dos dois conjuntos.
func verificaAcoesDaBarra(itens []domain.ToolbarItem, bs []domain.Binding, soMenu map[domain.Action]bool) error {
	comTecla := make(map[domain.Action]bool, len(bs))
	for _, b := range bs {
		comTecla[b.Action] = true
	}
	for _, it := range itens {
		if comTecla[it.Action] || soMenu[it.Action] {
			continue
		}
		return fmt.Errorf("botão %q: ação %v não está no keymap nem em acoesSoMenu", it.TextID, it.Action)
	}
	return nil
}

// AC13.2 no conjunto real: todo botão da barra tem caminho pelo teclado ou pelo menu. Se alguém
// criar um botão para uma ação nova sem binding e sem entrada em acoesSoMenu, este teste reprova.
func TestBarraAcoesNoKeymapOuSoMenu(t *testing.T) {
	if err := verificaAcoesDaBarra(domain.ToolbarItems(), domain.DefaultKeymap(), macbridge.AcoesSoMenu()); err != nil {
		t.Fatalf("barra com ação sem caminho: %v", err)
	}
}

// Negativo plantado (AC13.2): um botão com ação fora do keymap e fora de acoesSoMenu tem de
// reprovar. Action(999) não é ação conhecida, então não aparece em nenhum dos dois conjuntos.
// Se o verificador aceitasse tudo, este teste falharia.
func TestBarraAcoesNegativoPlantado(t *testing.T) {
	itens := append(domain.ToolbarItems(), domain.ToolbarItem{
		Group:  domain.GrupoSaida,
		Action: domain.Action(999),
		TextID: "menu_arquivo_salvar",
	})
	if err := verificaAcoesDaBarra(itens, domain.DefaultKeymap(), macbridge.AcoesSoMenu()); err == nil {
		t.Fatal("verificador aceitou um botão com ação fora do keymap e de acoesSoMenu")
	}
}

// Confere que a lista de menu sem tecla que a barra lê é a mesma do menu: ActExportAnnots é o
// único item só de menu hoje. Se a lista encolher, o botão Exportar Anotações cai no negativo
// acima e a barra fica sem o botão sem ninguém perceber.
func TestAcoesSoMenuContemExportAnnots(t *testing.T) {
	if !macbridge.AcoesSoMenu()[domain.ActExportAnnots] {
		t.Fatal("acoesSoMenu sem ActExportAnnots; o botão da barra ficaria sem caminho")
	}
}

// A cópia devolvida não pode alterar a lista interna: quem lê não afrouxa o verificador.
// Negativo plantado: se AcoesSoMenu devolvesse o próprio map, a inclusão abaixo aparecia na
// segunda leitura e o teste reprova.
func TestAcoesSoMenuDevolveCopia(t *testing.T) {
	m := macbridge.AcoesSoMenu()
	m[domain.Action(999)] = true
	if macbridge.AcoesSoMenu()[domain.Action(999)] {
		t.Fatal("AcoesSoMenu devolveu o map interno; a leitura alterou a lista")
	}
}

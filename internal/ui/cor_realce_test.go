package ui

import (
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/ui/edicao"
)

// TestCorDoRealceNaTela prova que o realce pendente é pintado na cor escolhida, com o alfa de sempre
// (translúcido). Negativo plantado: pintar sempre o amarelo fixo reprova no caso verde.
func TestCorDoRealceNaTela(t *testing.T) {
	verde := corDaFormaCor(edicao.Forma{Estilo: edicao.EstiloRealce, Cor: domain.CorVerde})
	if verde.A != 0x80 {
		t.Fatalf("alfa do realce = %x; esperado 0x80", verde.A)
	}
	if verde.G <= verde.R || verde.G <= verde.B {
		t.Fatalf("realce verde saiu como %+v; esperado matiz verde, não amarelo", verde)
	}
	amarelo := corDaFormaCor(edicao.Forma{Estilo: edicao.EstiloRealce})
	if amarelo.R != 0xff || amarelo.G != 0xff || amarelo.B != 0 {
		t.Fatalf("realce sem cor = %+v; esperado amarelo padrão", amarelo)
	}
}

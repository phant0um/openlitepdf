package domain

import (
	"strings"
	"testing"
)

// A validação de erros de usuário (causa e próximo passo não vazios) não tem teste novo
// aqui de propósito: TestCatalogValido roda validateCatalog no catálogo real, e
// TestValidateCatalogNegativoPlantado já reprova "Next vazio" e "Next só espaços" (AC9.5).
// Repetir em strings_test seria duplicar a mesma prova.

func TestCatalogoDeTextosValido(t *testing.T) {
	if err := validateUITexts(UITexts); err != nil {
		t.Fatalf("catálogo real reprovado: %v", err)
	}
}

// AC9.5: a tela vazia tem texto exato. Comparação exata, sem trim, porque o texto é
// microcopy literal da spec.
func TestTelaVaziaTextoExato(t *testing.T) {
	const quer = "Arraste um PDF para cá ou use Cmd+O"
	for _, u := range UITexts {
		if u.ID == "tela_vazia" {
			if u.Text != quer {
				t.Fatalf("tela_vazia = %q; quer %q", u.Text, quer)
			}
			if u.Kind != Empty {
				t.Fatalf("tela_vazia Kind = %v; quer Empty", u.Kind)
			}
			return
		}
	}
	t.Fatal("catálogo sem a entrada tela_vazia")
}

// Negativos plantados (AC9.5): cada caso é um defeito que o validador precisa pegar.
// Cada um monta um catálogo mínimo com um botão ruim, e o validador tem de reprovar.
func TestValidateUITextsNegativoPlantado(t *testing.T) {
	cases := []struct {
		name  string
		texts []UIText
	}{
		{"botão OK", []UIText{{"b", Button, "OK"}}},
		{"botão Sim", []UIText{{"b", Button, "Sim"}}},
		{"botão Não", []UIText{{"b", Button, "Não"}}},
		{"botão Yes", []UIText{{"b", Button, "Yes"}}},
		{"botão No", []UIText{{"b", Button, "No"}}},
		{"botão yes com espaços e caixa", []UIText{{"b", Button, " yes "}}},
		{"ID duplicado", []UIText{{"x", Button, "Cancelar"}, {"x", Label, "Outro"}}},
		{"texto vazio", []UIText{{"v", Label, ""}}},
		{"texto só de espaços", []UIText{{"v", Label, "   "}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := validateUITexts(c.texts); err == nil {
				t.Fatalf("validateUITexts aceitou o defeito %q; o gate não reprovou", c.name)
			}
		})
	}
}

// Controle positivo: a regra é de botão. "OK" como rótulo de texto (não botão) passa,
// senão o validador reprovaria qualquer palavra igual a um rótulo genérico, em qualquer lugar.
func TestValidateUITextsRotuloGenericoSoEmBotao(t *testing.T) {
	ok := []UIText{{"rotulo", Label, "OK"}}
	if err := validateUITexts(ok); err != nil {
		t.Fatalf("Label com OK reprovado: %v; a regra é só de botão", err)
	}
}

// Mensagem de erro do validador tem de citar o defeito. Um erro vago faz quem mexe no
// catálogo procurar o problema à mão.
func TestValidateUITextsMensagemCitaID(t *testing.T) {
	err := validateUITexts([]UIText{{"botao_ruim", Button, "OK"}})
	if err == nil {
		t.Fatal("OK em botão deveria reprovar")
	}
	if !strings.Contains(err.Error(), "botao_ruim") {
		t.Fatalf("erro %q não cita o ID do texto ruim", err)
	}
}

package domain

import (
	"fmt"
	"strings"
)

// TextKind diz o papel do texto na tela. Começa em 1 pelo mesmo motivo de AnnotType:
// o zero value não pode parecer um papel válido por engano.
type TextKind int

const (
	Button TextKind = iota + 1
	Label
	Empty
	Message
)

// UIText é uma entrada do catálogo de microcopy. O ID é a chave estável para o teste e
// para quem procura um texto; o Text é o que a pessoa lê.
type UIText struct {
	ID   string
	Kind TextKind
	Text string
}

// UITexts é a fonte única dos textos fixos da interface. Só entra o que a spec da v0.1
// cita: rótulos inventados viram fluxo que ninguém aprovou.
var UITexts = []UIText{
	{"tela_vazia", Empty, "Arraste um PDF para cá ou use Cmd+O"},
	{"botao_salvar_imprimir", Button, "Salvar e imprimir"},
	{"botao_cancelar", Button, "Cancelar"},
	{"botao_anotar_mesmo_assim", Button, "Anotar mesmo assim"},
	// Reusa a constante do painel: o trecho ausente tem um texto só, e duas cópias
	// divergiriam sem que nenhum teste reclamasse.
	{"rotulo_trecho_indisponivel", Label, ExcerptUnavailable},
	// Causa e próximo passo do erro de abrir: a tela mostra estes textos quando o erro não traz os seus.
	{"erro_causa_padrao", Message, "Não foi possível abrir este PDF."},
	{"erro_proximo_passo", Message, "Tente outro arquivo."},
}

// genericos são os rótulos que o AC9.5 proíbe em botão. WHY: rótulo genérico obriga a
// pessoa a reler a pergunta para saber o que o clique faz; um verbo diz a ação.
var genericos = []string{"OK", "Sim", "Não", "Yes", "No"}

// validateUITexts reprova defeitos de microcopy: texto vazio, ID repetido e botão com
// rótulo genérico. A comparação de rótulo ignora caixa e espaços das pontas, senão
// " yes " passaria como se fosse outro rótulo.
func validateUITexts(ts []UIText) error {
	ids := make(map[string]bool, len(ts))
	for _, u := range ts {
		if strings.TrimSpace(u.Text) == "" {
			return fmt.Errorf("texto %s vazio", u.ID)
		}
		if ids[u.ID] {
			return fmt.Errorf("ID %s repetido", u.ID)
		}
		ids[u.ID] = true
		if u.Kind != Button {
			continue
		}
		t := strings.TrimSpace(u.Text)
		for _, g := range genericos {
			if strings.EqualFold(t, g) {
				return fmt.Errorf("botão %s usa rótulo genérico %q (AC9.5): use um verbo", u.ID, g)
			}
		}
	}
	return nil
}

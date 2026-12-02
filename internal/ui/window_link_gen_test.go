package ui

import (
	"testing"

	"openlitepdf/internal/domain"
)

// TestConfirmaLinkDescartaTrocaDeDocumento fixa o F-03: a pessoa confirma "Abrir" no aviso, mas o
// documento trocou enquanto o aviso estava aberto. A URI do arquivo antigo não pode sair. WHY o fake
// troca a geração dentro da própria pergunta: é o ponto exato da janela de TOCTOU.
func TestConfirmaLinkDescartaTrocaDeDocumento(t *testing.T) {
	e := &estado{geracao: 1}
	antesPergunta, antesAbre := perguntaFn, abreURLFn
	t.Cleanup(func() { perguntaFn, abreURLFn = antesPergunta, antesAbre })

	var abertas []string
	abreURLFn = func(u string) { abertas = append(abertas, u) }
	perguntaFn = func(string, ...string) int {
		e.mu.Lock()
		e.geracao = 2 // o documento trocou enquanto a pessoa lia o aviso
		e.mu.Unlock()
		return 0 // "Abrir"
	}

	e.confirmaLink(1, "https://exemplo.com/a", "https://exemplo.com/a")
	if len(abertas) != 0 {
		t.Fatalf("URI do documento antigo aberta depois da troca: %v", abertas)
	}
}

// TestConfirmaLinkAbreSemTroca é o controle positivo: sem troca, o mesmo caminho abre a URI.
// Sem ele, um confirmaLink que nunca abre também passaria no teste de cima.
func TestConfirmaLinkAbreSemTroca(t *testing.T) {
	e := &estado{geracao: 1}
	antesPergunta, antesAbre := perguntaFn, abreURLFn
	t.Cleanup(func() { perguntaFn, abreURLFn = antesPergunta, antesAbre })

	var abertas []string
	abreURLFn = func(u string) { abertas = append(abertas, u) }
	perguntaFn = func(string, ...string) int { return 0 }

	e.confirmaLink(1, "https://exemplo.com/a", "https://exemplo.com/a")
	if len(abertas) != 1 {
		t.Fatalf("sem troca, a URI devia abrir uma vez; abriu %d", len(abertas))
	}
	_ = domain.URIAllowed
}

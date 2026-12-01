package ui

import (
	"testing"

	"openlitepdf/internal/domain"
)

// caixaCarta é a página Carta em pt: o MediaBox de teste da nota. Fica local ao arquivo para o
// teste não depender de helpers de outros arquivos.
var caixaCarta = domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}

// TestNotaDeTextoVazioNaoCria prova que texto vazio ou só espaços não vira nota. Sem isso, um clique
// com a ferramenta Nota seguido de Adicionar com o campo em branco criaria uma nota vazia.
func TestNotaDeTextoVazioNaoCria(t *testing.T) {
	for _, texto := range []string{"", "   ", "\n\t "} {
		if _, ok := notaDe(1, domain.Point{X: 100, Y: 100}, texto, caixaCarta); ok {
			t.Errorf("notaDe(%q) criou nota; quer recusa", texto)
		}
	}
}

// TestNotaDeTextoValidoCria prova que um texto com conteúdo vira nota do tipo Note, na página
// pedida, com o texto sem espaços das pontas e um quad que passa na validação do domínio. É o
// negativo do teste de vazio: se notaDe recusasse tudo, este teste reprova.
func TestNotaDeTextoValidoCria(t *testing.T) {
	a, ok := notaDe(2, domain.Point{X: 100, Y: 100}, "  revisar isso  ", caixaCarta)
	if !ok {
		t.Fatal("notaDe recusou texto válido")
	}
	if a.Type != domain.Note || a.Page != 2 || a.Text != "revisar isso" {
		t.Errorf("nota = tipo %v página %d texto %q; quer Note, 2, \"revisar isso\"", a.Type, a.Page, a.Text)
	}
	if err := a.Validate(3, caixaCarta); err != nil {
		t.Errorf("nota gerada reprovada pelo domínio: %v", err)
	}
}

// TestNotaDeQuadCabeNaPagina prova que um clique perto da borda direita e inferior recorta o quadrado
// da nota para dentro do MediaBox. Sem o recorte, o Validate recusaria a nota de um clique na
// margem, e a pessoa veria um erro por um gesto válido.
func TestNotaDeQuadCabeNaPagina(t *testing.T) {
	a, ok := notaDe(1, domain.Point{X: 610, Y: 790}, "x", caixaCarta)
	if !ok {
		t.Fatal("notaDe recusou a nota na borda")
	}
	if err := a.Validate(1, caixaCarta); err != nil {
		t.Errorf("nota na borda reprovada: %v", err)
	}
}

// pedeFalso devolve um texto fixo e ok. Usado nos testes do fluxo de pedeNotaCom sem AppKit.
func pedeFalso(texto string, ok bool) func() (string, bool) {
	return func() (string, bool) { return texto, ok }
}

// TestPedeNotaCancelarNaoAdiciona prova que Cancelar não cria nada: adiciona não é chamada, então
// nenhuma anotação entra na pendência.
func TestPedeNotaCancelarNaoAdiciona(t *testing.T) {
	chamadas := 0
	travado := func(f func()) { f() }
	pedeNotaCom(pedeFalso("", false), travado, func(string) { chamadas++ })
	if chamadas != 0 {
		t.Errorf("adiciona chamada %d vezes após cancelar; quer 0", chamadas)
	}
}

// TestPedeNotaConfirmarAdiciona prova o caminho feliz: o texto confirmado chega a adiciona, dentro
// da trava. Sem isso, o cancelamento acima poderia passar por bug que nunca adiciona nada.
func TestPedeNotaConfirmarAdiciona(t *testing.T) {
	var recebido string
	travado := func(f func()) { f() }
	pedeNotaCom(pedeFalso("oi", true), travado, func(texto string) { recebido = texto })
	if recebido != "oi" {
		t.Errorf("adiciona recebeu %q; quer \"oi\"", recebido)
	}
}

// TestPedeNotaRodaForaDaTrava protege contra o deadlock do Cmd+S: a pergunta do texto é NSAlert e
// precisa da main thread, que pode estar esperando e.mu. O teste marca "dentro" enquanto a trava
// está presa e reprova se pede rodar nesse estado. Negativo plantado: pedeNotaCom com pede dentro
// de travado faz este teste falhar (ver o relatório da sessão).
func TestPedeNotaRodaForaDaTrava(t *testing.T) {
	dentro := false
	travado := func(f func()) { dentro = true; f(); dentro = false }
	pede := func() (string, bool) {
		if dentro {
			t.Error("pergunta da nota rodou com a trava presa: deadlock com a main thread")
		}
		return "", false
	}
	pedeNotaCom(pede, travado, func(string) {})
}

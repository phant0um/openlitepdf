package ui

import (
	"strings"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// retangulo de teste: 100x20 pt a partir de (10, 10) no espaço do PDF.
var retanguloLink = domain.Rect{X0: 10, Y0: 10, X1: 110, Y1: 30}

func TestDecideCliqueInternoRolaSemPerguntar(t *testing.T) {
	links := []engine.Link{{Rect: retanguloLink, Kind: domain.ActionGoTo, DestPage: 3}}
	d := decideClique(links, domain.Point{X: 50, Y: 20}, 5)
	if d.acao != linkIrPagina || d.pagina != 3 {
		t.Fatalf("GoTo para a página 3 deveria rolar até ela, veio %+v", d)
	}
}

func TestDecideCliqueDestinoForaDoDocumentoNaoFazNada(t *testing.T) {
	for _, dest := range []int{0, 6, -1} {
		links := []engine.Link{{Rect: retanguloLink, Kind: domain.ActionGoTo, DestPage: dest}}
		if d := decideClique(links, domain.Point{X: 50, Y: 20}, 5); d.acao != linkNada {
			t.Errorf("destino %d com 5 páginas deveria ser nada, veio %+v", dest, d)
		}
	}
}

func TestDecideCliqueURIPermitidaPedeConfirmacaoComURLEscapada(t *testing.T) {
	// U+202E (bidi) no caminho: a URL exibida tem de vir escapada, e a original, crua, é a que se abre.
	uri := "https://exemplo.com/\u202Eabc"
	links := []engine.Link{{Rect: retanguloLink, Kind: domain.ActionURI, URI: uri}}
	d := decideClique(links, domain.Point{X: 50, Y: 20}, 5)
	if d.acao != linkConfirma {
		t.Fatalf("URI https deveria pedir confirmação, veio %+v", d)
	}
	if d.uri != uri {
		t.Errorf("uri a abrir = %q, quer a original %q", d.uri, uri)
	}
	if d.exibido != domain.DisplayURL(uri) {
		t.Errorf("exibido não é a função de exibição do domínio: %q", d.exibido)
	}
	if strings.ContainsRune(d.exibido, '\u202E') {
		t.Errorf("o caractere bidi cru apareceu no texto exibido: %q", d.exibido)
	}
}

func TestDecideCliqueURIForaDaAllowlistRecusa(t *testing.T) {
	for _, uri := range []string{"javascript:alert(1)", "ms-msdt:/x", "https:sem-barras"} {
		links := []engine.Link{{Rect: retanguloLink, Kind: domain.ActionURI, URI: uri}}
		d := decideClique(links, domain.Point{X: 50, Y: 20}, 5)
		if d.acao != linkRecusa {
			t.Errorf("%q deveria ser recusada com aviso, veio %+v", uri, d)
		}
		if d.uri != "" {
			t.Errorf("%q: recusa não pode carregar a URI para abrir, veio %q", uri, d.uri)
		}
	}
}

func TestDecideCliqueForaDoLinkOuTipoSemAcaoNaoFazNada(t *testing.T) {
	links := []engine.Link{
		{Rect: retanguloLink, Kind: domain.ActionLaunch},
		{Rect: domain.Rect{X0: 200, Y0: 200, X1: 210, Y1: 210}, Kind: domain.ActionURI, URI: "https://a.com"},
	}
	if d := decideClique(links, domain.Point{X: 50, Y: 20}, 5); d.acao != linkNada {
		t.Errorf("Launch não é aberto pelo app, veio %+v", d)
	}
	if d := decideClique(links, domain.Point{X: 500, Y: 500}, 5); d.acao != linkNada {
		t.Errorf("clique fora de qualquer link deveria ser nada, veio %+v", d)
	}
}

func TestAchaLinkAceitaRetanguloInvertido(t *testing.T) {
	// WHY: PDFium pode devolver Y0 > Y1; sem Normalize o clique dentro do link não acharia nada.
	invertido := domain.Rect{X0: 110, Y0: 30, X1: 10, Y1: 10}
	links := []engine.Link{{Rect: invertido, Kind: domain.ActionGoTo, DestPage: 2}}
	if _, ok := achaLink(links, domain.Point{X: 50, Y: 20}); !ok {
		t.Fatal("retângulo com Y0 > Y1 deveria ser achado pelo clique no meio")
	}
}

func TestAchaLinkBordaEhDentro(t *testing.T) {
	links := []engine.Link{{Rect: retanguloLink, Kind: domain.ActionGoTo, DestPage: 2}}
	if _, ok := achaLink(links, domain.Point{X: 10, Y: 10}); !ok {
		t.Error("o canto do retângulo conta como dentro do link")
	}
	if _, ok := achaLink(links, domain.Point{X: 9.9, Y: 10}); ok {
		t.Error("um ponto logo fora da borda não é o link")
	}
}

func TestEhCliqueSeparaToqueDeArrasto(t *testing.T) {
	de := domain.Point{X: 10, Y: 10}
	if !ehClique(de, domain.Point{X: 11, Y: 11}) {
		t.Error("tremor de 1,4 pt deveria contar como clique")
	}
	if ehClique(de, domain.Point{X: 13, Y: 10}) {
		t.Error("arrasto de 3 pt não é clique: vira seleção")
	}
}

// Gravador da porta de abertura: guarda o que chegou sem abrir nada.
type gravaURL struct{ chamadas []string }

func (g *gravaURL) abre(u string) { g.chamadas = append(g.chamadas, u) }

func TestAbreLinkURIRevalidaAntesDeAbrir(t *testing.T) {
	g := &gravaURL{}
	antes := abreURLFn
	abreURLFn = g.abre
	defer func() { abreURLFn = antes }()

	// Negativo plantado: uma URI fora da allowlist chamada direto na abertura não pode sair.
	if abreLinkURI("javascript:alert(1)") {
		t.Fatal("javascript: passou pela abertura")
	}
	if len(g.chamadas) != 0 {
		t.Fatalf("a porta de abertura foi chamada com URI bloqueada: %v", g.chamadas)
	}

	if !abreLinkURI("https://exemplo.com/") || len(g.chamadas) != 1 || g.chamadas[0] != "https://exemplo.com/" {
		t.Fatalf("URI permitida deveria chegar à porta com a URL original, veio %v", g.chamadas)
	}
}

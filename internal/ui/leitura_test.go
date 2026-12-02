package ui

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/readstate"
	"openlitepdf/internal/ui/gravacao"
	"openlitepdf/internal/ui/viewer"
)

// cincoPaginas monta um documento de cinco páginas carta, para os saltos terem páginas distantes.
func cincoPaginas() []engine.PageInfo {
	out := make([]engine.PageInfo, 5)
	for i := range out {
		out[i] = engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}}
	}
	return out
}

// estadoComDocumento monta a janela sem Gio: o modelo basta para os caminhos de salto e de pilha.
// WHY sem e.w: os métodos da pilha são os "Locked", que não pedem quadro; o Invalidate fica em
// quem chama, e assim o teste roda sem janela.
func estadoComDocumento(t *testing.T) *estado {
	t.Helper()
	m := viewer.Novo(cincoPaginas())
	m.DefineViewport(300)
	return &estado{modelo: m}
}

// TestSaltoEmpilhaEVoltaExata prova o AC9.7(b): saltar empilha a posição anterior, e voltar restaura
// a posição exata (página e rolagem, não só a página). WHY rolagem além da página: uma volta que só
// devolvesse o topo da página perderia o ponto onde o leitor estava dentro dela.
func TestSaltoEmpilhaEVoltaExata(t *testing.T) {
	e := estadoComDocumento(t)
	e.modelo.Rola(100)
	antes := e.modelo.Posicao()

	e.saltaParaLocked(domain.Position{Page: 4, Zoom: e.modelo.Zoom()})
	if e.modelo.Atual() != 4 {
		t.Fatalf("salto para página 4: a tela está na página %d", e.modelo.Atual())
	}

	e.voltaOuAvancaLocked(true)
	depois := e.modelo.Posicao()
	if depois.Page != antes.Page || !aprox(depois.ScrollY, antes.ScrollY) {
		t.Fatalf("voltar: got %+v, quer %+v", depois, antes)
	}
}

// TestAvancaRefazOSalto prova que Cmd+] devolve à posição de onde a volta saiu.
func TestAvancaRefazOSalto(t *testing.T) {
	e := estadoComDocumento(t)
	e.saltaParaLocked(domain.Position{Page: 3, Zoom: e.modelo.Zoom()})
	e.voltaOuAvancaLocked(true)
	e.voltaOuAvancaLocked(false)
	if got := e.modelo.Atual(); got != 3 {
		t.Fatalf("avançar depois de voltar: página %d, quer 3", got)
	}
}

// TestSaltoNovoDepoisDeVoltarApagaAvancar prova a regra de ramo: depois de voltar, um salto novo
// apaga o ramo de avançar, porque a história alternativa deixou de existir.
func TestSaltoNovoDepoisDeVoltarApagaAvancar(t *testing.T) {
	e := estadoComDocumento(t)
	e.saltaParaLocked(domain.Position{Page: 3, Zoom: e.modelo.Zoom()})
	e.voltaOuAvancaLocked(true)
	e.saltaParaLocked(domain.Position{Page: 2, Zoom: e.modelo.Zoom()})
	e.voltaOuAvancaLocked(false)
	if e.modelo.Atual() != 2 {
		t.Fatalf("avançar depois de salto novo mudou a página para %d; o ramo devia ter sumido", e.modelo.Atual())
	}
}

// TestSaltoParaMesmaPosicaoNaoEmpilha: ir para a página onde já se está não muda nada, então não
// vira um passo na pilha. Sem isso, Cmd+G repetido encheria a volta de passos que não fazem nada.
func TestSaltoParaMesmaPosicaoNaoEmpilha(t *testing.T) {
	e := estadoComDocumento(t)
	e.saltaParaLocked(domain.Position{Page: 1, ScrollY: 0, Zoom: e.modelo.Zoom()})
	if e.nav.CanBack() {
		t.Fatal("salto sem mudança de posição foi empilhado")
	}
}

// TestSaltoSemDocumentoNaoQuebra: salto sem modelo (janela ainda vazia) não pode dar nil pointer.
func TestSaltoSemDocumentoNaoQuebra(t *testing.T) {
	var e estado
	e.saltaParaLocked(domain.Position{Page: 1, Zoom: 1})
	e.voltaOuAvancaLocked(true)
	e.voltaOuAvancaLocked(false)
}

// lojaNaPasta devolve um estado com a loja de leitura num diretório temporário e um arquivo de PDF
// de mentira. A loja só precisa do caminho canônico, então o arquivo não precisa ter conteúdo PDF.
func lojaNaPasta(t *testing.T) (*estado, string, string) {
	t.Helper()
	dir := t.TempDir()
	doc := filepath.Join(dir, "doc.pdf")
	if err := os.WriteFile(doc, []byte("%PDF-1.4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(dir, "state.json")
	return &estado{leitura: readstate.Open(statePath)}, doc, statePath
}

// TestGuardaEDevolvePosicaoDoDocumento prova o AC9.7(a) no caminho da janela: a posição gravada ao
// sair volta ao abrir o mesmo arquivo. Mute do guardaPosicao reprova aqui.
func TestGuardaEDevolvePosicaoDoDocumento(t *testing.T) {
	e, doc, _ := lojaNaPasta(t)
	e.modelo = viewer.Novo(cincoPaginas())
	e.modelo.DefineViewport(300)
	e.anota = &anotacao{grav: &gravacao.Adaptador{Caminho: doc}}
	e.modelo.Aplica(domain.ActZoomIn)
	e.saltaParaLocked(domain.Position{Page: 3, Zoom: e.modelo.Zoom()})
	want := e.modelo.Posicao()

	e.guardaPosicao()

	got, ok := e.lePosicaoDoDocumento(doc)
	if !ok {
		t.Fatal("posição gravada não foi relida")
	}
	if got.Page != want.Page || !aprox(got.ScrollY, want.ScrollY) || !aprox(got.Zoom, want.Zoom) {
		t.Fatalf("relida %+v; gravada %+v", got, want)
	}
}

// TestEstadoCorrompidoNaoRestauraPosicao: arquivo de estado corrompido devolve "sem posição", e a
// abertura fica na Página 1. WHY o teste fica na janela: é esta leitura que decide se a Página
// guardada entra na tela.
func TestEstadoCorrompidoNaoRestauraPosicao(t *testing.T) {
	e, doc, statePath := lojaNaPasta(t)
	if err := os.WriteFile(statePath, []byte("{não é json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.lePosicaoDoDocumento(doc); ok {
		t.Fatal("estado corrompido devolveu posição")
	}
}

// TestGuardaSemLojaNaoQuebra: sem loja (o diretório de estado não existia ou não foi resolvido), a
// janela segue sem posição de leitura, sem erro e sem gravar.
func TestGuardaSemLojaNaoQuebra(t *testing.T) {
	var e estado
	e.guardaPosicao()
	if _, ok := e.lePosicaoDoDocumento("/nao/existe.pdf"); ok {
		t.Fatal("sem loja devolveu posição")
	}
}

// aprox compara ponto flutuante com folga: a rolagem passa por dp e zoom, e a conta não é exata.
func aprox(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

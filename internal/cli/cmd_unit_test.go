package cli

import (
	"bytes"
	"context"
	"errors"
	"image"
	"strings"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/engine/fake"
)

// spyEngine conta as chamadas de RenderPage. WHY: AC2.3 não basta ter stdout vazio; é
// preciso provar que o motor nem foi chamado para a página inválida, porque o render
// custa WASM e alocação.
type spyEngine struct {
	*fake.Fake
	renders int
}

func (s *spyEngine) RenderPage(ctx context.Context, page int, opt engine.RenderOptions) (*image.RGBA, error) {
	s.renders++
	return s.Fake.RenderPage(ctx, page, opt)
}

// docCase guarda o documento que o opener fake devolve e o espião, para o teste ler.
type docCase struct {
	spy *spyEngine
	err error
}

// fakeOpener devolve sempre o mesmo documento de duas páginas, já aberto. O caminho não
// é lido: a checagem de arquivo regular é da integração (openRegular), não do opener.
func fakeOpener(dc *docCase, setup func(f *fake.Fake)) openFunc {
	return func(ctx context.Context, path string) (engine.Engine, error) {
		if dc.err != nil {
			return nil, dc.err
		}
		f := &fake.Fake{Pages: []fake.FakePage{
			{Info: engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}}},
			{Info: engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}}},
		}}
		if setup != nil {
			setup(f)
		}
		if err := f.Open(ctx, strings.NewReader("")); err != nil {
			return nil, err
		}
		dc.spy = &spyEngine{Fake: f}
		return dc.spy, nil
	}
}

// runWith roda o despacho com os subcomandos de produção ligados ao opener dado.
func runWith(args []string, open openFunc) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := dispatch(context.Background(), newRegistry(commands(open)...), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// TestRenderUso prova as recusas de uso do render (exit 2). WHY stdout vazio em todas:
// nenhum PNG pode sair quando a entrada é inválida.
func TestRenderUso(t *testing.T) {
	cases := []struct {
		name      string
		args      []string
		wantCode  int
		wantRends int
	}{
		{name: "AC2.3 page 0 dá 2 sem render", args: []string{"render", "x.pdf", "--page", "0"}, wantCode: 2, wantRends: 0},
		{name: "AC2.3 page N+1 dá 2 sem render", args: []string{"render", "x.pdf", "--page", "3"}, wantCode: 2, wantRends: 0},
		{name: "AC2.4 dpi enorme dá 2", args: []string{"render", "x.pdf", "--dpi", "100000"}, wantCode: 2, wantRends: 1},
		{name: "dpi zero dá 2 antes de abrir", args: []string{"render", "x.pdf", "--dpi", "0"}, wantCode: 2, wantRends: 0},
		{name: "dpi NaN dá 2 antes de abrir", args: []string{"render", "x.pdf", "--dpi", "NaN"}, wantCode: 2, wantRends: 0},
		{name: "sem posicional dá 2", args: []string{"render"}, wantCode: 2, wantRends: 0},
		{name: "dois posicionais dão 2", args: []string{"render", "a.pdf", "b.pdf"}, wantCode: 2, wantRends: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dc := &docCase{}
			code, stdout, stderr := runWith(tc.args, fakeOpener(dc, nil))
			if code != tc.wantCode {
				t.Fatalf("exit = %d, quero %d (stderr=%q)", code, tc.wantCode, stderr)
			}
			if stdout != "" {
				t.Fatalf("stdout = %d bytes, quero vazio", len(stdout))
			}
			if dc.spy != nil && dc.spy.renders != tc.wantRends {
				t.Fatalf("RenderPage chamado %d vezes, quero %d", dc.spy.renders, tc.wantRends)
			}
		})
	}
}

// TestRenderErroDoMotorDeixaStdoutVazio prova que falha no render não deixa nada no stdout.
// Negativo plantado: um mutante que escreve um cabeçalho PNG antes do render faz este teste
// reprovar (stdout não vazio).
func TestRenderErroDoMotorDeixaStdoutVazio(t *testing.T) {
	dc := &docCase{}
	code, stdout, _ := runWith([]string{"render", "x.pdf"}, fakeOpener(dc, func(f *fake.Fake) {
		f.RenderErr = errors.New("motor falhou")
	}))
	if code != 1 {
		t.Fatalf("exit = %d, quero 1", code)
	}
	if stdout != "" {
		t.Fatalf("stdout = %d bytes, quero vazio", len(stdout))
	}
}

// TestRenderSucessoEscreveSoPNG prova que o stdout é um PNG e nada além dele. Sem isto, um
// log acidental misturado no stdout corromperia a imagem sem o exit code mudar.
func TestRenderSucessoEscreveSoPNG(t *testing.T) {
	dc := &docCase{}
	code, stdout, stderr := runWith([]string{"render", "x.pdf", "--page", "2"}, fakeOpener(dc, nil))
	if code != 0 {
		t.Fatalf("exit = %d, quero 0 (stderr=%q)", code, stderr)
	}
	if !bytes.HasPrefix([]byte(stdout), []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("stdout não começa com assinatura PNG: %q", stdout[:min(len(stdout), 16)])
	}
}

// TestInfoJSONTemPages prova o AC2.1 no nível da CLI: o campo pages é o número de páginas.
func TestInfoJSONTemPages(t *testing.T) {
	dc := &docCase{}
	code, stdout, stderr := runWith([]string{"info", "x.pdf", "--json"}, fakeOpener(dc, nil))
	if code != 0 {
		t.Fatalf("exit = %d (stderr=%q)", code, stderr)
	}
	if !strings.Contains(stdout, `"pages":2`) {
		t.Fatalf("stdout sem pages=2: %q", stdout)
	}
	if !strings.Contains(stdout, `"outline":[]`) {
		t.Fatalf("sumário vazio deveria sair como []: %q", stdout)
	}
}

// TestInfoTextoSanitizaTitulo prova o AC7.4: título de bookmark com ESC, C1 e bidi sai
// sem esses caracteres quando não há --json. Negativo plantado: tirar a sanitização do
// WriteOut (ou trocá-lo por fmt.Fprint) faz este teste reprovar.
func TestInfoTextoSanitizaTitulo(t *testing.T) {
	titulo := "Cap\x1b[2J\xc2\x9b\xe2\x80\xaeitulo"
	dc := &docCase{}
	code, stdout, _ := runWith([]string{"info", "x.pdf"}, fakeOpener(dc, func(f *fake.Fake) {
		f.OutlineItems = []engine.OutlineItem{{Title: titulo, Page: 1}}
	}))
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	for _, bad := range []string{"\x1b", "\xc2\x9b", "\xe2\x80\xae"} {
		if strings.Contains(stdout, bad) {
			t.Fatalf("stdout contém %q sem sanitizar: %q", bad, stdout)
		}
	}
	if !strings.Contains(stdout, "Cap") {
		t.Fatalf("título sumiu por inteiro: %q", stdout)
	}
}

// TestInfoAnnotsJSONListaAnotacao prova que --annots põe a lista no JSON, com página,
// subtipo e QuadPoints para Highlight (AC5.1 e AC4.1, forma).
func TestInfoAnnotsJSONListaAnotacao(t *testing.T) {
	dc := &docCase{}
	code, stdout, stderr := runWith([]string{"info", "x.pdf", "--annots", "--json"}, fakeOpener(dc, func(f *fake.Fake) {
		f.Pages[0].Annots = []engine.AnnotInfo{{Page: 1, Subtype: "Highlight", Rect: domain.Rect{X0: 1, Y0: 2, X1: 3, Y1: 4}, Quads: []domain.Quad{{1, 2, 3, 4, 5, 6, 7, 8}}}}
	}))
	if code != 0 {
		t.Fatalf("exit = %d (stderr=%q)", code, stderr)
	}
	for _, want := range []string{`"annotations":[{"page":1,"subtype":"Highlight"`, `"quads":[[1,2,3,4,5,6,7,8]]`} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("stdout sem %q: %q", want, stdout)
		}
	}
}

// TestSearchSemResultadoDaArray prova o AC3.3 no formato: sem ocorrência, hits sai []
// e nunca null. Negativo plantado: devolver nil no lugar do make faz este teste reprovar.
func TestSearchSemResultadoDaArray(t *testing.T) {
	dc := &docCase{}
	code, stdout, stderr := runWith([]string{"search", "x.pdf", "nao-existe", "--json"}, fakeOpener(dc, nil))
	if code != 0 {
		t.Fatalf("exit = %d (stderr=%q)", code, stderr)
	}
	if !strings.Contains(stdout, `"hits":[]`) {
		t.Fatalf("hits sem array vazio: %q", stdout)
	}
	if strings.Contains(stdout, "null") {
		t.Fatalf("saída tem null: %q", stdout)
	}
}

// TestSearchComOcorrenciaFormatoDoGolden prova a forma do JSON: page e rects como
// [x0,y0,x1,y1], o mesmo formato de testdata/golden/search.json.
func TestSearchComOcorrenciaFormatoDoGolden(t *testing.T) {
	dc := &docCase{}
	code, stdout, _ := runWith([]string{"search", "x.pdf", "termo", "--json"}, fakeOpener(dc, func(f *fake.Fake) {
		f.Pages[1].Lines = []fake.FakeLine{{Quad: domain.Quad{72, 760, 160, 760, 72, 768, 160, 768}, Text: "termo"}}
	}))
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(stdout, `"version":1`) || !strings.Contains(stdout, `"query":"termo"`) {
		t.Fatalf("cabeçalho do golden ausente: %q", stdout)
	}
	if !strings.Contains(stdout, `"page":2,"rects":[[72,760,160,768]]`) {
		t.Fatalf("ocorrência fora do formato do golden: %q", stdout)
	}
}

// TestArgumentosPosicionaisFaltando prova o uso de info e search sem argumentos: exit 2.
func TestArgumentosPosicionaisFaltando(t *testing.T) {
	for _, args := range [][]string{{"info"}, {"search"}, {"search", "x.pdf"}} {
		dc := &docCase{}
		code, stdout, _ := runWith(args, fakeOpener(dc, nil))
		if code != 2 || stdout != "" {
			t.Fatalf("%v: exit=%d stdout=%q, quero 2 e vazio", args, code, stdout)
		}
	}
}

// TestRenderPaginaGiganteComDPIAltoDaUm separa as duas causas do erro de tamanho. Uma página
// que já estoura os 64 MP no dpi padrão é culpa do arquivo (AC6.1, exit 1), mesmo com
// --dpi 200. Negativo plantado: trocar culpaDoDPI por "dpi > padrão" faz este teste dar 2.
func TestRenderPaginaGiganteComDPIAltoDaUm(t *testing.T) {
	dc := &docCase{}
	code, stdout, stderr := runWith([]string{"render", "x.pdf", "--dpi", "200"}, fakeOpener(dc, func(f *fake.Fake) {
		f.Pages[0].Info.MediaBox = domain.Rect{X0: 0, Y0: 0, X1: 14400, Y1: 14400}
	}))
	if code != 1 {
		t.Fatalf("exit = %d, quero 1 (stderr=%q)", code, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %d bytes, quero vazio", len(stdout))
	}
}

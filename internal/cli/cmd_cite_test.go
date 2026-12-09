package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/engine/fake"
)

// updateGoldenCite regrava testdata/golden/cite-*.md a partir da saída atual. WHY uma flag local:
// o golden de cite é texto e não PNG; o diff tem de passar por revisão humana antes de virar
// referência (T105 pede revisão humana, e este teste não aprova nada sozinho).
var updateGoldenCite = flag.Bool("update-golden", false, "regrava os goldens de cite; exige revisão humana do diff")

// quadA e quadB são duas linhas de texto da página 1 do fake (a MediaBox 612x792 vem do opener).
var (
	quadA = domain.Quad{72, 700, 200, 700, 72, 688, 200, 688}
	quadB = domain.Quad{72, 670, 200, 670, 72, 658, 200, 658}
)

const (
	quadsA   = "72,700,200,700,72,688,200,688"
	quadsAB  = "72,700,200,700,72,688,200,688,72,670,200,670,72,658,200,658"
	textoA   = "O texto sob o primeiro quad."
	textoB   = "Segunda linha do trecho."
	notaAnot = "minha nota"
)

// setupCite põe as linhas de texto na página 1 do fake. O texto é fixo: o golden depende dele.
func setupCite(f *fake.Fake) {
	f.Pages[0].Lines = []fake.FakeLine{
		{Quad: quadA, Text: textoA},
		{Quad: quadB, Text: textoB},
	}
}

// citeRun roda o cite pela função do comando, sem passar pelo despacho de produção (T107 ainda
// não registrou o comando). Devolve o exit code, o stdout e o stderr.
func citeRun(t *testing.T, open openFunc, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := dispatch(context.Background(), newRegistry(citeCommand(citeDeps{open: open})), append([]string{"cite"}, args...), &out, &errb)
	return code, out.String(), errb.String()
}

// citeErroCodigo roda com --json e devolve o código estável do catálogo que saiu no stderr.
func citeErroCodigo(t *testing.T, open openFunc, args ...string) (int, string) {
	t.Helper()
	code, _, errs := citeRun(t, open, append(append([]string{}, args...), "--json")...)
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(errs)), &body); err != nil {
		t.Fatalf("stderr não é JSON de erro: %v; stderr = %q", err, errs)
	}
	return code, body.Error.Code
}

// compara lê o golden e confere a saída byte a byte. Com -update-golden, grava a saída no lugar.
func comparaGoldenCite(t *testing.T, nome, got string) {
	t.Helper()
	caminho := filepath.Join("..", "..", "testdata", "golden", nome)
	if *updateGoldenCite {
		if err := os.WriteFile(caminho, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(caminho)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("saída diverge do golden %s:\n--- got\n%s\n--- want\n%s", nome, got, want)
	}
}

// AC10.1: a citação simples sai com "> " em cada linha, uma linha ">" e a referência com a página
// do usuário (1-based). Golden testdata/golden/cite-simples.md (pendente de revisão humana).
func TestCiteSimplesGolden(t *testing.T) {
	dc := &docCase{}
	code, out, errs := citeRun(t, fakeOpener(dc, setupCite), citeFixture(t, "basic.pdf"), "--page", "1", "--quads", quadsAB)
	if code != 0 {
		t.Fatalf("exit = %d, quer 0; stderr = %q", code, errs)
	}
	comparaGoldenCite(t, "cite-simples.md", out)
}

// AC10.2: dentro do vault, a referência vira wikilink com REL em barras e rótulo sem ".pdf".
// O vault é a pasta testdata, então REL = basic.pdf. Golden cite-obsidian.md (pendente de revisão).
func TestCiteObsidianGolden(t *testing.T) {
	dc := &docCase{}
	pdf := citeFixture(t, "basic.pdf")
	code, out, errs := citeRun(t, fakeOpener(dc, setupCite), pdf, "--page", "1", "--quads", quadsAB,
		"--format", "obsidian", "--vault", filepath.Dir(pdf))
	if code != 0 {
		t.Fatalf("exit = %d, quer 0; stderr = %q", code, errs)
	}
	if errs != "" {
		t.Fatalf("aviso indevido em stderr: %q", errs)
	}
	comparaGoldenCite(t, "cite-obsidian.md", out)
}

// AC10.2: PDF fora do vault cai no simples e avisa em stderr; exit 0. Negativo plantado: sem o
// aviso (mutante em cmd_cite.go), este teste reprova.
func TestCitePdfForaDoVaultCaiNoSimplesComAviso(t *testing.T) {
	dc := &docCase{}
	code, out, errs := citeRun(t, fakeOpener(dc, setupCite), citeFixture(t, "basic.pdf"), "--page", "1", "--quads", quadsA,
		"--format", "obsidian", "--vault", t.TempDir())
	if code != 0 {
		t.Fatalf("exit = %d, quer 0; stderr = %q", code, errs)
	}
	if !strings.Contains(errs, "aviso") {
		t.Fatalf("stderr sem aviso de queda para simples: %q", errs)
	}
	if !strings.HasSuffix(out, "> — basic.pdf, p. 1\n") {
		t.Fatalf("referência não saiu no simples: %q", out)
	}
}

// AC10.7 (parte do CLI): link simbólico dentro do vault que aponta para fora não conta como
// dentro. A resolução de symlinks dos dois lados é o que segura isso.
func TestCiteSymlinkParaForaNaoContaComoDentro(t *testing.T) {
	vault := t.TempDir()
	link := filepath.Join(vault, "basic.pdf")
	if err := os.Symlink(citeFixture(t, "basic.pdf"), link); err != nil {
		t.Skipf("symlink indisponível: %v", err)
	}
	dc := &docCase{}
	_, out, errs := citeRun(t, fakeOpener(dc, setupCite), link, "--page", "1", "--quads", quadsA,
		"--format", "obsidian", "--vault", vault)
	if !strings.Contains(errs, "aviso") {
		t.Fatalf("symlink para fora foi aceito como dentro do vault; stderr = %q", errs)
	}
	if strings.Contains(out, "[[") {
		t.Fatalf("link Obsidian saiu para PDF fora do vault: %q", out)
	}
}

// AC10.2: texto e nome de arquivo hostis não quebram a citação. Cada linha da saída tem "> ",
// exceto a linha ">" vazia, e C1/bidi/ESC não saem. Texto de entrada é dado não confiável (§3).
func TestCiteTextoHostilNaoQuebraACitacao(t *testing.T) {
	bidi := string(rune(0x202E))
	hostil := "primeira\nsegunda [[x]] | # <b>" + "\x1b" + bidi
	dc := &docCase{}
	open := fakeOpener(dc, func(f *fake.Fake) {
		f.Pages[0].Lines = []fake.FakeLine{{Quad: quadA, Text: hostil}}
	})
	code, out, errs := citeRun(t, open, citeFixture(t, "basic.pdf"), "--page", "1", "--quads", quadsA)
	if code != 0 {
		t.Fatalf("exit = %d; stderr = %q", code, errs)
	}
	for _, ln := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if ln != ">" && !strings.HasPrefix(ln, "> ") {
			t.Fatalf("linha sem prefixo de citação: %q em %q", ln, out)
		}
	}
	if strings.ContainsAny(out, "\x1b") || strings.Contains(out, bidi) {
		t.Fatalf("controle ou bidi sobreviveu: %q", out)
	}
}

// AC10.5: --annot usa o texto sob os quads da Anotação e acrescenta a nota como "> Nota: ...".
func TestCiteAnotacaoComNota(t *testing.T) {
	ai := engine.AnnotInfo{Page: 1, AnnotsIndex: 0, Subtype: "Highlight", Quads: []domain.Quad{quadA}, Contents: notaAnot}
	key := domain.Canonical(ai.KeyFields())
	dc := &docCase{}
	open := fakeOpener(dc, func(f *fake.Fake) {
		setupCite(f)
		f.Pages[0].Annots = []engine.AnnotInfo{ai}
	})
	code, out, errs := citeRun(t, open, citeFixture(t, "basic.pdf"), "--annot", key)
	if code != 0 {
		t.Fatalf("exit = %d; stderr = %q", code, errs)
	}
	want := "> " + textoA + "\n>\n> Nota: " + notaAnot + "\n> — basic.pdf, p. 1\n"
	if out != want {
		t.Fatalf("saída = %q, quer %q", out, want)
	}
}

// AC10.5: chave inexistente sai com 2 e código de uso.
func TestCiteChaveInexistenteExit2(t *testing.T) {
	dc := &docCase{}
	code, codigo := citeErroCodigo(t, fakeOpener(dc, setupCite), citeFixture(t, "basic.pdf"), "--annot", "chave-que-nao-existe")
	if code != 2 || codigo != "usage" {
		t.Fatalf("exit=%d código=%q, quer 2 e usage", code, codigo)
	}
}

// AC10.1: página fora do intervalo é o erro do catálogo page_range, exit 2. Página 0 é 1-based,
// então também cai aqui. Negativo plantado: sem a validação de página, o SelectionText recebe
// página 3 e o teste reprova.
func TestCitePaginaForaDoIntervaloExit2(t *testing.T) {
	for _, p := range []string{"0", "3"} {
		dc := &docCase{}
		code, codigo := citeErroCodigo(t, semLimitePagina(fakeOpener(dc, setupCite)), citeFixture(t, "basic.pdf"), "--page", p, "--quads", quadsA)
		if code != 2 || codigo != "page_range" {
			t.Fatalf("--page %s: exit=%d código=%q, quer 2 e page_range", p, code, codigo)
		}
	}
}

// Quads inválidos vêm do catálogo: contagem que não é múltiplo de 8 e lista vazia.
func TestCiteQuadsInvalidosExit2(t *testing.T) {
	casos := map[string]string{
		"contagem": "72,700,200",
		"vazio":    "",
	}
	for nome, q := range casos {
		dc := &docCase{}
		code, _ := citeErroCodigo(t, fakeOpener(dc, setupCite), citeFixture(t, "basic.pdf"), "--page", "1", "--quads", q)
		if code != 2 {
			t.Fatalf("%s: exit=%d, quer 2", nome, code)
		}
	}
}

// Combinações de flags erradas saem com 2 antes de abrir o PDF.
func TestCiteUsoErradoExit2SemAbrir(t *testing.T) {
	casos := map[string][]string{
		"format invalido":    {"--page", "1", "--quads", quadsA, "--format", "pdf"},
		"vault sem obsidian": {"--page", "1", "--quads", quadsA, "--vault", "/tmp"},
		"annot com page":     {"--annot", "k", "--page", "1"},
		"sem page nem annot": {"--quads", quadsA},
	}
	for nome, args := range casos {
		abriu := false
		open := func(ctx context.Context, path string) (engine.Engine, error) {
			abriu = true
			return nil, os.ErrNotExist
		}
		code, _, _ := citeRun(t, open, append([]string{citeFixture(t, "basic.pdf")}, args...)...)
		if code != 2 {
			t.Fatalf("%s: exit=%d, quer 2", nome, code)
		}
		if abriu {
			t.Fatalf("%s: o PDF foi aberto antes da validação de flags", nome)
		}
	}
}

// Sem argumento posicional, o uso aparece e nenhum PDF é aberto.
func TestCiteSemPdfExit2(t *testing.T) {
	dc := &docCase{}
	code, _, _ := citeRun(t, fakeOpener(dc, setupCite), "--page", "1", "--quads", quadsA)
	if code != 2 {
		t.Fatalf("exit=%d, quer 2", code)
	}
}

// citeFixture devolve o caminho absoluto de um arquivo de testdata/. WHY um helper próprio: o
// fixture de cmd_integration_test.go tem build tag de integração, e o teste de cite roda no
// unitário com o engine fake.
func citeFixture(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// engineSemLimitePagina devolve página e texto para qualquer número, como um motor que não
// valida intervalo. WHY: o fake já recusa página fora do intervalo, e então a checagem do CLI
// nunca seria exercida; com este motor, só a validação em cmd_cite.go recusa a página 0 ou 3.
type engineSemLimitePagina struct {
	engine.Engine
}

func (e engineSemLimitePagina) PageInfo(page int) (engine.PageInfo, error) {
	return engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 612, Y1: 792}}, nil
}

func (e engineSemLimitePagina) SelectionText(page int, quads []domain.Quad) (string, error) {
	return "", nil
}

// semLimitePagina embrulha um opener para que o motor devolvido não valide página.
func semLimitePagina(open openFunc) openFunc {
	return func(ctx context.Context, path string) (engine.Engine, error) {
		d, err := open(ctx, path)
		if err != nil {
			return nil, err
		}
		return engineSemLimitePagina{Engine: d}, nil
	}
}

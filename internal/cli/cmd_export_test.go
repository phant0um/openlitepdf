package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/engine/fake"
)

// relogioFixo é o instante que o export grava em "exported". WHY fixo: sem ele o teste leria o dia
// em que rodou, e o golden e os asserts de frontmatter mudariam sem nenhuma alteração de código.
func relogioFixo() time.Time {
	return time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
}

// exportDepsCom monta as dependências com o documento fake e o relógio fixo. setup põe as
// anotações nas páginas antes de o fake abrir.
func exportDepsCom(dc *docCase, setup func(f *fake.Fake)) exportDeps {
	return exportDeps{open: fakeOpener(dc, setup), now: relogioFixo}
}

// runExport roda o despacho com o subcomando export-annots ligado às deps dadas. args traz o nome
// do subcomando como primeiro item, igual à linha de comando real.
func runExport(deps exportDeps, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := dispatch(context.Background(), newRegistry(exportCommand(deps)), args, &out, &errb)
	return code, out.String(), errb.String()
}

// marcaRealce é uma anotação de realce visível na página dada. O fake não lê o PDF, então a
// anotação precisa dizer tudo o que a montagem usa: subtipo, retângulo e a flag de visível (CA).
func marcaRealce(pagina int) engine.AnnotInfo {
	return engine.AnnotInfo{
		Page:    pagina,
		Subtype: "Highlight",
		CA:      1,
		Rect:    domain.Rect{X0: 72, Y0: 688, X1: 200, Y1: 700},
	}
}

// TestExportSemAnotacoesSaiComZero cobre AC11.3: sem Anotações o .md tem só o título, a linha
// "Sem anotações." e o frontmatter; exit 0 e stderr vazio. Negativo plantado: se o caso vazio
// caísse no caminho de erro, o exit viraria 1 e o teste reprova.
func TestExportSemAnotacoesSaiComZero(t *testing.T) {
	dc := &docCase{}
	code, out, errb := runExport(exportDepsCom(dc, nil), "export-annots", pdfTemp(t))
	if code != 0 {
		t.Fatalf("exit %d, esperado 0; stderr %q", code, errb)
	}
	for _, quer := range []string{"# doc.pdf", "Sem anotações.", "pages: 2", `exported: "2026-12-09T12:00:00Z"`} {
		if !strings.Contains(out, quer) {
			t.Errorf("stdout sem %q:\n%s", quer, out)
		}
	}
	if strings.Contains(out, "## Página") {
		t.Errorf("documento sem anotações não deveria ter seção:\n%s", out)
	}
	if errb != "" {
		t.Errorf("stderr deveria estar vazio, veio %q", errb)
	}
}

// TestExportDataVemDoRelogioInjetado prova que "exported" sai do relógio passado, não do real.
// Negativo plantado: se o comando usasse time.Now, o valor não bateria com 2026-12-09.
func TestExportDataVemDoRelogioInjetado(t *testing.T) {
	dc := &docCase{}
	code, out, _ := runExport(exportDepsCom(dc, nil), "export-annots", pdfTemp(t))
	if code != 0 {
		t.Fatalf("exit %d, esperado 0", code)
	}
	if !strings.Contains(out, `exported: "2026-12-09T12:00:00Z"`) {
		t.Fatalf("data não veio do relógio injetado:\n%s", out)
	}
}

// TestExportCorteAvisaEmStderrEExitZero cobre AC11.4: o motor corta em 10.000 e o export para
// nesse número, com aviso em stderr e exit 0; o corpo também carrega o aviso. Negativo plantado:
// se o aviso de stderr sumisse, a checagem do "aviso:" reprova.
func TestExportCorteAvisaEmStderrEExitZero(t *testing.T) {
	dc := &docCase{}
	setup := func(f *fake.Fake) {
		anots := make([]engine.AnnotInfo, domain.MaxAnnotsListed+1)
		for i := range anots {
			anots[i] = marcaRealce(1)
		}
		f.Pages[0].Annots = anots
	}
	code, out, errb := runExport(exportDepsCom(dc, setup), "export-annots", pdfTemp(t))
	if code != 0 {
		t.Fatalf("exit %d, esperado 0 (corte não é falha); stderr %q", code, errb)
	}
	if !strings.Contains(errb, "aviso:") {
		t.Fatalf("stderr sem aviso de corte: %q", errb)
	}
	if !strings.Contains(out, "> Aviso: a exportação parou em 10.000 anotações.") {
		t.Fatalf("corpo do .md sem o aviso de corte")
	}
}

// TestExportUsoSaiComDois cobre os erros de uso: sem PDF, formato desconhecido, obsidian sem
// vault e vault inexistente. Em todos o documento nunca é aberto, porque erro de uso não toca o
// motor. Negativo plantado: se a validação rodasse depois do open, dc.spy não seria nil.
func TestExportUsoSaiComDois(t *testing.T) {
	casos := map[string]func(pdf string) []string{
		"sem PDF":              func(string) []string { return nil },
		"formato desconhecido": func(pdf string) []string { return []string{pdf, "--format", "pdf"} },
		"obsidian sem vault":   func(pdf string) []string { return []string{pdf, "--format", "obsidian"} },
		"vault inexistente": func(pdf string) []string {
			return []string{pdf, "--format", "obsidian", "--vault", filepath.Join(t.TempDir(), "nao-existe")}
		},
	}
	for nome, monta := range casos {
		t.Run(nome, func(t *testing.T) {
			dc := &docCase{}
			code, out, _ := runExport(exportDepsCom(dc, nil), append([]string{"export-annots"}, monta(pdfTemp(t))...)...)
			if code != 2 {
				t.Fatalf("exit %d, esperado 2", code)
			}
			if dc.spy != nil {
				t.Fatal("o documento foi aberto com pedido de uso inválido")
			}
			if out != "" {
				t.Fatalf("stdout com erro de uso: %q", out)
			}
		})
	}
}

// TestExportObsidianDentroDoVaultUsaWikilink cobre AC11.5: o PDF dentro do vault gera a
// referência [[REL#page=P|...]] com o caminho em barras. Negativo plantado: se o REL saísse
// com o caminho absoluto, o wikilink não casaria com "sub/doc.pdf".
func TestExportObsidianDentroDoVaultUsaWikilink(t *testing.T) {
	vault := t.TempDir()
	pasta := filepath.Join(vault, "sub")
	if err := os.MkdirAll(pasta, 0o700); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(pasta, "doc.pdf")
	if err := os.WriteFile(pdf, []byte("%PDF-1.4\n%%EOF\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dc := &docCase{}
	setup := func(f *fake.Fake) { f.Pages[0].Annots = []engine.AnnotInfo{marcaRealce(1)} }
	code, out, errb := runExport(exportDepsCom(dc, setup), "export-annots", pdf, "--format", "obsidian", "--vault", vault)
	if code != 0 {
		t.Fatalf("exit %d, esperado 0; stderr %q", code, errb)
	}
	if !strings.Contains(out, "[[sub/doc.pdf#page=1|") {
		t.Fatalf("referência obsidian ausente:\n%s", out)
	}
}

// TestExportObsidianForaDoVaultCaiNoSimples cobre a queda do AC10.2 aplicada ao export: PDF fora
// do vault sai no formato simples, com aviso em stderr e exit 0. Negativo plantado: se a queda
// não existisse, o wikilink apontaria para um caminho que não está no vault.
func TestExportObsidianForaDoVaultCaiNoSimples(t *testing.T) {
	vault := t.TempDir()
	pdf := pdfTemp(t)
	dc := &docCase{}
	setup := func(f *fake.Fake) { f.Pages[0].Annots = []engine.AnnotInfo{marcaRealce(1)} }
	code, out, errb := runExport(exportDepsCom(dc, setup), "export-annots", pdf, "--format", "obsidian", "--vault", vault)
	if code != 0 {
		t.Fatalf("exit %d, esperado 0; stderr %q", code, errb)
	}
	if !strings.Contains(errb, "fora") {
		t.Fatalf("stderr sem aviso de PDF fora do vault: %q", errb)
	}
	if strings.Contains(out, "[[") {
		t.Fatalf("PDF fora do vault não deveria gerar wikilink:\n%s", out)
	}
}

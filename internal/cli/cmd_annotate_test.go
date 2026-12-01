package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/store"
	"openlitepdf/internal/worker"
	"openlitepdf/internal/writer"
)

// fakeWriter substitui o worker. Conta as chamadas: se o flag errado chegar ao Save, o writer
// é chamado, e o teste de uso reprova. Em modo normal copia o original e acrescenta um %%EOF,
// o que basta para o Save passar a prova de prefixo sem rodar o worker real.
type fakeWriter struct {
	calls     int
	lastReq   worker.Request
	err       error
	rewritten bool
}

var _ writer.AnnotWriter = (*fakeWriter)(nil)

func (f *fakeWriter) Write(ctx context.Context, in, tmp *os.File, req worker.Request) (worker.Outcome, error) {
	f.calls++
	f.lastReq = req
	if f.err != nil {
		return worker.Outcome{}, f.err
	}
	if _, err := io.Copy(tmp, in); err != nil {
		return worker.Outcome{}, err
	}
	_, err := tmp.Write([]byte("\n%%EOF\n"))
	return worker.Outcome{Rewritten: f.rewritten}, err
}

// anotaDeps monta as dependências do annotate com o writer fake, um Root temporário e o relógio
// fixo. O relógio fixo deixa o teste comparar o /M byte a byte.
func anotaDeps(t *testing.T, w *fakeWriter) annotDeps {
	t.Helper()
	dc := &docCase{}
	return annotDeps{
		open: fakeOpener(dc, nil),
		newSaver: func(allow bool) (store.Saver, error) {
			return store.Saver{Writer: w, Root: t.TempDir(), Now: time.Now, AllowDuplicate: allow}, nil
		},
		now: func() time.Time { return time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC) },
	}
}

// pdfTemp cria um arquivo de teste. O conteúdo não importa para o fake; só o sha entra no fluxo.
func pdfTemp(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "doc.pdf")
	if err := os.WriteFile(p, []byte("%PDF-1.4\n%%EOF\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// runAnotacao roda o despacho com o subcomando annotate ligado ao deps dado.
func runAnotacao(deps annotDeps, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := dispatch(context.Background(), newRegistry(annotateCommand(deps)), append([]string{"annotate"}, args...), &out, &errb)
	return code, out.String(), errb.String()
}

// quadsValidos é o highlight do AC4.1 dentro da MediaBox 612x792 do fake.
const quadsValidos = "72,700,200,700,72,688,200,688"

// TestAnnotateErroDeUsoNaoChamaSave cobre a regra AC4.9: cada entrada inválida sai com 2 e o
// writer nunca é chamado, então não há backup nem temporário. Negativo plantado: se a validação
// for removida do fluxo, o writer é chamado e o teste reprova.
func TestAnnotateErroDeUsoNaoChamaSave(t *testing.T) {
	muitos := strings.TrimSuffix(strings.Repeat("1,", 1025*8), ",")
	casos := map[string][]string{
		"tipo inválido":           {"--type", "squiggly", "--quads", quadsValidos},
		"quads NaN":               {"--type", "highlight", "--quads", "NaN,700,200,700,72,688,200,688"},
		"quads não múltiplo de 8": {"--type", "highlight", "--quads", "1,2,3"},
		"mais de 1024 quads":      {"--type", "highlight", "--quads", muitos},
		"texto acima de 4096":     {"--type", "note", "--text", strings.Repeat("a", 4097), "--quads", quadsValidos},
		"force sem rewrite":       {"--type", "highlight", "--quads", quadsValidos, "--force"},
		"fora da MediaBox":        {"--type", "highlight", "--quads", "1000,700,1100,700,1000,688,1100,688"},
		"texto em highlight":      {"--type", "highlight", "--text", "oi", "--quads", quadsValidos},
	}
	for nome, extra := range casos {
		t.Run(nome, func(t *testing.T) {
			w := &fakeWriter{}
			args := append([]string{pdfTemp(t)}, extra...)
			code, out, _ := runAnotacao(anotaDeps(t, w), args...)
			if code != 2 {
				t.Fatalf("exit %d, esperado 2", code)
			}
			if w.calls != 0 {
				t.Fatalf("writer chamado %d vez(es) com pedido inválido: nada pode ser gravado", w.calls)
			}
			if out != "" {
				t.Fatalf("stdout com erro de uso: %q", out)
			}
		})
	}
}

// TestAnnotateMapeiaErrosDoSave cobre AC4.5 e AC4.6 na borda: o erro do worker vira exit 1 com
// a causa e o próximo passo do catálogo, sem o aviso de sucesso. Negativo plantado: se o mapeamento
// caísse em "internal", a mensagem com --rewrite sumiria e o teste reprova.
func TestAnnotateMapeiaErrosDoSave(t *testing.T) {
	casos := []struct {
		nome string
		err  error
		quer string
	}{
		{"versão anterior a 1.4 pede --rewrite", domain.ErrNeedRewrite, "--rewrite"},
		{"assinatura será invalidada", domain.ErrSignatureWillBreak, "invalidaria"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			w := &fakeWriter{err: c.err}
			code, _, errb := runAnotacao(anotaDeps(t, w), pdfTemp(t), "--type", "highlight", "--quads", quadsValidos)
			if code != 1 {
				t.Fatalf("exit %d, esperado 1", code)
			}
			if !strings.Contains(errb, c.quer) {
				t.Fatalf("stderr sem %q: %q", c.quer, errb)
			}
		})
	}
}

// TestAnnotateCausaDoCatalogoNoUso prova que o erro de tipo sai com a causa do catálogo e não
// com a mensagem crua do sentinela. Negativo plantado: sem o comoUso, a causa vira
// "tipo de anotação desconhecido" em minúscula e o teste reprova.
func TestAnnotateCausaDoCatalogoNoUso(t *testing.T) {
	w := &fakeWriter{}
	code, _, errb := runAnotacao(anotaDeps(t, w), pdfTemp(t), "--type", "squiggly", "--quads", quadsValidos)
	if code != 2 {
		t.Fatalf("exit %d, esperado 2", code)
	}
	if !strings.Contains(errb, "Tipo de anotação desconhecido") {
		t.Fatalf("stderr sem a causa do catálogo: %q", errb)
	}
}

// fakeLister faz o papel do pdfium para a duplicata: devolve as anotações e a MediaBox.
type fakeLister struct {
	anots []engine.AnnotInfo
}

func (f fakeLister) Annotations(page int) ([]engine.AnnotInfo, error) { return f.anots, nil }
func (f fakeLister) PageInfo(page int) (engine.PageInfo, error) {
	return engine.PageInfo{MediaBox: domain.Rect{X0: 0, Y0: 0, X1: 595, Y1: 842}}, nil
}

// TestAnnotateDuplicataAvisaSemGravar cobre AC4.15 na borda: a marca igual já visível sai com 0,
// aviso no stderr, stdout vazio e duplicate:true no JSON, e o writer nunca roda. Negativo
// plantado: se o aviso de duplicata for removido, o stderr fica vazio e o teste reprova.
func TestAnnotateDuplicataAvisaSemGravar(t *testing.T) {
	var q domain.Quad
	copy(q[:], []float64{72, 700, 200, 700, 72, 688, 200, 688})
	marca := engine.AnnotInfo{Page: 1, Subtype: "Highlight", CA: 1,
		Rect: domain.Rect{X0: 72, Y0: 688, X1: 200, Y1: 700}, Quads: []domain.Quad{q}}

	w := &fakeWriter{}
	deps := anotaDeps(t, w)
	deps.newSaver = func(allow bool) (store.Saver, error) {
		return store.Saver{Writer: w, Root: t.TempDir(), Now: time.Now, AllowDuplicate: allow,
			Inspect: func(ctx context.Context, r io.ReadSeeker) (store.AnnotLister, func() error, error) {
				return fakeLister{anots: []engine.AnnotInfo{marca}}, func() error { return nil }, nil
			}}, nil
	}
	code, out, errb := runAnotacao(deps, "--json", pdfTemp(t), "--type", "highlight", "--quads", quadsValidos)
	if code != 0 {
		t.Fatalf("exit %d, esperado 0", code)
	}
	if w.calls != 0 {
		t.Fatalf("writer chamado %d vez(es) numa duplicata", w.calls)
	}
	if !strings.Contains(errb, "nada foi gravado") {
		t.Fatalf("stderr sem o aviso de duplicata: %q", errb)
	}
	var res annotResultJSON
	if err := json.Unmarshal([]byte(out), &res); err != nil || !res.Duplicate {
		t.Fatalf("JSON sem duplicate:true: %v %q", err, out)
	}
}

// TestAnnotateSucessoJSONEData cobre AC4.1 no nível da CLI: exit 0, JSON com os campos do
// contrato, e o /M sai do relógio injetado no formato D:YYYYMMDDHHmmSSZ.
func TestAnnotateSucessoJSONEData(t *testing.T) {
	w := &fakeWriter{}
	code, out, _ := runAnotacao(anotaDeps(t, w), "--json", pdfTemp(t), "--type", "highlight", "--quads", quadsValidos)
	if code != 0 {
		t.Fatalf("exit %d, esperado 0", code)
	}
	var res annotResultJSON
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("stdout não é JSON: %v: %q", err, out)
	}
	if res.Path == "" || len(res.SHA256) != 64 || res.Backup == "" || res.Rewritten || res.Duplicate {
		t.Fatalf("JSON inesperado: %+v", res)
	}
	if w.lastReq.Date != "D:20261117120000Z" {
		t.Fatalf("data %q, esperado D:20261117120000Z", w.lastReq.Date)
	}
}

// TestAnnotateRewriteComForceAvisaAssinatura cobre AC4.6 no lado de sucesso: com --rewrite --force
// e reescrita, o aviso de assinatura invalidada sai no stderr. Negativo plantado: sem o ramo
// `if force` o aviso some e o teste reprova.
func TestAnnotateRewriteComForceAvisaAssinatura(t *testing.T) {
	w := &fakeWriter{rewritten: true}
	code, _, errb := runAnotacao(anotaDeps(t, w), pdfTemp(t), "--type", "highlight", "--quads", quadsValidos, "--rewrite", "--force")
	if code != 0 {
		t.Fatalf("exit %d, esperado 0", code)
	}
	if !strings.Contains(errb, "assinatura digital, ela foi invalidada") {
		t.Fatalf("stderr sem o aviso de assinatura: %q", errb)
	}
}

//go:build integration

package store

import (
	"bytes"
	"context"
	"io"
	"os"
	"testing"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine/pdfium"
	"openlitepdf/internal/worker"
	"openlitepdf/internal/writer"
)

// pdfiumInspector é o Inspector de produção: abre o documento pelo motor real sobre o fd já
// aberto pelo Save. O fechamento libera o motor, não o fd (o Save ainda usa o fd depois).
func pdfiumInspector(ctx context.Context, r io.ReadSeeker) (AnnotLister, func() error, error) {
	e, err := pdfium.New(ctx, pdfium.Options{})
	if err != nil {
		return nil, nil, err
	}
	if err := e.Open(ctx, r); err != nil {
		_ = e.Close()
		return nil, nil, err
	}
	return e, e.Close, nil
}

// dupQuads monta o highlight do AC4.1 com a coordenada x0 deslocada em delta pontos.
// WHY deslocar só x0: é a coordenada que o teste de 0,02 e 0,004 pt mexe, e o resto do quad
// fica igual ao da marca gravada antes.
func dupQuads(delta float64) []float64 {
	return []float64{72 + delta, 700, 200, 700, 72, 688, 200, 688}
}

// dupReq é o pedido de highlight na página 1 com o quad deslocado.
func dupReq(delta float64) worker.Request {
	return worker.Request{Page: 1, Type: "highlight", Quads: dupQuads(delta), Date: "D:20261117000000Z"}
}

// dupSaver monta o Saver de produção: writer real (processo filho com a tag integration) e
// Inspector pdfium. allow liga o --allow-duplicate.
func dupSaver(t *testing.T, bin string, allow bool) Saver {
	t.Helper()
	return Saver{
		Writer:         writer.Supervisor{Exe: bin},
		Root:           t.TempDir(),
		Now:            time.Now,
		Inspect:        pdfiumInspector,
		AllowDuplicate: allow,
	}
}

// dupSalva executa um save sobre p com o sha atual do disco, como a CLI faz a cada comando.
func dupSalva(t *testing.T, s Saver, p string, req worker.Request) Result {
	t.Helper()
	res, err := s.Save(context.Background(), p, svSHA(t, p), req)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	return res
}

// dupEOFs conta os %%EOF do arquivo. Cada incremento acrescenta um; igual antes = nada gravado.
func dupEOFs(t *testing.T, p string) int {
	t.Helper()
	dados, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Count(dados, []byte("%%EOF"))
}

// TestIntegAnnotateDuasVezesEhDuplicata é o AC4.15 principal: a mesma marca, pedida duas vezes.
// A segunda devolve Duplicate, o sha fica igual e nenhum incremento entra no arquivo.
func TestIntegAnnotateDuasVezesEhDuplicata(t *testing.T) {
	bin := integBuildBinario(t)
	p := integCopia(t, integBasicPDF)
	s := dupSaver(t, bin, false)

	primeira := dupSalva(t, s, p, dupReq(0))
	if primeira.Duplicate {
		t.Fatal("primeira gravação marcada como duplicata num arquivo limpo")
	}
	eofAntes := dupEOFs(t, p)
	shaAntes := svSHA(t, p)

	segunda := dupSalva(t, s, p, dupReq(0))
	if !segunda.Duplicate {
		t.Fatal("segunda gravação igual não virou duplicata")
	}
	if got := svSHA(t, p); got != shaAntes {
		t.Fatalf("sha mudou na duplicata: %s, quer %s", got, shaAntes)
	}
	if got := dupEOFs(t, p); got != eofAntes {
		t.Fatalf("%%%%EOF = %d, quer %d (incremento gravado na duplicata)", got, eofAntes)
	}
}

// TestIntegFixturesHostisGravam cobre os três negativos do AC4.15 com o quad da marca de
// referência. Cada fixture tem a mesma geometria, mas nenhum é uma marca visível que o app
// possa reconhecer como duplicata: oculta, sem /AP desenhável, ou em camada desligada.
func TestIntegFixturesHostisGravam(t *testing.T) {
	bin := integBuildBinario(t)
	casos := []struct {
		nome    string
		fixture string
	}{
		{"(a) hostile-hidden-dup: marca oculta", "../../testdata/hostile-hidden-dup.pdf"},
		{"(e) hidden-dup-oc: camada /OC desligada", "../../testdata/hidden-dup-oc.pdf"},
		{"(f) hidden-dup-ap: /AP sem conteúdo", "../../testdata/hidden-dup-ap.pdf"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			p := integCopia(t, c.fixture)
			s := dupSaver(t, bin, false)
			shaAntes := svSHA(t, p)

			res := dupSalva(t, s, p, dupReq(0))
			if res.Duplicate {
				t.Fatal("negativo plantado suprimiu a gravação: a marca oculta/invisível contou como duplicata")
			}
			if svSHA(t, p) == shaAntes {
				t.Fatal("sha não mudou: nada foi gravado")
			}
		})
	}
}

// TestIntegDeslocamentoDeQuad separa os dois lados da tolerância do ADR 0005 com a marca real:
// 0,02 pt grava de novo, 0,004 pt é a mesma marca.
func TestIntegDeslocamentoDeQuad(t *testing.T) {
	bin := integBuildBinario(t)

	t.Run("0,02 pt diferente grava", func(t *testing.T) {
		p := integCopia(t, integBasicPDF)
		s := dupSaver(t, bin, false)
		dupSalva(t, s, p, dupReq(0))
		if res := dupSalva(t, s, p, dupReq(0.02)); res.Duplicate {
			t.Fatal("0,02 pt diferente foi tratado como duplicata")
		}
	})

	t.Run("0,004 pt diferente não grava (mesma marca)", func(t *testing.T) {
		p := integCopia(t, integBasicPDF)
		s := dupSaver(t, bin, false)
		dupSalva(t, s, p, dupReq(0))
		if res := dupSalva(t, s, p, dupReq(0.004)); !res.Duplicate {
			t.Fatal("0,004 pt diferente gravou de novo; a tolerância do ADR é de 1 centésimo")
		}
	})
}

// TestIntegAllowDuplicateGrava: com --allow-duplicate o usuário pede a gravação mesmo com a
// marca já visível, e o arquivo cresce um incremento.
func TestIntegAllowDuplicateGrava(t *testing.T) {
	bin := integBuildBinario(t)
	p := integCopia(t, integBasicPDF)
	dupSalva(t, dupSaver(t, bin, false), p, dupReq(0))
	eofAntes := dupEOFs(t, p)

	res := dupSalva(t, dupSaver(t, bin, true), p, dupReq(0))
	if res.Duplicate {
		t.Fatal("AllowDuplicate ainda devolveu Duplicate")
	}
	if got := dupEOFs(t, p); got != eofAntes+1 {
		t.Fatalf("%%%%EOF = %d, quer %d (um incremento a mais)", got, eofAntes+1)
	}
	// ADR 0005, Emenda 3: a segunda marca igual sai com o sufixo, porque o pdfcpu recusa ID repetido.
	nms := dupNMs(t, p)
	base := dupNMBase(t)
	if len(nms) != 2 || nms[0] != base || nms[1] != base+"-2" {
		t.Fatalf("/NM da página = %v, quer [%s %s-2]", nms, base, base)
	}
}

// dupNMs devolve os /NM das anotações da página 1, pela leitura do pdfium (o mesmo que o app vê).
func dupNMs(t *testing.T, p string) []string {
	t.Helper()
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	lista, fecha, err := pdfiumInspector(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fecha() }()
	anots, err := lista.Annotations(1)
	if err != nil {
		t.Fatal(err)
	}
	var nms []string
	for _, a := range anots {
		nms = append(nms, a.NM)
	}
	return nms
}

// dupNMBase é o /NM que o worker grava para dupReq(0), calculado pelo mesmo caminho de produção.
func dupNMBase(t *testing.T) string {
	t.Helper()
	campos, err := worker.DedupFields(dupReq(0), dupMedia)
	if err != nil {
		t.Fatal(err)
	}
	return domain.NMLabel(campos)
}

// TestIntegNMDoFixtureEhOQueOWorkerGravaria é o gate do negativo (a). Sem ele, o hostile-hidden-dup
// podia plantar um /NM que o app nunca gera e o caso passava de graça. Aqui o /NM do fixture tem
// de ser exatamente o que o worker gravaria para o mesmo pedido.
func TestIntegNMDoFixtureEhOQueOWorkerGravaria(t *testing.T) {
	nomes := dupNMs(t, "../../testdata/hostile-hidden-dup.pdf")
	if len(nomes) != 1 {
		t.Fatalf("anotações no fixture = %d, quer 1", len(nomes))
	}
	if base := dupNMBase(t); nomes[0] != base {
		t.Fatalf("/NM do fixture = %q, o worker gravaria %q: o negativo (a) não exercita a colisão", nomes[0], base)
	}
}

// Compilação falha se o motor pdfium deixar de cumprir AnnotLister: o Inspector de produção
// depende disso.
var _ AnnotLister = (*pdfium.Engine)(nil)

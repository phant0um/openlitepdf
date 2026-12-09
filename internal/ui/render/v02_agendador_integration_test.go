//go:build integration

package render

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"openlitepdf/internal/cli"
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/pagecache"
)

// v02Escala é o zoom de tela que os testes de agendador usam. WHY 2.0: é a escala do render de
// produção nos testes de perf da v0.1 (144 dpi), então o custo por página é o real e não o de um
// zoom de teste.
const v02Escala = 2.0

// v02Pausa é o tempo que o usuário fica numa página antes de rolar para a próxima (AC12.5).
const v02Pausa = 300 * time.Millisecond

// v02Quadro reproduz, sem a janela Gio, o que internal/ui/window.go faz a cada quadro para uma
// página visível: Mantem com as visíveis, Imagem da visível e PreparaVizinha para k−1 e k+1.
// WHY copiar a sequência e não chamar a janela: o teste precisa do agendador real, mas a janela
// precisa de thread Gio. Se window.go mudar a ordem, este helper precisa acompanhar.
func v02Quadro(r *Renderer, k, total int, escala float64) {
	chave := Chave{Page: k, ScaleMilli: int(escala * 1000)}
	r.Mantem(map[Chave]bool{chave: true})
	r.Imagem(k, escala)
	for _, v := range Vizinhas(k, total) {
		r.PreparaVizinha(v, escala)
	}
}

// v02Espera repete cond até ser verdadeira ou estourar o prazo. WHY prazo e não sleep fixo: o
// render real tem tempo variável; um sleep ou passa sem prova ou atrasa o teste sem motivo.
// Cada volta curta dá ao dono do motor tempo de terminar um item.
func v02Espera(t *testing.T, prazo time.Duration, desc string, cond func() bool) {
	t.Helper()
	fim := time.Now().Add(prazo)
	for !cond() {
		if time.Now().After(fim) {
			t.Fatalf("prazo de %v estourou esperando: %s", prazo, desc)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// v02Ocioso diz se o dono não tem trabalho na fila nem no motor. WHY ler os campos sob a trava:
// é o mesmo critério que o laço usa para decidir sair; "ocioso" aqui é o que AC12.1 chama de
// render ficar ocioso.
func v02Ocioso(r *Renderer) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.fila) == 0 && len(r.vizinhas) == 0 && r.rodando == nil
}

// v02AbreMotor abre o PDF pelo caminho de produção (cli.OpenDocument: PDFium real com cache de
// compilação) e devolve o motor com o número de páginas. WHY cli e não pdfium.New direto: é a
// mesma regra de abertura que a UI usa, então o teste não cria um caminho paralelo.
func v02AbreMotor(t *testing.T, pdf string) (engine.Engine, int) {
	t.Helper()
	eng, err := cli.OpenDocument(context.Background(), pdf)
	if err != nil {
		t.Fatalf("abrir %s: %v", pdf, err)
	}
	n, err := eng.PageCount()
	if err != nil {
		_ = eng.Close()
		t.Fatalf("PageCount: %v", err)
	}
	return eng, n
}

// v02NovoRenderer monta o Renderer real sobre o motor dado. O Fecha no Cleanup fecha o motor pelo
// dono, na ordem certa, e não deixa render pendurado entre testes.
func v02NovoRenderer(t *testing.T, eng engine.Engine) (*Renderer, *pagecache.Cache[*image.RGBA]) {
	t.Helper()
	cache := pagecache.New[*image.RGBA](pagecache.DefaultBudget)
	r := Novo(cache, func() {})
	if err := r.Abre(func() (engine.Engine, error) { return eng, nil }); err != nil {
		t.Fatalf("Abre: %v", err)
	}
	t.Cleanup(r.Fecha)
	return r, cache
}

// TestIntegAC121AgendadorPoeVizinhasNoCache: depois que a visível k fica pronta e o dono fica
// ocioso, o cache tem k−1 e k+1. É o efeito de AC12.1 ponta a ponta com o motor real.
func TestIntegAC121AgendadorPoeVizinhasNoCache(t *testing.T) {
	pdf := filepath.Join("..", "..", "..", "testdata", "perf-300p.pdf")
	eng, n := v02AbreMotor(t, pdf)
	r, cache := v02NovoRenderer(t, eng)

	const k = 10
	milli := int(v02Escala * 1000)
	naCache := func(p int) bool {
		_, ok := cache.Get(Chave{Page: p, ScaleMilli: milli})
		return ok
	}

	// Primeiro a visível: sem ela pronta, as vizinhas nem começam (fila de visível tem prioridade).
	v02Espera(t, 60*time.Second, "página visível k pronta", func() bool {
		v02Quadro(r, k, n, v02Escala)
		return naCache(k)
	})
	// Depois o ócio: as vizinhas entram no cache e o dono não tem mais nada na fila.
	v02Espera(t, 60*time.Second, "vizinhas k−1 e k+1 no cache com o dono ocioso", func() bool {
		v02Quadro(r, k, n, v02Escala)
		return naCache(k-1) && naCache(k+1) && v02Ocioso(r)
	})
	t.Logf("AC12.1: cache tem k−1=%d e k+1=%d com o dono ocioso (k=%d, total=%d, bytes no cache=%d)",
		k-1, k+1, k, n, cache.Bytes())
}

// v02Gravador envolve o motor e guarda o erro de cada RenderPage por página. WHY gravar: Falhou
// diz só que a página falhou; o teste de AC12.4 precisa provar que a causa foi o teto de pixels e
// não outro erro, senão uma falha por acidente passaria como recusa correta.
type v02Gravador struct {
	engine.Engine
	mu    sync.Mutex
	erros map[int]error
}

func (g *v02Gravador) RenderPage(ctx context.Context, pagina int, opt engine.RenderOptions) (*image.RGBA, error) {
	img, err := g.Engine.RenderPage(ctx, pagina, opt)
	if err != nil {
		g.mu.Lock()
		g.erros[pagina] = err
		g.mu.Unlock()
	}
	return img, err
}

// erroDe devolve o último erro gravado da página, ou nil.
func (g *v02Gravador) erroDe(pagina int) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.erros[pagina]
}

// v02PdfDuasPaginas grava um PDF de duas páginas: a 1 é carta comum e a 2 tem MediaBox de
// 20000 pt de lado. Com escala 2 a página 2 dá 40000 × 40000 px, bem acima de 64 MP. WHY montar
// o PDF no teste e não um fixture: o tamanho é o ponto do teste, e um fixture grande esconderia
// o motivo. O xref é calculado aqui para o PDFium não depender de reparo.
func v02PdfDuasPaginas(t *testing.T, ladoGrande string) string {
	t.Helper()
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 " + ladoGrande + " " + ladoGrande + "] >>",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	p := filepath.Join(t.TempDir(), "gigante.pdf")
	if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestIntegAC124VizinhaUsaOMesmoTetoDePixels: a página gigante como vizinha é recusada pelo mesmo
// teto de 64 MP que a visível, sem travar o agendador. WHY dois casos no mesmo teste: a prova de
// "mesmo caminho" é a igualdade do resultado. Se a vizinha tivesse um atalho, ela passaria onde a
// visível recusa (ou o contrário), e a comparação falharia.
func TestIntegAC124VizinhaUsaOMesmoTetoDePixels(t *testing.T) {
	pdf := v02PdfDuasPaginas(t, "20000")
	milli := int(v02Escala * 1000)

	// Cada caso abre motor e renderer próprios. WHY não reaproveitar: depois de uma falha, Falhou
	// fica verdadeiro para a página e Imagem não a refaz; o segundo caso não exerceria nada.
	t.Run("vizinha", func(t *testing.T) {
		base, n := v02AbreMotor(t, pdf)
		if n != 2 {
			t.Fatalf("PDF de teste com %d páginas, esperava 2", n)
		}
		g := &v02Gravador{Engine: base, erros: map[int]error{}}
		r, cache := v02NovoRenderer(t, g)

		// Visível é a página 1; a 2 entra como k+1 e tem de ser recusada pelo teto.
		v02Espera(t, 30*time.Second, "vizinha página 2 marcada como falha", func() bool {
			v02Quadro(r, 1, 2, v02Escala)
			return r.Falhou(2, v02Escala)
		})
		if _, ok := cache.Get(Chave{Page: 2, ScaleMilli: milli}); ok {
			t.Fatal("AC12.4: página acima de 64 MP entrou no cache como vizinha")
		}
		if err := g.erroDe(2); !errors.Is(err, domain.ErrPageTooLarge) {
			t.Fatalf("AC12.4 vizinha: erro = %v, quer domain.ErrPageTooLarge (teto de pixels)", err)
		}
		// O agendador não trava: a visível 1 continua chegando ao cache com a vizinha recusada.
		v02Espera(t, 30*time.Second, "visível 1 pronta com vizinha recusada", func() bool {
			v02Quadro(r, 1, 2, v02Escala)
			_, ok := cache.Get(Chave{Page: 1, ScaleMilli: milli})
			return ok
		})
	})

	// Mesma página pedida pelo caminho visível. Se os dois caminhos divergissem, a vizinha poderia
	// passar por um atalho que a visível não tem, e o caso de vizinha ficaria verde por engano.
	t.Run("visivel", func(t *testing.T) {
		base, _ := v02AbreMotor(t, pdf)
		g := &v02Gravador{Engine: base, erros: map[int]error{}}
		r, _ := v02NovoRenderer(t, g)

		v02Espera(t, 30*time.Second, "visível 2 marcada como falha", func() bool {
			v02Quadro(r, 2, 2, v02Escala)
			return r.Falhou(2, v02Escala)
		})
		if err := g.erroDe(2); !errors.Is(err, domain.ErrPageTooLarge) {
			t.Fatalf("AC12.4 visível: erro = %v, quer domain.ErrPageTooLarge", err)
		}
		t.Log("AC12.4: página de 40000×40000 px recusada com ErrPageTooLarge pelos dois caminhos (vizinha e visível)")
	})
}

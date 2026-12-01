//go:build integration

package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"syscall"
	"testing"
	"time"

	"openlitepdf/internal/engine"
)

// Metas do ADR 0004 (seção Nova meta). Ficam em constantes e não literais dentro do assert para
// o negativo plantado usar o mesmo comparador com um teto menor, sem mexer no teto real.
// WHY MiB (1<<20) e não 1e6: a unidade é a do ru_maxrss convertido para bytes. Se o ADR quis
// dizer 10^6 bytes, a diferença é 4,8%, e o relatório precisa dizer qual usou.
const (
	perfTetoMediana   = time.Second             // AC1.3: render quente, mediana
	perfTetoFrio      = 1500 * time.Millisecond // AC1.3: primeira abertura com cache vazio
	perfTetoRSSPag1   = 250 << 20               // AC1.4: RSS renderizando a página 1
	perfTetoPicoTodas = 600 << 20               // AC1.4: pico renderizando todas as páginas
	perfAmostras      = 5                       // AC1.3: 5 medidas, 1 de aquecimento descartada
	perfAmostrasFrio  = 3                       // AC1.3 frio: mediana de 3 aberturas, HOME novo cada uma
	perfEscala        = 2.0                     // 144 dpi / 72 pt por polegada, mesmo padrão do render
)

// perfEnvFilho marca a execução filha do pico de todas as páginas. Com a variável definida, o
// TestPerfFilhoTodasPaginas renderiza; sem ela, o teste pula (só o pai o aciona).
const perfEnvFilho = "OLP_PERF_FILHO"

// perfMediana devolve a mediana de uma amostra. Ordena uma cópia para não reordenar o slice de
// quem chamou. Com número par de amostras, a média dos dois do meio.
// WHY mediana e não média: um pico de disco ou de escalonador numa amostra não deve reprovar o AC.
func perfMediana(xs []time.Duration) time.Duration {
	c := append([]time.Duration(nil), xs...)
	sort.Slice(c, func(i, j int) bool { return c[i] < c[j] })
	n := len(c)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return c[n/2]
	}
	return (c[n/2-1] + c[n/2]) / 2
}

// perfDentro é o comparador de limite: valor estritamente menor que o teto. "Menos de 1 s"
// do AC quer dizer que exatamente 1 s já reprova.
// WHY genérico: serve a tempo (time.Duration) e a bytes (int64) sem duplicar a regra.
func perfDentro[T int64 | time.Duration](valor, teto T) bool {
	return valor < teto
}

// perfMaxrssBytes converte o campo Maxrss do getrusage para bytes. A unidade não é a mesma entre
// sistemas e o número sozinho engana: no macOS (XNU) ru_maxrss já vem em BYTES; no Linux vem em
// KILOBYTES (man getrusage). Tratar o valor do macOS como KB multiplicaria por 1024 e o RSS de
// 209 MB viraria 200 GB, reprovando tudo; tratar o do Linux como bytes faria 200 MB parecer 200 KB
// e aprovaria qualquer coisa. Por isso a conversão é explícita e testada com valor conhecido.
// Retorna false para SO sem convenção conhecida, para o chamador falhar em vez de chutar.
func perfMaxrssBytes(maxrss int64, goos string) (int64, bool) {
	switch goos {
	case "darwin":
		return maxrss, true
	case "linux":
		return maxrss * 1024, true
	}
	return 0, false
}

// perfExec é uma medida de uma execução do binário: tempo de parede e pico de RSS do processo.
type perfExec struct {
	parede time.Duration
	rss    int64 // bytes
}

// perfRoda executa `render` como subprocesso real com HOME dado e mede. O PNG vai para /dev/null
// (cmd.Stdout nil): o teste mede o render, não o custo de carregar uma imagem na memória do teste.
// WHY ProcessState.SysUsage e não Getrusage(RUSAGE_CHILDREN): o ProcessState é o rusage deste
// filho só, então não mistura outros filhos que o go test tenha gerado antes. Mesma leitura do
// ru_maxrss que o AC1.4 pede, sem a soma de todos os filhos.
func perfRoda(t *testing.T, bin, home string, args ...string) perfExec {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), "HOME="+home)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	ini := time.Now()
	if err := cmd.Run(); err != nil {
		t.Fatalf("render %v: %v\n%s", args, err, errb.String())
	}
	parede := time.Since(ini)
	ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("SysUsage não é *syscall.Rusage nesta plataforma")
	}
	rss, ok := perfMaxrssBytes(int64(ru.Maxrss), runtime.GOOS)
	if !ok {
		t.Fatalf("ru_maxrss: sem convenção de unidade para %s", runtime.GOOS)
	}
	return perfExec{parede: parede, rss: rss}
}

// TestPerfNegativoPlantado: o comparador tem que reprovar valores acima do teto. Se ele passasse
// tudo, os asserts de AC1.3 e AC1.4 ficariam verdes de graça (gate que nunca reprovou não vale).
func TestPerfNegativoPlantado(t *testing.T) {
	// Mediana de 1,4 s está acima do teto de 1 s: tem que reprovar.
	acima := []time.Duration{1200, 1300, 1400, 1500, 1600}
	for i := range acima {
		acima[i] *= time.Millisecond
	}
	if m := perfMediana(acima); perfDentro(m, perfTetoMediana) {
		t.Fatalf("negativo: mediana %v acima do teto %v foi aceita", m, perfTetoMediana)
	}
	// Exatamente no teto também reprova: o AC diz "menos de".
	if perfDentro(perfTetoMediana, perfTetoMediana) {
		t.Fatal("negativo: valor igual ao teto foi aceito; o AC exige menor que")
	}
	// RSS de 300 MiB contra o teto de 250 MiB: tem que reprovar.
	if perfDentro(int64(300<<20), int64(perfTetoRSSPag1)) {
		t.Fatal("negativo: RSS 300 MiB foi aceito contra teto de 250 MiB")
	}
	// E um valor abaixo do teto passa, senão o comparador reprova tudo e o teste acima não prova nada.
	if !perfDentro(int64(100<<20), int64(perfTetoRSSPag1)) {
		t.Fatal("comparador reprova valor abaixo do teto")
	}
}

// TestPerfConverteMaxrss: prova a conversão de unidade com valor conhecido. Um pico de 209 MiB
// em bytes no macOS e o mesmo pico em KB no Linux têm que dar o mesmo número de bytes.
func TestPerfConverteMaxrss(t *testing.T) {
	const esperado = int64(209 << 20)
	if got, ok := perfMaxrssBytes(esperado, "darwin"); !ok || got != esperado {
		t.Fatalf("darwin: got %d ok=%v, want %d (já em bytes)", got, ok, esperado)
	}
	if got, ok := perfMaxrssBytes(esperado/1024, "linux"); !ok || got != esperado {
		t.Fatalf("linux: got %d ok=%v, want %d (KB para bytes)", got, ok, esperado)
	}
	if _, ok := perfMaxrssBytes(1, "plan9"); ok {
		t.Fatal("SO desconhecido devia falhar, não chutar a unidade")
	}
}

// perfPicoFilho executa o próprio binário de teste como filho e devolve o pico de RSS dele.
// WHY processo filho e não o go test pai: o pico do pai inclui o runtime do go test e todo o
// resto que ele carregou; o filho só tem o motor e as páginas. Usa o mesmo binário de teste
// (os.Args[0]) para não precisar de build extra, e só roda o subteste de filho.
// DIFERENÇA para o AC: isto não é o binário headless `openlitepdf`. É o caminho de produção
// (cli.OpenDocument + um engine só, como a UI), medido num processo isolado. Registrado aqui
// e no relatório, porque o número pode diferir do binário que o usuário roda.
// Retorna erro se o filho falhar: sem exit 0 não há Maxrss confiável para ler.
// HOME é parâmetro: com cache de compilação quente o pico mede a renderização (o que o AC1.4
// pede); com HOME vazio o pico soma a compilação do wazero, que é custo de init e fica em log.
func perfPicoFilho(t *testing.T, pdf, home string) (int64, error) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestPerfFilhoTodasPaginas$", "-test.count=1")
	cmd.Env = append(os.Environ(), "HOME="+home, perfEnvFilho+"="+pdf)
	var saida bytes.Buffer
	cmd.Stdout, cmd.Stderr = &saida, &saida
	if err := cmd.Run(); err != nil {
		return 0, fmt.Errorf("filho falhou: %v\n%s", err, saida.String())
	}
	ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		return 0, fmt.Errorf("SysUsage não é *syscall.Rusage")
	}
	rss, ok := perfMaxrssBytes(int64(ru.Maxrss), runtime.GOOS)
	if !ok {
		return 0, fmt.Errorf("ru_maxrss: sem convenção de unidade para %s", runtime.GOOS)
	}
	return rss, nil
}

// TestPerfFilhoTodasPaginas é o corpo do filho. Sem a env, pula: só o pai o aciona.
// HOW: usa o caminho de produção (cli.OpenDocument) e um único engine para as páginas 1..N em
// sequência, como a UI faz (internal/ui/render mantém um engine só por documento). Cada imagem
// é descartada logo depois, então o pico é do engine e não de um acúmulo de páginas.
func TestPerfFilhoTodasPaginas(t *testing.T) {
	pdf := os.Getenv(perfEnvFilho)
	if pdf == "" {
		t.Skip("filho do pico de todas as páginas: só roda com " + perfEnvFilho)
	}
	// Mesmo primeiro passo do main: sem ele o filho mediria um processo sem o limite de
	// memória que o binário real liga, e o pico não representaria o produto.
	AplicaLimiteDeMemoria()
	ctx := context.Background()
	eng, err := OpenDocument(ctx, pdf)
	if err != nil {
		t.Fatalf("abrir %s: %v", pdf, err)
	}
	defer func() { _ = eng.Close() }()
	n, err := eng.PageCount()
	if err != nil {
		t.Fatalf("PageCount: %v", err)
	}
	for p := 1; p <= n; p++ {
		if _, err := eng.RenderPage(ctx, p, engine.RenderOptions{Scale: perfEscala, Annotations: true}); err != nil {
			t.Fatalf("render pág. %d: %v", p, err)
		}
	}
}

// TestPerfRenderPagina1 é o gate de AC1.3 e AC1.4. Constrói o binário uma vez e compartilha
// entre os subtestes.
func TestPerfRenderPagina1(t *testing.T) {
	bin := anConstroiBin(t)

	t.Run("AC1.3-quente", func(t *testing.T) {
		doc := anCopia(t, "perf-300p.pdf")
		home := t.TempDir()
		// Aquecimento descartado: enche o cache de compilação do wazero em `home`.
		perfRoda(t, bin, home, "render", doc, "--page", "1")

		var tempos []time.Duration
		var rssMax int64
		for i := 0; i < perfAmostras; i++ {
			m := perfRoda(t, bin, home, "render", doc, "--page", "1")
			tempos = append(tempos, m.parede)
			if m.rss > rssMax {
				rssMax = m.rss
			}
		}
		med := perfMediana(tempos)
		t.Logf("AC1.3 mediana (5 amostras, 1 aquecimento descartado) = %v; amostras = %v", med, tempos)
		if !perfDentro(med, perfTetoMediana) {
			t.Errorf("AC1.3: mediana %v não é menor que %v", med, perfTetoMediana)
		}
		t.Logf("AC1.4 RSS pág. 1 (pico entre as amostras) = %.1f MiB", float64(rssMax)/(1<<20))
		if !perfDentro(rssMax, int64(perfTetoRSSPag1)) {
			t.Errorf("AC1.4: RSS pág. 1 %.1f MiB não é menor que %d MiB", float64(rssMax)/(1<<20), perfTetoRSSPag1>>20)
		}
	})

	t.Run("AC1.3-frio", func(t *testing.T) {
		doc := anCopia(t, "perf-300p.pdf")
		// Cada abertura com HOME novo e vazio: sem cache de compilação, como o primeiro uso.
		var frios []time.Duration
		for i := 0; i < perfAmostrasFrio; i++ {
			frios = append(frios, perfRoda(t, bin, t.TempDir(), "render", doc, "--page", "1").parede)
		}
		med := perfMediana(frios)
		t.Logf("AC1.3 frio: mediana de %d aberturas = %v; amostras = %v", perfAmostrasFrio, med, frios)
		if !perfDentro(med, perfTetoFrio) {
			t.Errorf("AC1.3: frio mediano %v não é menor que %v", med, perfTetoFrio)
		}
	})

	t.Run("AC1.4-todas-paginas", func(t *testing.T) {
		doc := anCopia(t, "perf-300p.pdf")
		// HOW: um render pelo binário real aquece o cache de compilação neste HOME, e o filho
		// reusa o mesmo HOME. WHY: o AC1.4 mede a renderização das 300 páginas; a compilação
		// do wazero é custo de init, coberto pelo AC1.3 frio. O pico com cache vazio continua
		// medido e logado abaixo, para não sumir da vista.
		home := t.TempDir()
		perfRoda(t, bin, home, "render", doc, "--page", "1")
		rss, err := perfPicoFilho(t, doc, home)
		if err != nil {
			t.Fatal(err)
		}
		if frio, err := perfPicoFilho(t, doc, t.TempDir()); err == nil {
			t.Logf("informativo: pico do filho com cache vazio (compilação + render) = %.1f MiB", float64(frio)/(1<<20))
		}
		t.Logf("AC1.4 pico RSS renderizando todas as páginas (filho, 300 pág.) = %.1f MiB", float64(rss)/(1<<20))
		if !perfDentro(rss, int64(perfTetoPicoTodas)) {
			t.Errorf("AC1.4: pico %.1f MiB não é menor que %d MiB", float64(rss)/(1<<20), perfTetoPicoTodas>>20)
		}
	})

	t.Run("AC1.4-real-pdf", func(t *testing.T) {
		pdfReal := os.Getenv("OLP_REAL_PDF")
		if pdfReal == "" {
			t.Log("OLP_REAL_PDF não definido: RSS no PDF real fora do repo pulado")
			return
		}
		if _, err := os.Stat(pdfReal); err != nil {
			t.Fatalf("OLP_REAL_PDF aponta para arquivo inexistente: %v", err)
		}
		home := t.TempDir()
		perfRoda(t, bin, home, "render", pdfReal, "--page", "1")
		m := perfRoda(t, bin, home, "render", pdfReal, "--page", "1")
		t.Logf("AC1.4 RSS pág. 1 no PDF real = %.1f MiB", float64(m.rss)/(1<<20))
		if !perfDentro(m.rss, int64(perfTetoRSSPag1)) {
			t.Errorf("AC1.4: RSS pág. 1 no PDF real %.1f MiB não é menor que %d MiB", float64(m.rss)/(1<<20), perfTetoRSSPag1>>20)
		}
		rss, err := perfPicoFilho(t, pdfReal, home)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("AC1.4 pico RSS todas as páginas no PDF real = %.1f MiB", float64(rss)/(1<<20))
		if !perfDentro(rss, int64(perfTetoPicoTodas)) {
			t.Errorf("AC1.4: pico no PDF real %.1f MiB não é menor que %d MiB", float64(rss)/(1<<20), perfTetoPicoTodas>>20)
		}
	})
}

// TestPerfNegativoFilho: arquivo inexistente faz o filho falhar. O pai tem que devolver erro e
// não um Maxrss de um processo que nem renderizou; senão um filho quebrado passaria com RSS baixo.
func TestPerfNegativoFilho(t *testing.T) {
	if _, err := perfPicoFilho(t, filepath.Join(t.TempDir(), "nao-existe.pdf"), t.TempDir()); err == nil {
		t.Fatal("negativo: filho com PDF inexistente devia reprovar, mas o pai aceitou")
	}
}

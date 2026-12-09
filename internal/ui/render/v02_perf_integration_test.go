//go:build integration

package render

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"openlitepdf/internal/cli"
)

// Metas do AC12.5. Ficam em constantes para o negativo plantado usar o mesmo comparador.
const (
	v02TetoRSS      = 600 << 20 // AC12.5: RSS de pico continua abaixo de 600 MB (MiB, como a v0.1)
	v02FracaoMinima = 0.9       // AC12.5: ao menos 90% dos passos com a próxima página no cache
	v02EnvFilho     = "OLP_V02_PERF_FILHO"
	v02MarcaPerf    = "OLP_V02_PERF" // prefixo da linha de números que o filho imprime para o pai
)

// v02FracaoOK compara em inteiro (acertos·10 ≥ passos·9) para não depender de ponto flutuante no
// limite de 90%. WHY assim: 9 de 10 passos passa exatamente; 0,9 em float pode arredondar para o lado errado.
func v02FracaoOK(acertos, passos int) bool {
	return passos > 0 && acertos*10 >= passos*9
}

// v02RSSDentro é o comparador de RSS: valor estritamente menor que o teto.
func v02RSSDentro(rss, teto int64) bool {
	return rss < teto
}

// v02MaxrssBytes converte ru_maxrss para bytes. WHY repetir a regra da v0.1 (perfMaxrssBytes em
// internal/cli): aquela função é não exportada e fica no pacote cli, que este pacote não deve
// alcançar por dentro. A regra é a mesma: XNU já dá bytes, Linux dá KB.
func v02MaxrssBytes(maxrss int64, goos string) (int64, bool) {
	switch goos {
	case "darwin":
		return maxrss, true
	case "linux":
		return maxrss * 1024, true
	}
	return 0, false
}

// TestPerfV02NegativoPlantado: os comparadores têm de reprovar acima do teto. Se passassem tudo,
// o AC12.5 ficaria verde sem medir nada.
func TestPerfV02NegativoPlantado(t *testing.T) {
	// 89% está abaixo de 90%: tem de reprovar. 90% exatos passam ("pelo menos").
	if v02FracaoOK(89, 100) {
		t.Fatal("negativo: 89% de passos com cache foi aceito contra mínimo de 90%")
	}
	if !v02FracaoOK(90, 100) {
		t.Fatal("negativo: exatamente 90% foi reprovado; o AC diz 'pelo menos'")
	}
	// RSS de 600 MiB em cima do teto de 600 MB: tem de reprovar (o AC diz 'abaixo').
	if v02RSSDentro(int64(v02TetoRSS), int64(v02TetoRSS)) {
		t.Fatal("negativo: RSS igual ao teto foi aceito")
	}
	if v02RSSDentro(int64(700<<20), int64(v02TetoRSS)) {
		t.Fatal("negativo: RSS 700 MiB foi aceito contra teto de 600 MiB")
	}
	// Um valor abaixo passa, senão o comparador reprova tudo e os negativos acima não provam nada.
	if !v02RSSDentro(int64(200<<20), int64(v02TetoRSS)) {
		t.Fatal("comparador reprova RSS abaixo do teto")
	}
	// Conversão de unidade com valor conhecido: 209 MiB em bytes no macOS e em KB no Linux.
	const esperado = int64(209 << 20)
	if got, ok := v02MaxrssBytes(esperado, "darwin"); !ok || got != esperado {
		t.Fatalf("darwin: got %d ok=%v, want %d", got, ok, esperado)
	}
	if got, ok := v02MaxrssBytes(esperado/1024, "linux"); !ok || got != esperado {
		t.Fatalf("linux: got %d ok=%v, want %d", got, ok, esperado)
	}
}

// TestPerfV02FilhoRolagem é o corpo do processo filho. Sem a env, pula: só o pai o aciona. Simula
// a rolagem página a página do perf-300p.pdf com a janela ausente: a cada quadro chama o mesmo
// agendamento de window.go (Mantem, Imagem e PreparaVizinha), e pausa 300 ms em cada página.
func TestPerfV02FilhoRolagem(t *testing.T) {
	pdf := os.Getenv(v02EnvFilho)
	if pdf == "" {
		t.Skip("filho da rolagem v0.2: só roda com " + v02EnvFilho)
	}
	// Mesmo primeiro passo do main: sem o limite de memória o pico não representa o produto.
	cli.AplicaLimiteDeMemoria()
	eng, n := v02AbreMotor(t, pdf)
	r, cache := v02NovoRenderer(t, eng)
	milli := int(v02Escala * 1000)
	noCache := func(p int) bool {
		_, ok := cache.Get(Chave{Page: p, ScaleMilli: milli})
		return ok
	}

	// Página 1 sem contar: é o ponto de partida, a primeira página nunca tem anterior para ter
	// preparado a vizinha. Só o passo de entrada em 2..n entra na fração.
	v02Espera(t, 60*time.Second, "página 1 pronta", func() bool {
		v02Quadro(r, 1, n, v02Escala)
		return noCache(1)
	})

	// Passo k: a página k chega à tela. Conta se já está no cache nesse instante, antes de qualquer
	// quadro da pausa, porque é isso que o usuário vê ao rolar. Depois, 300 ms com quadros.
	passos, acertos := 0, 0
	ini := time.Now()
	for k := 2; k <= n; k++ {
		passos++
		if noCache(k) {
			acertos++
		}
		fim := time.Now().Add(v02Pausa)
		for time.Now().Before(fim) {
			v02Quadro(r, k, n, v02Escala)
			time.Sleep(10 * time.Millisecond)
		}
	}
	fmt.Printf("%s passos=%d acertos=%d fracao=%.4f duracao=%v\n",
		v02MarcaPerf, passos, acertos, float64(acertos)/float64(passos), time.Since(ini).Round(time.Second))
}

// v02LeLinha acha a linha de números que o filho imprimiu e devolve passos e acertos. Erro se não
// houver: sem a linha o pai não tem fração, e não pode chutar que passou.
func v02LeLinha(saida string) (passos, acertos int, err error) {
	for _, l := range strings.Split(saida, "\n") {
		i := strings.Index(l, v02MarcaPerf+" ")
		if i < 0 {
			continue
		}
		var fracao float64
		var duracao string
		if _, e := fmt.Sscanf(l[i:], v02MarcaPerf+" passos=%d acertos=%d fracao=%f duracao=%s", &passos, &acertos, &fracao, &duracao); e != nil {
			return 0, 0, fmt.Errorf("linha de perf ilegível %q: %w", l, e)
		}
		return passos, acertos, nil
	}
	return 0, 0, fmt.Errorf("filho não imprimiu a linha %s:\n%s", v02MarcaPerf, saida)
}

// TestPerfV02RolagemPaginaAPagina é o gate de AC12.5. Roda o filho com o próprio binário de teste
// (os.Args[0]) e mede o pico de RSS dele, como a v0.1 faz: o pai inclui o runtime do go test, e o
// filho só tem o motor e as páginas. WHY processo filho: o ru_maxrss do filho é o pico dele e não
// mistura outros processos.
func TestPerfV02RolagemPaginaAPagina(t *testing.T) {
	pdf := filepath.Join("..", "..", "..", "testdata", "perf-300p.pdf")
	if _, err := os.Stat(pdf); err != nil {
		t.Fatalf("fixture perf-300p.pdf: %v", err)
	}
	// 20 min cobrem 299 passos de 300 ms mais o render; o prazo do go test continua o teto real.
	ctx, cancela := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancela()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPerfV02FilhoRolagem$", "-test.count=1")
	cmd.Env = append(os.Environ(), v02EnvFilho+"="+pdf)
	var saida bytes.Buffer
	cmd.Stdout, cmd.Stderr = &saida, &saida
	if err := cmd.Run(); err != nil {
		t.Fatalf("filho falhou: %v\n%s", err, saida.String())
	}
	passos, acertos, err := v02LeLinha(saida.String())
	if err != nil {
		t.Fatal(err)
	}
	ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		t.Fatal("SysUsage não é *syscall.Rusage nesta plataforma")
	}
	rss, ok := v02MaxrssBytes(int64(ru.Maxrss), runtime.GOOS)
	if !ok {
		t.Fatalf("ru_maxrss: sem convenção de unidade para %s", runtime.GOOS)
	}

	fracao := float64(acertos) / float64(passos)
	t.Logf("AC12.5 fração de passos com a próxima página no cache = %d/%d = %.4f (mínimo %.2f)",
		acertos, passos, fracao, v02FracaoMinima)
	t.Logf("AC12.5 RSS de pico (filho, perf-300p.pdf) = %.1f MiB (teto %d MiB)", float64(rss)/(1<<20), v02TetoRSS>>20)
	if !v02FracaoOK(acertos, passos) {
		t.Errorf("AC12.5: %d/%d passos com cache (%.4f) não chegam a 90%%", acertos, passos, fracao)
	}
	if !v02RSSDentro(rss, int64(v02TetoRSS)) {
		t.Errorf("AC12.5: RSS de pico %.1f MiB não é menor que %d MiB", float64(rss)/(1<<20), v02TetoRSS>>20)
	}
}

//go:build integration

package worker

import (
	"os"
	"strconv"
	"time"
)

// Variáveis de ambiente que só o binário compilado com -tags integration lê. O teste do
// supervisor (internal/writer) as usa para tornar os gates determinísticos:
//
//   - envAllocMB: aloca e toca N MiB depois da cópia. Faz o RSS passar do teto reduzido
//     enquanto o filho ainda vive, para o AMOSTRADOR do pai matar (AC6.4). Sem isto, a bomba
//     de testdata pica em ~15 MB e o kill só viria do ru_maxrss pós-saída.
//   - envPauseMS: dorme N ms depois da cópia. O temporário já tem bytes e o filho segue vivo,
//     então o kill por tamanho do pai acontece no meio do annotate (AC4.11). Sem a pausa o
//     filho às vezes terminava antes do primeiro tick de 10 ms e o kill não disparava.
//
// WHY depois da cópia e não antes: o AC4.11 pede o kill "após N bytes gravados".
const (
	envAllocMB = "OLP_TEST_WORKER_ALLOC_MB"
	envPauseMS = "OLP_TEST_WORKER_PAUSE_MS"
)

// ballast segura a memória alocada; numa variável de pacote o GC não a solta antes da pausa.
var ballast []byte

func afterCopyHook() {
	if mb, err := strconv.Atoi(os.Getenv(envAllocMB)); err == nil && mb > 0 {
		ballast = make([]byte, mb<<20)
		// Tocar uma vez por página de 4 KiB: memória só alocada não entra no RSS.
		for i := 0; i < len(ballast); i += 4096 {
			ballast[i] = 1
		}
	}
	if ms, err := strconv.Atoi(os.Getenv(envPauseMS)); err == nil && ms > 0 {
		time.Sleep(time.Duration(ms) * time.Millisecond)
	}
}

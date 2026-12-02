//go:build integration

// Seams de teste do supervisor: só existem sob a tag integration. WHY: os testes de teto de
// RSS (AC6.4), prazo (AC6.11) e kill por tamanho (AC4.11) precisam trocar os valores para
// provar que reprovam quando o limite é atingido. Sem a tag, a troca existiria no binário real.
package writer

import (
	"time"

	"openlitepdf/internal/domain"
)

// Cada hook começa com o valor de produção. Os testes trocam e restauram em t.Cleanup.
var (
	rssCapHook = func() int64 {
		base := float64(domain.WorkerRSSBytes)
		return int64(base * (1 + domain.WorkerRSSSlack))
	}
	workerTimeoutHook  = func() time.Duration { return domain.WorkerTimeout }
	killAfterBytesHook = func() int64 { return 0 }
	onSpawnHook        = func(pgid int) {}
)

func rssCap() int64                { return rssCapHook() }
func workerTimeout() time.Duration { return workerTimeoutHook() }
func killAfterBytes() int64        { return killAfterBytesHook() }
func onSpawn(pgid int)             { onSpawnHook(pgid) }

// prefixoEnvDeTeste deixa passar as variáveis OLP_TEST_* dos ganchos do worker
// (internal/worker/testhook_integration.go). Só existe sob a tag integration.
func prefixoEnvDeTeste() string { return "OLP_TEST_" }

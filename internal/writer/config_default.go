//go:build !integration

// Seams do supervisor em configuração de produção. Este arquivo é o único que decide teto,
// prazo e gancho para o binário normal, e não tem como mudar isso em tempo de execução.
// WHY o arquivo separado com build tag: um hook no binário de produção seria um caminho para
// afrouxar o teto de memória do worker (AC4.11) sem o usuário perceber.
package writer

import (
	"time"

	"openlitepdf/internal/domain"
)

// rssCap é o teto de kill do filho: WorkerRSSBytes com a folga de WorkerRSSSlack somada.
// WHY a folga: o amostrador não vê picos entre duas leituras; sem ela o teto acusaria falso positivo.
func rssCap() int64 {
	base := float64(domain.WorkerRSSBytes)
	return int64(base * (1 + domain.WorkerRSSSlack))
}

// workerTimeout é o prazo total do filho (domain.WorkerTimeout, AC6.11).
func workerTimeout() time.Duration {
	return domain.WorkerTimeout
}

// killAfterBytes devolve 0: o gancho de teste fica desligado em produção. O teto real do
// temporário vem de limiteTemporario (writer.go), que usa o tamanho do original.
func killAfterBytes() int64 {
	return 0
}

// prefixoEnvDeTeste devolve "": em produção nenhuma variável além de workerEnvPermitidas chega
// ao worker. WHY seam: os ganchos de integração do worker leem OLP_TEST_*, e sem este seam a
// allowlist de env (F-15) os apagaria e os testes de sandbox ficariam verdes sem testar nada.
func prefixoEnvDeTeste() string { return "" }

// onSpawn é no-op em produção. Existe para o teste de cancelamento ler o pgid do filho.
func onSpawn(pgid int) {}

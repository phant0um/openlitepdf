# Makefile do OpenLitePDF. Cada alvo é um gate; `ci` encadeia os que o CI roda.
# Recipes precisam de TAB no começo (regra do make), não de espaços.

GO ?= go
BIN := bin/openlitepdf

.PHONY: test vet lint build integration perf size app ci

# Teste padrão: sem tag, sem WASM, sem sandbox. Rápido e roda em qualquer máquina.
test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

# `go tool` executa a versão fixada no go.mod (directive tool), e não um binário
# no PATH. Assim o lint é o mesmo em todo clone e não exige install global.
lint:
	$(GO) tool golangci-lint run ./...

build:
	$(GO) build -o $(BIN) ./cmd/openlitepdf

# A tag `integration` liga os testes que tocam PDFium e sandbox de verdade.
# Ficam fora do `test` para o ciclo rápido não depender do wasm nem do sandbox-exec.
integration:
	$(GO) test -tags integration ./...

# `-run Perf` filtra só os benchmarks de tempo e RSS (AC1.3, AC1.4), que são lentos.
perf:
	$(GO) test -tags integration -run Perf ./...

# Gate de tamanho. Por enquanto só mostra o tamanho; o limite entra na T009.
size: build
	@ls -l $(BIN)

# Placeholder da T080: falha de propósito para o `make app` não parecer pronto.
app:
	@echo "T080"
	@exit 1

# A ordem em `ci` só vale com make serial (sem -j): cada alvo precisa passar antes do próximo.
ci: vet lint test build size

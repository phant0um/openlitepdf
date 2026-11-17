# Makefile do OpenLitePDF. Cada alvo é um gate; `ci` encadeia os que o CI roda.
# Recipes precisam de TAB no começo (regra do make), não de espaços.

GO ?= go
BIN := bin/openlitepdf

.PHONY: test vet lint lint-negative build integration perf size app ci

# Teste padrão: sem tag, sem WASM, sem sandbox. Rápido e roda em qualquer máquina.
test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

# `go tool` executa a versão fixada no go.mod (directive tool), e não um binário
# no PATH. Assim o lint é o mesmo em todo clone e não exige install global.
lint:
	$(GO) tool golangci-lint run ./...

# Negativo plantado: o gate só vale se reprovar um import proibido de verdade.
# O arquivo é criado, o lint roda e um trap o apaga mesmo se algo falhar no meio.
# Sucesso aqui = lint reprovou com depguard citando "os". Lint verde é falha.
lint-negative:
	@trap 'rm -f internal/domain/zz_planted.go' EXIT; \
	printf 'package domain\n\nimport "os"\n\nvar _ = os.Args\n' > internal/domain/zz_planted.go; \
	out=$$($(GO) tool golangci-lint run ./internal/domain/... 2>&1); code=$$?; \
	echo "$$out"; \
	if [ $$code -eq 0 ]; then echo "lint-negative: FALHA, lint passou com import proibido"; exit 1; fi; \
	if ! echo "$$out" | grep -q "import 'os'.*(depguard)"; then echo "lint-negative: FALHA, reprovou mas não pelo depguard de 'os'"; exit 1; fi; \
	echo "lint-negative: ok (depguard reprovou 'os')"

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
ci: vet lint lint-negative test build size

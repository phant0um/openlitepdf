# Makefile do OpenLitePDF. Cada alvo é um gate; `ci` encadeia os que o CI roda.
# Recipes precisam de TAB no começo (regra do make), não de espaços.

GO ?= go
BIN := bin/openlitepdf

.PHONY: test vet lint lint-negative build integration perf size size-negative app ci \
	hooks hooks-negative gitleaks workflow-lint workflow-negative notice notice-check notice-negative \
	fixtures fixtures-check fixtures-negative fixtures-test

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

# Gate de tamanho: reprova binário com 40 MB ou mais (AC1.5).
# `:=` e não `?=`: um SIZE_LIMIT herdado do ambiente mudaria o gate sem ninguém ver.
# A linha de comando ainda sobrescreve, e é o que o size-negative usa.
SIZE_LIMIT := 41943040

size: build
	@tam=$$(wc -c < $(BIN) | tr -d ' '); \
	echo "tamanho: $$tam bytes (limite $(SIZE_LIMIT))"; \
	if [ "$$tam" -ge $(SIZE_LIMIT) ]; then echo "size: FALHA, $$tam >= $(SIZE_LIMIT)"; exit 1; fi

# Negativo plantado: com limite 1 byte o gate precisa reprovar. Se passar, o gate é cego.
# Recursão via $(MAKE) para o limite entrar como variável de linha de comando.
size-negative:
	@out=$$($(MAKE) -s size SIZE_LIMIT=1 2>&1); code=$$?; \
	echo "$$out"; \
	if [ $$code -eq 0 ]; then echo "size-negative: FALHA, size passou com limite 1"; exit 1; fi; \
	if ! echo "$$out" | grep -q "size: FALHA"; then echo "size-negative: FALHA, reprovou sem a mensagem de tamanho"; exit 1; fi; \
	echo "size-negative: ok (size reprovou com limite 1)"

# Placeholder da T080: falha de propósito para o `make app` não parecer pronto.
app:
	@echo "T080"
	@exit 1

# Hook pre-commit versionado em `.githooks/`. `core.hooksPath` aponta o git para lá.
# Config LOCAL do repo (sem --global): só este clone muda, e o hook fica no histórico.
hooks:
	git config core.hooksPath .githooks
	@echo "hooks: core.hooksPath = .githooks (local ao repo)"

# Negativo plantado do hook: repo temporário fora da árvore, controle positivo e dois
# negativos (gofmt e gitleaks). O script explica por que o controle vem primeiro.
hooks-negative:
	@sh scripts/hooks-negative.sh

# Varre o histórico inteiro com gitleaks. --redact impede que o segredo achado vá para o log.
gitleaks:
	$(GO) tool gitleaks git --redact --no-banner .

# actionlint vive num módulo de ferramenta próprio (tools/actionlint/go.mod), não no go.mod
# principal. Motivo: golangci-lint pina gosec, que exige go.yaml.in/yaml/v4 rc.6, enquanto
# actionlint exige rc.3. Os dois não cabem no mesmo grafo de módulos (MVS escolhe rc.6 e o
# actionlint não compila). Um modfile separado isola os dois grafos. Continua sendo diretiva
# `tool` (sem install global); só o arquivo de módulo muda, via `-modfile`.
ACTIONLINT := $(GO) tool -modfile=tools/actionlint/go.mod actionlint

# Lint dos workflows: actionlint valida sintaxe; o check próprio exige pin por SHA e permissions.
workflow-lint:
	$(ACTIONLINT)
	@sh scripts/check-workflow.sh

# Negativo plantado do check: troca SHA por tag e remove permissions; cada um precisa reprovar.
workflow-negative:
	@sh scripts/workflow-negative.sh

# NOTICE gerado: go-licenses sobre os pacotes do binário, mais as seções estáticas de
# third_party/notices/. Determinístico (sem data, ordem estável): `notice` regrava o arquivo.
notice:
	@sh scripts/notice.sh gerar NOTICE

# Confere o NOTICE commitado contra a geração e se todo pacote do relatório tem atribuição.
notice-check:
	@sh scripts/notice.sh check NOTICE

# Negativo plantado: injeta dependência falsa sem atribuição no relatório. Precisa reprovar.
notice-negative:
	@sh scripts/notice-negative.sh

# Fixtures determinísticas (T006). O gerador é um módulo próprio em testdata/gen, fora do
# `./...` principal: não entra no grafo do binário nem no NOTICE. `go -C` roda o go dentro
# desse módulo sem trocar de diretório no shell; o caminho absoluto faz o gravar cair em testdata/.
FIXTURES_DIR := $(CURDIR)/testdata

# Regrava os PDFs commitados a partir do gerador. Rodar de novo tem que dar os mesmos bytes.
fixtures:
	$(GO) -C testdata/gen run . -out $(FIXTURES_DIR)

# Regenera em memória e compara byte a byte com FIXTURES_DIR. Diverge, falta ou sobra PDF → sai != 0.
# `:=` e não `?=`, pelo mesmo motivo do SIZE_LIMIT: o negativo troca o diretório pela linha de comando.
fixtures-check:
	$(GO) -C testdata/gen run . -check "$(FIXTURES_DIR)"

# Negativo plantado: copia os fixtures para temp, troca 1 byte de um (o byte 20 é dentro do
# cabeçalho do objeto 1) e roda o check contra a cópia. Tem que reprovar com a mensagem do check.
fixtures-negative:
	@tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
	cp $(FIXTURES_DIR)/*.pdf "$$tmp"/ || exit 1; \
	alvo="$$tmp/hostile-hidden-dup.pdf"; \
	b=$$(od -An -tu1 -j 20 -N 1 "$$alvo" | tr -d ' '); \
	novo=$$(( (b + 1) % 256 )); \
	printf "\\$$(printf '%03o' $$novo)" | dd of="$$alvo" bs=1 seek=20 count=1 conv=notrunc 2>/dev/null; \
	out=$$($(MAKE) -s fixtures-check FIXTURES_DIR="$$tmp" 2>&1); code=$$?; \
	echo "$$out"; \
	if [ $$code -eq 0 ]; then echo "fixtures-negative: FALHA, check passou com 1 byte alterado"; exit 1; fi; \
	if ! echo "$$out" | grep -q "fixtures-check: FALHA"; then echo "fixtures-negative: FALHA, reprovou sem a mensagem do check"; exit 1; fi; \
	echo "fixtures-negative: ok (check reprovou 1 byte alterado)"

# Lint e testes do gerador. `-C` garante que vet e gofmt olham o módulo gen, que o `./...` não enxerga.
fixtures-test:
	$(GO) -C testdata/gen vet ./...
	@out=$$(gofmt -l testdata/gen); if [ -n "$$out" ]; then echo "$$out"; echo "fixtures-test: FALHA, gofmt"; exit 1; fi
	$(GO) -C testdata/gen test ./...

# A ordem em `ci` só vale com make serial (sem -j): cada alvo precisa passar antes do próximo.
# gitleaks no histórico entra no ci porque o plano manda varrer cada commit; é o gate que
# pega segredo que já foi commitado antes do hook existir.
ci: vet lint lint-negative test build size size-negative workflow-lint workflow-negative hooks-negative gitleaks notice-check notice-negative fixtures-test fixtures-check fixtures-negative

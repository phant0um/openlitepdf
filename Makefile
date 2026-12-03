# Makefile do OpenLitePDF. Cada alvo é um gate; `ci` encadeia os que o CI roda.
# Recipes precisam de TAB no começo (regra do make), não de espaços.

GO ?= go
BIN := bin/openlitepdf

.PHONY: test vet lint lint-negative lint-negative-cli fmt-check fmt-negative build integration perf size size-negative app app-check app-negative ci \
	hooks hooks-negative gitleaks gitleaks-args-check gitleaks-args-negative gitleaks-config gitleaks-config-negative gitleaks-negative gitleaks-vars-negative tools-isolated tools-isolated-negative workflow-lint workflow-negative bidi-check bidi-negative notice notice-check notice-negative \
	fixtures fixtures-check fixtures-negative fixtures-test signed-fixtures signed-check signed-negative fuzz

# Teste padrão: sem tag, sem WASM, sem sandbox. Rápido e roda em qualquer máquina.
test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

# Ferramentas ficam em módulos próprios (tools/<nome>/go.mod), não na diretiva `tool` do
# go.mod principal. Motivo: todo módulo que entra no grafo MVS do produto herda as versões
# que as ferramentas pinam. golangci-lint e gitleaks trazem ~250 deps em conflito (gitleaks
# fixa wazero v1.9.0 via go-re2; o produto vai precisar de wazero v1.12.0). Cada módulo de
# ferramenta tem o próprio grafo, então nenhuma versão vaza para o binário.
# `go tool -modfile=` executa a versão fixada no módulo indicado, sem install global.
GOLANGCI := $(GO) tool -modfile=tools/golangci-lint/go.mod golangci-lint
# `override`: o valor vem do módulo fixado, não da linha de comando nem de MAKEFLAGS. Sem ele,
# `make gitleaks GITLEAKS=true` troca o binário e o gate passa com um no-op (ver gitleaks-vars-negative).
override GITLEAKS := $(GO) tool -modfile=tools/gitleaks/go.mod gitleaks

# Lint do código. O binário vem do tools/golangci-lint/go.mod, o mesmo em todo clone.
lint:
	$(GOLANGCI) run ./...

# fmt-check: todo .go do módulo (inclusive _test.go) tem de estar no formato do gofmt. WHY gate
# próprio: o golangci-lint daqui não roda o gofmt, e quem pegava arquivo fora do formato era só
# o pre-commit, tarde e fora do CI. HOW: git ls-files lista os .go versionados e os ainda não
# rastreados (sem os ignorados); spike/ e third_party/ ficam de fora porque não são código do
# produto. gofmt -l imprime os arquivos que mudariam; saída não vazia reprova.
fmt-check:
	@out=$$(git ls-files -co --exclude-standard '*.go' | grep -vE '^(spike|third_party)/' | xargs gofmt -l); \
	if [ -n "$$out" ]; then echo "$$out"; echo "fmt-check: FALHA, arquivos fora do gofmt (rode gofmt -w)"; exit 1; fi; \
	echo "fmt-check: ok"

# Negativo plantado do fmt-check: um _test.go mal formatado tem de reprovar. WHY _test.go: era
# o buraco que este gate fecha. O trap apaga o arquivo mesmo se algo falhar no meio.
fmt-negative:
	@trap 'rm -f internal/domain/zz_fmt_planted_test.go' EXIT; \
	printf 'package domain\n\nfunc  zzMalFormatado( ) {}\n' > internal/domain/zz_fmt_planted_test.go; \
	out=$$($(MAKE) --no-print-directory fmt-check 2>&1); code=$$?; \
	echo "$$out"; \
	if [ $$code -eq 0 ]; then echo "fmt-negative: FALHA, fmt-check passou com arquivo mal formatado"; exit 1; fi; \
	if ! echo "$$out" | grep -q "zz_fmt_planted_test.go"; then echo "fmt-negative: FALHA, reprovou mas não citou o arquivo plantado"; exit 1; fi; \
	echo "fmt-negative: ok (fmt-check reprovou o _test.go plantado)"

# Negativo plantado: o gate só vale se reprovar um import proibido de verdade.
# O arquivo é criado, o lint roda e um trap o apaga mesmo se algo falhar no meio.
# Sucesso aqui = lint reprovou com depguard citando "os". Lint verde é falha.
lint-negative:
	@trap 'rm -f internal/domain/zz_planted.go' EXIT; \
	printf 'package domain\n\nimport "os"\n\nvar _ = os.Args\n' > internal/domain/zz_planted.go; \
	out=$$($(GOLANGCI) run ./internal/domain/... 2>&1); code=$$?; \
	echo "$$out"; \
	if [ $$code -eq 0 ]; then echo "lint-negative: FALHA, lint passou com import proibido"; exit 1; fi; \
	if ! echo "$$out" | grep -q "import 'os'.*(depguard)"; then echo "lint-negative: FALHA, reprovou mas não pelo depguard de 'os'"; exit 1; fi; \
	echo "lint-negative: ok (depguard reprovou 'os')"

# Negativo plantado da regra cli-sem-estado (.golangci.yml): a CLI não pode importar readstate.
# Mesmo molde do lint-negative, com o pacote da CLI e o depguard de readstate.
lint-negative-cli:
	@trap 'rm -f internal/cli/zz_planted.go' EXIT; \
	printf 'package cli\n\nimport "openlitepdf/internal/readstate"\n\nvar _ = readstate.MaxEntries\n' > internal/cli/zz_planted.go; \
	out=$$($(GOLANGCI) run ./internal/cli/... 2>&1); code=$$?; \
	echo "$$out"; \
	if [ $$code -eq 0 ]; then echo "lint-negative-cli: FALHA, lint passou com readstate importado na CLI"; exit 1; fi; \
	if ! echo "$$out" | grep -q "readstate.*(depguard)"; then echo "lint-negative-cli: FALHA, reprovou mas não pelo depguard de readstate"; exit 1; fi; \
	echo "lint-negative-cli: ok (depguard reprovou readstate na CLI)"

build:
	$(GO) build -o $(BIN) ./cmd/openlitepdf

# A tag `integration` liga os testes que tocam PDFium e sandbox de verdade.
# Ficam fora do `test` para o ciclo rápido não depender do wasm nem do sandbox-exec.
integration:
	$(GO) test -tags integration ./...

# `-run Perf` filtra só os benchmarks de tempo e RSS (AC1.3, AC1.4), que são lentos.
perf:
	$(GO) test -tags integration -run Perf ./...

# Fuzz das bordas (T090): Quad, flags, caminho e URL. Go aceita um alvo por chamada de `-fuzz`,
# então cada alvo tem a sua linha. FUZZTIME curto de propósito: o alvo roda ~10 s e o total fica
# acima de 60 s, por isso `fuzz` NÃO entra no `ci`. Sem -fuzz, os seeds do alvo já rodam no `test`.
# `:=` como os outros valores de gate; o `$$` é o `$` que o regex do go precisa (make escapa).
FUZZTIME := 10s

fuzz:
	$(GO) test -count=1 -run='^$$' -fuzz='^FuzzPaginaIdaEVolta$$' -fuzztime=$(FUZZTIME) ./internal/ui/edicao
	$(GO) test -count=1 -run='^$$' -fuzz='^FuzzClampPonto$$' -fuzztime=$(FUZZTIME) ./internal/ui/edicao
	$(GO) test -count=1 -run='^$$' -fuzz='^FuzzURIAllowed$$' -fuzztime=$(FUZZTIME) ./internal/domain
	$(GO) test -count=1 -run='^$$' -fuzz='^FuzzSanitize$$' -fuzztime=$(FUZZTIME) ./internal/domain
	$(GO) test -count=1 -run='^$$' -fuzz='^FuzzParseQuads$$' -fuzztime=$(FUZZTIME) ./internal/domain
	$(GO) test -count=1 -run='^$$' -fuzz='^FuzzAnnotVisible$$' -fuzztime=$(FUZZTIME) ./internal/engine
	$(GO) test -count=1 -run='^$$' -fuzz='^FuzzCanonical$$' -fuzztime=$(FUZZTIME) ./internal/store
	$(GO) test -count=1 -run='^$$' -fuzz='^FuzzOpenRegular$$' -fuzztime=$(FUZZTIME) ./internal/cli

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

# Bundle ad-hoc do app (AC8.6): o binário, o Info.plist versionado e a assinatura ad-hoc.
# Sem DMG e sem notarização, de propósito. O bundle sai em build/, que está no .gitignore.
APP_NAME := OpenLitePDF
APP_DIR := build/$(APP_NAME).app
APP_BIN := $(APP_DIR)/Contents/MacOS/$(APP_NAME)
APP_PLIST := $(APP_DIR)/Contents/Info.plist

# WHY rm -rf antes: um build anterior deixa o executável velho dentro do bundle, e o codesign
# assinaria uma mistura de duas versões. Apagar primeiro é o que torna o alvo idempotente.
# WHY cada passo é uma linha: o make para no primeiro que falha, então não há falha engolida.
# WHY --timestamp=none: a assinatura ad-hoc não tem certificado, e sem isso o codesign tenta
# falar com o servidor de timestamp da Apple, o que quebra o build offline.
app:
	rm -rf "$(APP_DIR)"
	mkdir -p "$(dir $(APP_BIN))"
	$(GO) build -o "$(APP_BIN)" ./cmd/openlitepdf
	cp packaging/Info.plist "$(APP_PLIST)"
	plutil -lint "$(APP_PLIST)"
	codesign --force --sign - --timestamp=none "$(APP_DIR)"
	codesign --verify --strict "$(APP_DIR)"
	@echo "app: $(APP_DIR) assinado ad-hoc"

# Gate do bundle: o script confere assinatura, plist, executável e o tipo PDF. Recebe o caminho
# do .app como argumento para o app-negative poder apontá-lo para uma cópia adulterada.
app-check: app
	@sh scripts/app-check.sh "$(APP_DIR)"

# Negativo plantado: copia o bundle para temp, troca 1 byte dentro da área de código do executável
# (offset 16384, na página de __TEXT) depois de assinado, e exige que o app-check reprove. Antes,
# o controle: o bundle real tem de passar, senão o negativo reprovaria por outro motivo.
# O offset fica dentro de uma página assinada; se caísse fora de __TEXT o codesign poderia passar.
app-negative: app
	@sh scripts/app-check.sh "$(APP_DIR)" >/dev/null || { echo "app-negative: FALHA, controle positivo reprovou"; exit 1; }
	@tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
	cp -R "$(APP_DIR)" "$$tmp"/ || exit 1; \
	alvo="$$tmp/$(APP_NAME).app/Contents/MacOS/$(APP_NAME)"; \
	b=$$(od -An -tu1 -j 16384 -N 1 "$$alvo" | tr -d ' '); \
	novo=$$(( (b + 1) % 256 )); \
	printf "\\$$(printf '%03o' $$novo)" | dd of="$$alvo" bs=1 seek=16384 count=1 conv=notrunc 2>/dev/null; \
	out=$$(sh scripts/app-check.sh "$$tmp/$(APP_NAME).app" 2>&1); code=$$?; \
	echo "$$out"; \
	if [ $$code -eq 0 ]; then echo "app-negative: FALHA, app-check passou com 1 byte alterado"; exit 1; fi; \
	if ! echo "$$out" | grep -q "app-check: FALHA"; then echo "app-negative: FALHA, reprovou sem a mensagem do app-check"; exit 1; fi; \
	echo "app-negative: ok (app-check reprovou 1 byte alterado)"

# Hook pre-commit versionado em `.githooks/`. `core.hooksPath` aponta o git para lá.
# Config LOCAL do repo (sem --global): só este clone muda, e o hook fica no histórico.
hooks:
	git config core.hooksPath .githooks
	@echo "hooks: core.hooksPath = .githooks (local ao repo)"

# Negativo plantado do hook: repo temporário fora da árvore, controle positivo e dois
# negativos (gofmt e gitleaks). O script explica por que o controle vem primeiro.
hooks-negative:
	@sh scripts/hooks-negative.sh

# Args do gitleaks vêm de UM arquivo versionado (scripts/gitleaks-args), lido aqui, no hook e no
# negativo. Motivo: se cada um tivesse a própria lista, tirar uma flag de um deles deixaria os
# outros verdes e o gate afrouxado sem ninguém ver. O hook não pode depender do make, por isso
# o arquivo é a fonte, e não esta linha. Sem o arquivo, o parse para com erro (falha fechada).
# Flags: --redact (o segredo não vai para o log); --ignore-gitleaks-allow (sem ela, o comentário
# `gitleaks:allow` na linha cala o achado e quem commita o segredo só põe o comentário).
# `override` pelo mesmo motivo do GITLEAKS: GITLEAKS_ARGS=, MAKEFLAGS ou o ambiente não podem tirar
# --redact ou --ignore-gitleaks-allow. O conteúdo vem do arquivo, que o args-check já valida.
override GITLEAKS_ARGS := $(if $(wildcard scripts/gitleaks-args),$(shell cat scripts/gitleaks-args),$(error scripts/gitleaks-args ausente))

# Alvo do gitleaks parametrizável por linha de comando (mesmo padrão de FIXTURES_DIR e SIZE_LIMIT).
# Motivo: o negativo precisa rodar ESTA receita sobre um repo temporário; sem a variável ele teria
# de chamar o binário direto e o gate real nunca seria exercitado.
GITLEAKS_TARGET := .

# Verbose extra, vazio por padrão, sobrescrito só pelo negativo de redact (GITLEAKS_VERBOSE=--verbose).
# Motivo: sem --verbose o gitleaks não imprime o valor do segredo, então "o valor não aparece na
# saída" passa de graça mesmo sem --redact. Com --verbose o valor sairia se a flag faltasse, e a
# ausência dele vira prova. Fica fora de GITLEAKS_ARGS de propósito: o arquivo de args não muda.
GITLEAKS_VERBOSE :=

# Varre o histórico inteiro com gitleaks. A flag é persistente no root do gitleaks v8.30.1
# (cmd/root.go), vale para `git` e `--pre-commit`.
# env -u remove GITLEAKS_CONFIG e GITLEAKS_CONFIG_TOML: são allowlists que o gitleaks lê do ambiente,
# e uma delas herdada do shell calaria o segredo sem o repo mudar. Ver o hook e o negativo.
# set -f: os args vêm sem aspas; sem ele um caractere de glob seria expandido pelo shell.
# Achado 1: a linha de comando sobrescreve variável, então cada uma é validada antes da varredura.
# GITLEAKS_VERBOSE só aceita vazio ou --verbose; GITLEAKS_TARGET é uma palavra só, sem - no início
# (senão vira flag do gitleaks). $(error) para o make com a mensagem, e a receita não roda.
# Prerequisitos: gitleaks-args-check e gitleaks-config rodam antes com ou sem -j, pela declaração
# aqui, e não pela ordem de linha de comando. gitleaks-config também confere o diretório do alvo
# (não só a raiz), porque um .gitattributes com -diff no alvo esconde o segredo (achado 8).
gitleaks: gitleaks-args-check gitleaks-config
	@$(if $(filter-out --verbose,$(GITLEAKS_VERBOSE)),$(error GITLEAKS_VERBOSE aceita só vazio ou --verbose; veio: $(GITLEAKS_VERBOSE)))
	@$(if $(filter-out 1,$(words $(GITLEAKS_TARGET))),$(error GITLEAKS_TARGET tem de ser exatamente uma palavra; veio: $(GITLEAKS_TARGET)))
	@$(if $(filter -%,$(GITLEAKS_TARGET)),$(error GITLEAKS_TARGET não pode começar com -; veio: $(GITLEAKS_TARGET)))
	@sh scripts/gitleaks-config.sh "$(GITLEAKS_TARGET)"
	set -f; env -u GITLEAKS_CONFIG -u GITLEAKS_CONFIG_TOML $(GITLEAKS) git $(GITLEAKS_ARGS) $(GITLEAKS_VERBOSE) "$(GITLEAKS_TARGET)"

# Gate da allowlist de scripts/gitleaks-args: o conjunto de flags tem de ser exatamente o esperado.
# Sem ele, uma flag extra (--config, --log-opts) afrouxa hook, make e negativos juntos.
gitleaks-args-check:
	@sh scripts/gitleaks-args-check.sh

# Negativo do gate acima: arquivos ruins (vazio, --config, --log-opts, sem --redact) reprovam pelo motivo certo.
gitleaks-args-negative:
	@sh scripts/gitleaks-args-negative.sh

# Gate de bypass: sem .gitleaksignore e sem .gitleaks.toml no repo. Ver scripts/gitleaks-config.sh.
gitleaks-config:
	@sh scripts/gitleaks-config.sh

# Negativo plantado: arquivo de bypass num diretório temporário tem de reprovar o gate.
gitleaks-config-negative:
	@sh scripts/gitleaks-config-negative.sh

# Negativo do próprio gitleaks: repo temporário com segredo montado em runtime. Tem de reprovar
# com o achado (`leaks found: 1`, aws-access-token), e o caso com gitleaks:allow também tem de
# reprovar: prova que a flag --ignore-gitleaks-allow está ativa. Sem a flag, o terceiro caso passa.
# O negativo recebe o make e o diretório do repo por env: o caso do segredo passa pela receita
# `make gitleaks` (a mesma do gate), e não pelo binário direto, senão uma receita quebrada passaria.
# Só o controle sem a flag chama o binário direto, porque ele precisa de args diferentes.
gitleaks-negative:
	@GITLEAKS_MAKE='$(MAKE)' REPO_DIR='$(CURDIR)' sh scripts/gitleaks-negative.sh

# Negativo das variáveis do gitleaks (achado 1): sobrescrita por linha de comando, por MAKEFLAGS ou
# com valor inválido tem de reprovar pela mensagem, ou ser ignorada (override). Ver o script.
gitleaks-vars-negative:
	@GITLEAKS_MAKE='$(MAKE)' REPO_DIR='$(CURDIR)' sh scripts/gitleaks-vars-negative.sh

# Gate de isolamento: o go.mod principal não pode ter diretiva `tool`. Se tiver, a ferramenta
# volta para o grafo MVS do produto e as versões dela voltam a vazar. Ver o comentário de
# GOLANGCI acima. O script aceita o caminho do go.mod, e o negativo usa isso.
tools-isolated:
	@sh scripts/tools-isolated.sh

# Negativo plantado: copia o go.mod para temp, põe uma linha `tool` e roda o gate sobre a cópia.
# Tem que reprovar com a mensagem do gate. Antes, o controle: o go.mod real tem de passar.
tools-isolated-negative:
	@sh scripts/tools-isolated-negative.sh

# actionlint vive num módulo de ferramenta próprio (tools/actionlint/go.mod), pelo mesmo
# motivo do GOLANGCI acima: no grafo MVS do produto ele conflitaria com as outras ferramentas
# (golangci-lint pina gosec, que exige go.yaml.in/yaml/v4 rc.6, enquanto actionlint exige
# rc.3, e o MVS escolhe rc.6 e o actionlint não compila). Continua sendo `go tool` sem install
# global; só o arquivo de módulo muda, via `-modfile`.
ACTIONLINT := $(GO) tool -modfile=tools/actionlint/go.mod actionlint

# Lint dos workflows: actionlint valida sintaxe; o checker em Go (tools/workflow-check) exige
# pin por SHA, permissions mínimas, gatilhos da allowlist e persist-credentials. O checker lê a
# árvore YAML, então regra não depende da grafia (flow, aspas, espaço). O -C troca o cwd, por
# isso os caminhos vão absolutos. Sem arquivo, o checker reprova: não existe verde de graça.
WORKFLOW_CHECK := $(GO) -C tools/workflow-check run .
WORKFLOW_FILES := $(abspath $(wildcard .github/workflows/*.yml .github/workflows/*.yaml))

workflow-lint:
	$(ACTIONLINT)
	$(WORKFLOW_CHECK) $(WORKFLOW_FILES)

# Negativos do checker: os casos de bypass são testes table-driven no próprio módulo (um por
# bypass, mais controles positivos e o ci.yml real). Ver tools/workflow-check/main_test.go.
workflow-negative:
	$(GO) -C tools/workflow-check test -count=1 ./...

# Controle bidi cru (U+202E etc.) inverte a ordem visual do texto: o revisor lê uma coisa e
# o compilador vê outra (Trojan Source). O gate varre a árvore inteira, exceto .git e binários.
# Para citar a rune num doc ou teste, escreva o escape \u202E.
BIDI_CHECK := $(GO) -C tools/bidi-check run .

bidi-check:
	$(BIDI_CHECK) $(CURDIR)

# Negativo plantado: os testes do módulo cobrem cada rune; aqui o binário roda de ponta a ponta
# sobre um diretório temporário com U+202E num .go e tem que sair com exit 1, não 0 nem 2.
# A rune é escrita pelo printf em octal (\342\200\256 = UTF-8 de U+202E) para o Makefile não
# carregar o caractere cru, que este mesmo gate reprovaria.
bidi-negative:
	$(GO) -C tools/bidi-check test -count=1 ./...
	@d=$$(mktemp -d); trap 'rm -rf "$$d"' EXIT; \
	printf 'package x\n// a\342\200\256b\n' > "$$d/plantado.go"; \
	rc=0; $(BIDI_CHECK) "$$d" > /dev/null || rc=$$?; \
	if [ "$$rc" -ne 1 ]; then echo "bidi-negative: FALHA, plantado deu rc=$$rc, esperado 1"; exit 1; fi; \
	echo "bidi-negative: ok (plantado reprovado com rc=1)"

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
	$(GO) -C testdata/gen/signed test ./...

# Fixtures assinadas (T007). O gerador é outro módulo (testdata/gen/signed) porque o pdfsign
# não pode entrar no grafo do produto nem no do T006. Fora do ci para regenerar: a assinatura
# CMS não é determinística, então regenerar muda o sha256 e o PROVENANCE tem de ser atualizado.
SIGNED_BASE := $(FIXTURES_DIR)/basic.pdf

signed-fixtures:
	$(GO) -C testdata/gen/signed run . -base $(SIGNED_BASE) -out $(FIXTURES_DIR)

# Verificador de ByteRange sobre os dois PDFs commitados, mais o sha256 contra o PROVENANCE.
signed-check:
	$(GO) run ./internal/testutil/byterange/cmd/verify -provenance $(FIXTURES_DIR)/signed.PROVENANCE.md $(FIXTURES_DIR)/signed.pdf $(FIXTURES_DIR)/signed-v13.pdf

# Negativo plantado: troca 1 byte do trecho coberto de uma cópia. Sem -provenance, para o erro
# ser só do digest e não do sha256. Tem que reprovar com "messageDigest".
signed-negative:
	@tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
	cp $(FIXTURES_DIR)/signed.pdf "$$tmp"/ || exit 1; \
	alvo="$$tmp/signed.pdf"; \
	b=$$(od -An -tu1 -j 20 -N 1 "$$alvo" | tr -d ' '); \
	novo=$$(( (b + 1) % 256 )); \
	printf "\\$$(printf '%03o' $$novo)" | dd of="$$alvo" bs=1 seek=20 count=1 conv=notrunc 2>/dev/null; \
	out=$$($(GO) run ./internal/testutil/byterange/cmd/verify "$$alvo" 2>&1); code=$$?; \
	echo "$$out"; \
	if [ $$code -eq 0 ]; then echo "signed-negative: FALHA, verificador passou com 1 byte alterado"; exit 1; fi; \
	if ! echo "$$out" | grep -q "byterange: FALHA.*messageDigest"; then echo "signed-negative: FALHA, reprovou sem o erro de messageDigest"; exit 1; fi; \
	echo "signed-negative: ok (verificador reprovou 1 byte alterado por messageDigest)"

# A ordem em `ci` só vale com make serial (sem -j): cada alvo precisa passar antes do próximo.
# gitleaks no histórico entra no ci porque o plano manda varrer cada commit; é o gate que
# pega segredo que já foi commitado antes do hook existir.
ci: tools-isolated tools-isolated-negative vet lint lint-negative lint-negative-cli fmt-check fmt-negative test build size size-negative workflow-lint workflow-negative bidi-check bidi-negative hooks-negative gitleaks-args-check gitleaks-args-negative gitleaks-config-negative gitleaks-negative gitleaks-vars-negative gitleaks notice-check notice-negative fixtures-test fixtures-check fixtures-negative signed-check signed-negative app-check app-negative

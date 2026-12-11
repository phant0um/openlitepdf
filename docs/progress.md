# Progress — OpenLitePDF

Atualizar no fim de toda sessão (File-as-Bus). A próxima sessão começa lendo este arquivo.

## 2026-11-16 — sessão 1

- **Fase / checkpoint:** F0 fechada. F1 aberta (aguarda revisão do shield).
- **Feito:** repo local criado em `~/Dev/projetos/openlitepdf`. Arquivos: `CONTEXT.md`, `.specify/memory/constitution.md`, `docs/progress.md`, `LICENSE` (Apache-2.0). Um commit local. Sem remoto, sem push.
- **Evidência:** `git ls-files` lista os 4 arquivos. Sem código, sem gate de código nesta sessão (só documentação).
- **Bloqueio:** nenhum. Pontos `[ABERTO]` ficam para as fases indicadas em `CONTEXT.md`.
- **Próximo passo:** revisão do shield sobre a constituição (F1).
- **Lição:** nenhuma.

## 2026-11-16 — sessão 2

- **Fase / checkpoint:** F1 em revisão. Shield 1 = BLOQUEANTE (3 altas, todas de texto). Achados aplicados em `constitution.md` e `CONTEXT.md`. Aguarda shield 2.
- **Feito:** commit `docs(F1): apply shield review 1 findings`. Escopo, segurança, limites, backup, licença e verificabilidade reescritos. Isolamento do motor marcado como ADR pendente.
- **Evidência:** `git log --oneline` mostra 2 commits. Sem código.
- **Bloqueio:** ADR pendente de isolamento do motor (confirmação humana + medição no spike F3). Chave de assinatura v0.2 segue `[ABERTO]` com proposta.
- **Pendência F5:** criar `NOTICE` (OpenLitePDF, Copyright 2026 Michel Csasznik, atribuições das dependências Apache-2.0).
- **Próximo passo:** revisão do shield 2 sobre a constituição.
- **Lição:** nenhuma.

## 2026-11-16 — sessão 3

- **Fase / checkpoint:** F1 aguarda revisão do shield 2. ADR 0001 aceito.
- **Feito:** `docs/adr/0001-isolamento-motor-wasm.md` criado (isolamento do motor via WASM/wazero, aceito com revisão no spike F3). Placeholder `[ADR pendente]` trocado por referência ao ADR em `constitution.md` e `CONTEXT.md`.
- **Evidência:** sem `ADR pendente` em constitution.md e CONTEXT.md (restam só menções históricas neste arquivo). `grep -n 'adr/0001'` acha a referência nos dois arquivos. Sem código.
- **Bloqueio:** nenhum para o ADR. Chave de assinatura v0.2 segue `[ABERTO]` com proposta.
- **Próximo passo:** revisão do shield 2 sobre a constituição (F1).
- **Lição:** nenhuma.

## 2026-11-16 — sessão 4

- **Fase / checkpoint:** F1 em revisão. Shield revisão 2 = BLOQUEANTE (1 alta N1; médias N2-N5; baixas N6-N7). Achados aplicados. Aguarda shield revisão 3 (só o diff).
- **Feito:** commit `docs(F1): apply shield review 2 findings`. pdfcpu passa a rodar em subprocesso worker, com GOMEMLIMIT e kill no timeout (N1). Cache de compilação do motor em `~/Library/Caches/OpenLitePDF/wazero` (N2). Nenhum diretório montado no wazero; Documento entra por `io.ReadSeeker` (N3). Fixture de `/JS` com build WASM sem V8/XFA marcado para verificar no spike F3 (N4). Aviso de assinatura invalidada antes de gravar (N5). Backup em subdiretório por hash do caminho canônico (N6). Fixtures de arquivo > 500 MB e > 10.000 páginas (N7). ADR ganhou critérios de segurança (a)-(d). Chave de idempotência agora decidida no `plan.md` da feature de Anotação.
- **Evidência:** `git log --oneline -1` mostra o commit. Sem código.
- **Itens não medidos para F3:** pdfcpu aceita `context`? `pdfium.wasm` sem V8/XFA? binário < 40 MB com WASM embutido?
- **Bloqueio:** os três itens acima, medidos no spike F3. Chave de assinatura v0.2 segue `[ABERTO]` com proposta.
- **Próximo passo:** shield revisão 3, só sobre o diff desta sessão.
- **Lição:** nenhuma.

## 2026-11-16 — sessão 7

- **Fase / checkpoint:** F2 em revisão. Shield revisão F2 = BLOQUEANTE (B1-B3, médias e baixas). Achados aplicados. ADR 0002 aceito e emenda de `constitution.md` §6 aplicados. Aguarda shield revisão F2-2.
- **Feito:** commit `docs(constitution): amend §6 headless verification mode (ADR 0002)` (4bb43bf): §6 aponta o modo headless; ADR 0002 criado. Commit `docs(F2): apply shield review of spec 001` com spec, research, ADR 0001 e progress. Spec: AC1.1 usa `render` em stdout (sem `--out`); AC2.4, AC4.9 a AC4.13, AC6.6 a AC6.11 e AC7.3 novos; ASSUMPTIONS 11 a 16 novas (open).
- **Evidência:** a checagem por grep do DONE_WHEN não rodou nesta sessão: o hook de leitura em massa bloqueou o comando. Contagem por soma dos ACs listados: 32 + 13 novos = 45 (o DONE_WHEN pede 46). Não criei AC extra. `| open` esperado 16 (10 + 6 novas). Conferir na próxima sessão com grep.
- **Bloqueio:** divergência de contagem de AC (45 vs 46) a decidir pelo Nexus. ADR 0001 ainda cita "abrir ADR 0002 com o plano B" (linhas de critério de revisão): número 0002 já ocupado pelo modo headless. Corrigir com ADR 0003 ou renomear o texto. Chave de assinatura v0.2 segue `[ABERTO]`.
- **Próximo passo:** shield revisão F2-2 sobre o diff destes dois commits.
- **Lição:** nenhuma.

## 2026-11-16 — sessão 5

- **Fase / checkpoint:** shield revisão 3 = PASS COM RESSALVAS. **F1 fechada 2026-11-16.** Próxima fase: F2 (spec + pesquisa).
- **Feito:** ressalvas X1, X2, X3, (a), (b) e (c) aplicadas. Commit `docs(F1): apply shield review 3 caveats, close F1`. Constituição: escopo da v0.1 reescrito; worker pdfcpu com kill por RSS acima de 1 GB e rename feito pelo pai. ADR 0001: critério (e) `io.ReadSeeker` no WASM; binário < 40 MB movido para metas; plano de reprovação com ADR 0002 e bloqueio de F4. CONTEXT: backup em subdiretório por hash do caminho canônico; worker com kill por RSS.
- **Evidência:** greps de DONE_WHEN por arquivo. Sem código.
- **Bloqueio:** nenhum para F2. Pendências medidas no spike F3: GOMEMLIMIT e kill por RSS do worker; `io.ReadSeeker` no WASM; V8/XFA no `pdfium.wasm`; binário < 40 MB. Chave de assinatura v0.2 segue `[ABERTO]`.
- **Pendência F5:** criar `NOTICE` (OpenLitePDF, Copyright 2026 Michel Csasznik, atribuições das dependências Apache-2.0).
- **Próximo passo:** F2, spec + pesquisa.
- **Lição:** nenhuma.

## 2026-11-16 — sessão 6

- **Fase / checkpoint:** F2 aberta. Spec 001 e research 001 escritos. Aguarda shield.
- **Feito:** `.specify/specs/001-v01-leitor-anotador/spec.md` e `research.md` criados. Spec segue o molde `projeto-novo/spec.md`. Sem código.
- **Evidência:** `grep -cE '^- AC[0-9]+\.[0-9]+'` = 32 (esperado 34, divergência não resolvida: nenhum AC inventado). `grep -c '| open'` = 10. Hits de `<` = 3, todos em AC4.1 e AC4.4 (argumentos e caminho de exemplo, não placeholder). `git status --porcelain` vazio antes da escrita.
- **Bloqueio:** divergência de contagem de AC (32 vs 34) a decidir pelo Nexus antes do shield.
- **Próximo passo:** shield revisa spec 001 e research 001 antes de F3 (spike).
- **Lição:** nenhuma.

## 2026-11-16 — sessão 8

- **Fase / checkpoint:** F2 em revisão. Shield revisão F2-2 = PASS COM RESSALVAS (A1-A3 altas, M1-M4 médias, baixas). Achados aplicados, exceto aprovação humana do ADR 0002 (pendente). Aguarda shield F2-3.
- **Feito:** commit `docs(F2): apply shield review 2 of spec 001`. ADR 0001 aponta ADR 0003 para o plano B (número 0002 já ocupado). ADR 0002 ganhou seção "Emenda da constitution" (aprovação PENDENTE). Spec: AC3.2, AC4.4, AC4.6, AC4.10, AC4.11, AC6.2, AC6.8, AC6.10, AC7.3 revisados; AC7.4 novo.
- **Evidência:** DONE_WHEN rodado após o commit (saída no report do forge).
- **Bloqueio:** aprovação humana do ADR 0002 (PENDENTE). Chave de assinatura v0.2 segue `[ABERTO]`.
- **Próximo passo:** shield revisão F2-3.
- **Lição:** nenhuma.

## 2026-11-16 — sessão 9

- **Fase / checkpoint:** shield F2-3 = PASS COM RESSALVAS (N1-N3 médias, B1-B3 baixas). Ressalvas aplicadas. **F2 fecha quando ADR 0002 for aprovado.**
- **Feito:** commit `docs(F2): apply shield review 3 caveats`. ADR 0002 com status Proposto e aprovação humana PENDENTE. Spec: AC4.6 reescrito (`--rewrite` sem `--force` → exit 1; com `--force` → backup e aviso), AC6.2 com item (d) próprio, AC6.8 com negativo plantado de `/etc/hosts`, gancho/teto `integration` em AC4.11 e AC6.10, AC7.5 novo (snapshot de diretório com HOME e CWD temporários).
- **Evidência:** DONE_WHEN rodado após o commit (saída no report do forge).
- **Bloqueio:** aprovação humana do ADR 0002 (PENDENTE). F3 não inicia sem ela. Chave de assinatura v0.2 segue `[ABERTO]`.
- **Próximo passo:** aprovação humana do ADR 0002; depois F3 (spike).
- **Lição:** nenhuma.

## 2026-11-17 — sessão 10

- **Fase / checkpoint:** ADR 0002 aprovado por Michel em 2026-11-17. **F2 fechada.** F3 aberta (spike do motor go-pdfium WASM).
- **Feito:** ADR 0002 com status Aceito e aprovação humana registrada. Spec 001 com `status: clarify`.
- **Evidência:** `git status` mostra os três arquivos alterados (ADR 0002, spec 001, progress). Sem código.
- **Bloqueio:** nenhum para F3. Chave de assinatura v0.2 segue `[ABERTO]`.
- **Próximo passo:** F3, spike do motor (medições A1-A6, A11, A15, A16).
- **Lição:** nenhuma.

## 2026-11-17 — sessão 11

- **Fase / checkpoint:** F3, plano B medido (cgo multi-threaded, go-pdfium v1.21.4). Nenhuma das duas abordagens atinge RSS < 150 MB no PDF real pág. 1.
- **Feito:** `.gitignore` na raiz (ignora `_pdfium/`, `_bin/`, `_data/` do spike cgo). Seção "Plano B (cgo multi-threaded)" em `docs/spike/f3-engine.md`. Código do spike `spike/engine-cgo/` commitado (go.mod, go.sum, main.go).
- **Evidência:** `git status --porcelain` vazio após o commit; `git ls-files | grep -c _pdfium` = 0.
- **Bloqueio:** decisão humana WASM × cgo e da meta de RSS. Ressalva: RSS do cgo é lido ao fim do `run`, não é pico. `bench` quebrado no cgo (log no stdout).
- **Próximo passo:** Michel decide WASM × cgo e a meta de RSS. Sem push.
- **Lição:** nenhuma.

## 2026-11-17 — sessão 12

- **Fase / checkpoint:** F3 fechada 2026-11-17. ADR 0003 e 0004 aceitos por Michel. Spec 001 com `status: plan`.
- **Feito:** `docs/adr/0003-ui-gio-ponte-objc.md` (UI em Gio com ponte Objective-C). `docs/adr/0004-motor-wasm-meta-rss.md` (manter WASM; nova meta de RSS). Constitution §3, §6 e §7 emendadas. Spec 001 com achados do spike: ACs 1.3, 1.4, 4.14 (novo), 6.2, 6.8, 7.3 e 8.1; ASSUMPTIONS com estado do spike.
- **Pendências humanas:** teste manual dos protótipos de UI; A10 (Preview.app não incremental).
- **Bloqueio:** nenhum.
- **Próximo passo:** F4 (`plan.md`, `data-model.md`, `tasks.md`).
- **Lição:** nenhuma.

## 2026-11-17 — sessão 13

- **Fase / checkpoint:** F4 escrita, aguarda revisão shield.
- **Feito:** `plan.md`, `data-model.md` e `tasks.md` em `.specify/specs/001-v01-leitor-anotador/`. Spec 001 com AC4.15 (idempotência em `/NM`) e US9 (AC9.1 a AC9.6). Decisão de idempotência registrada na spec.
- **Evidência:** 55 AC na spec; cobertura AC → task sem faltantes; 43 tasks em `tasks.md`.
- **Pendências humanas:** empacotamento [ABERTO]; A10 (Preview.app não incremental); teste manual dos protótipos de UI.
- **Bloqueio:** nenhum.
- **Próximo passo:** revisão shield da F4, depois F5.
- **Lição:** nenhuma.

## 2026-11-17 — sessão 14

- **Fase / checkpoint:** F4 emendada após shield BLOQUEANTE (15 achados aceitos). ADR 0005 e 0006 aceitos por Michel.
- **Feito:** `docs/adr/0005-idempotencia-anotacao.md` (chave pelos campos; `/NM` não confiável) e `docs/adr/0006-confinamento-worker-producao.md` (worker sob `sandbox-exec`). Empacotamento `.app` ad-hoc sem DMG. Spec 001 com 60 AC; `plan.md`, `data-model.md` e `tasks.md` emendados; 54 tasks.
- **Pendências humanas:** T008 (`annots-preview.pdf` + A10); revisão humana dos goldens (T027); teste manual dos protótipos de UI.
- **Bloqueio:** nenhum.
- **Próximo passo:** shield revisa o diff; depois F5.
- **Lição:** nenhuma.

## 2026-11-17 — sessão 15

- **Fase / checkpoint:** F4 fechada 2026-11-17. Shield PASS COM RESSALVAS; N1–N8 aplicados; emendas 1 de ADR 0005 e ADR 0006 aprovadas por Michel.
- **Feito:** ADR 0005 Emenda 1 (visibilidade ampliada, duplicata campo a campo). ADR 0006 Emenda 1 (escrita por caminho negada, exec e fork negados, risco aceito em `/private/var/folders`). Spec 001 com AC4.9, AC4.15, AC4.16, AC6.8 e AC9.4 emendados. `data-model.md`, `plan.md` e `tasks.md` alinhados; 54 tasks, T005 sem [P].
- **Evidência:** greps de DONE_WHEN rodados antes do commit (saída no report do forge). 60 AC na spec; 54 tasks; cobertura AC → task sem faltantes.
- **Bloqueio:** pendências humanas: T008 (`annots-preview.pdf` + A10), revisão de goldens T027, teste manual dos protótipos de UI.
- **Próximo passo:** F5 (T001–T009).
- **Lição:** nenhuma.

## 2026-11-17 — sessão 16

- **Fase / checkpoint:** F5 pacote 1 feito (correções pós-F4, T001, T002, T003, T009).
- **Feito:** `go.mod` com módulo `openlitepdf`, go 1.26.0; ferramentas por diretiva `tool`: golangci-lint v2.15.0, go-licenses v1.6.0. Makefile com alvos test, vet, lint, build, integration, perf, size, app e ci, mais lint-negative e size-negative. Depguard no domínio. CLI com `--version`.
- **Evidência:** `make ci` exit 0; lint-negative e size-negative reprovam o negativo plantado; binário 2.492.770 bytes.
- **Desvios:** go directive 1.26.0 (exigido pelo go tool); x/text v0.43.0 e x/crypto v0.58.0 vieram como transitivas dos tools; fix de errcheck em commit separado do T001.
- **Pendências humanas:** T008; revisão dos goldens (T027); teste manual dos protótipos.
- **Bloqueio:** nenhum.
- **Próximo passo:** nova sessão para F5 pacote 2 (T004 hook git + CI; T005 NOTICE) e pacote 3 (T006, T007).
- **Lição:** pacote com 4 tasks + correções estoura 22 turnos; usar no máximo 2 tasks por pacote.

## 2026-11-17 — sessão 17

- **Fase / checkpoint:** F5 Fase 1 com T001–T007 e T009 feitas; T008 é humano. Shield 3 = PASS COM RESSALVAS (achados abertos abaixo). Checkpoint "CI verde num commit vazio" não provado: sem push.
- **Feito:** T004: hook nativo `.githooks/pre-commit` via `core.hooksPath`; CI com `permissions: contents: read`, actions por SHA e `persist-credentials: false`. T005: NOTICE por go-licenses, componentes do `pdfium.wasm` com `[verificar]` e NOTICE do wazero. T006: gerador stdlib em `testdata/gen`, 12 fixtures comparadas byte a byte. T007: pdfsign v0.9.0 (BSD-2-Clause) em `testdata/gen/signed`, chave em memória, PROVENANCE com sha256, verificador de ByteRange em `internal/testutil/byterange`. Ferramentas em `tools/<nome>/go.mod` (ADR 0007 Proposto). Checker de workflow em Go com parser YAML. Args do gitleaks em fonte única `scripts/gitleaks-args`.
- **Evidência:** `make ci` exit 0 em 1a12d95, com 9 negativos `ok` e testes do checker, do byterange e do gerador verdes. Mutações relatadas pelo forge. Nexus conferiu `permissions: write-all` reprovado e `go version -m` sem deps de ferramenta.
- **Desvios:** x/text adiado para T011 (decisão de Michel). pdfsign v0.9.0, porque a v1.0.0 exige go 1.27. Fixtures extras: `basic`, `outline`, `js-action`.
- **Pendências humanas:** aceitar ADR 0007. Decidir AC4.6: `signed-v13.pdf` tem cabeçalho `%PDF-1.3`, mas o catálogo tem `/Version /1.5`. T008. Goldens T027. Protótipos de UI.
- **Achados abertos do shield:** `scripts/gitleaks-args` sem allowlist de flags, e `GITLEAKS_CONFIG` entrando via `$GITHUB_ENV` (médio). Negativo do gitleaks não passa pela receita do `make gitleaks` (médio). `--redact` sem teste. `persist-credentials` com caixa diferente [hyp]. Itens 7 e 8 da revisão 2: `go mod verify` dos tools num runner limpo; diretiva go 1.26.0 × 1.26.4.
- **Bloqueio:** o hook `deny-bulk-context` do vault barra comandos em repo externo (`git add` de diretório, `git diff | head`, heredoc). Michel stageou à mão duas vezes.
- **Próximo passo:** decidir a rodada 3 do shield; depois Fase 2.
- **Lição:** forge haiku@low bate 30 turnos com 2 tasks; usar 1 task por forge.

## 2026-11-17 — sessão 17 (rodada 3)

- **Feito:** commit 642ecbc. Allowlist exata de flags em `scripts/gitleaks-args`. `env -u GITLEAKS_CONFIG -u GITLEAKS_CONFIG_TOML` no hook e na receita. Negativo passa pela receita do `make gitleaks` (`GITLEAKS_TARGET`). Teste de `--redact` com `GITLEAKS_VERBOSE=--verbose`.
- **Evidência:** `make ci` exit 0. Mutações feitas pelo Nexus e revertidas: receita sem `GITLEAKS_ARGS` → rc=2; receita sem `--redact` → rc=2 (antes do verbose, rc=0: teste vácuo); hook sem `env -u` → rc=1.
- **Shield 4:** PASS COM RESSALVAS. Achado 8 **confirmado pelo Nexus, severidade alta**: `.gitattributes` com `*.txt -diff` esconde o segredo do gitleaks (`no leaks found`, rc=0; controle sem o arquivo dá `leaks found: 1`, rc=2). O mesmo vale para o hook (`git diff --staged` sem `--text`) [hyp]. Achado 1 (média): variáveis do make (`GITLEAKS_VERBOSE`, `GITLEAKS_TARGET`, `GITLEAKS_ARGS`) sobrescritas pela linha de comando ou por MAKEFLAGS [hyp] injetam flags. Baixos: `-u GITLEAKS_CONFIG_TOML` sem teste; negativos de tokenização (`--redact=0`, duplicata, CRLF); `--redact` do hook sem teste; `liberal.toml` sem `useDefault`; `set -f` em gitleaks-negative.sh.
- **Próximo passo:** rodada 4 (achados 8 e 1) antes da Fase 2.

## 2026-11-17 — sessão 17 (rodada 4)

- **Feito:** commit fd3804a. `gitleaks-config.sh` reprova `.gitattributes` e `.git/info/attributes` com atributo que muda o diff, no diretório do alvo; o hook chama o mesmo gate (achado 8). `override` em `GITLEAKS` e `GITLEAKS_ARGS`; `GITLEAKS_VERBOSE` e `GITLEAKS_TARGET` validados; gates como pré-requisitos da receita (achado 1). `set -f` no negativo; negativos de `--redact=0`, duplicata, CRLF e aspas.
- **Evidência:** `make ci` exit 0. Mutações do Nexus, revertidas: regra de atributo desligada → gitleaks-config-negative rc=2; receita sem o gate do alvo → gitleaks-negative rc=2; `GITLEAKS_ARGS` sem override → gitleaks-vars-negative rc=2; hook sem o gate → hooks-negative rc=2.
- **Limites conhecidos:** `core.attributesFile` global não é lido; `filter=` não é checado; o hook confere o `.gitattributes` da árvore de trabalho, não o do índice. Sem revisão do shield sobre a rodada 4.
- **Pendências humanas:** aceitar ADR 0007; decidir AC4.6 (`/Version /1.5` no catálogo de `signed-v13.pdf`); T008; goldens T027; protótipos de UI.
- **Ainda abertos:** checker de workflow com caixa diferente em `persist-credentials` e nas chaves [hyp]; `go mod verify` dos tools num runner limpo; diretiva go 1.26.0 × 1.26.4; `-u GITLEAKS_CONFIG_TOML` sem teste; `--redact` do hook sem teste.
- **Próximo passo:** Fase 2 (núcleo puro), depois das decisões humanas acima.

## 2026-11-18 — sessão 18 (revisão de escopo)

- **Feito:** roadmap revisto a partir de uma análise externa (Perplexity), cruzada com spec e tasks. Michel aprovou a recomendação.
  - v0.1 ganha Posição de leitura e voltar/avançar após salto (AC9.7; T019a, T058). O estado é só da UI, em `state.json`; emenda da constitution §1 e §5. A CLI não lê nem grava o estado, então o AC7.5 não muda.
  - AC9.4 e T016: trecho e comentário em campos distintos; trecho ausente mostra "Trecho indisponível".
  - T092: o verify-report compara com o Foxit nos mesmos PDFs.
  - v0.2 reduzida a citação Markdown, export de Anotações para `.md` e render progressivo. Cortados: edição de texto e Export TXT/DOCX/XLSX/PPTX. Formulário e extrair páginas ficam condicionais; IA, OCR e assinatura, sem promessa.
  - Linguagens: Go, mais Objective-C na ponte. Sem TS/Bun. Swift só como plano B da UI inteira.
  - CONTEXT.md: drift corrigido (RSS, Gio, motor WASM) e seção "Decisões vigentes". ADR 0001 e 0002 não foram editados: ADR aceito é imutável (regra do ADR 0006).
- **Referências sem código:** Sioyek e PDF Arranger são GPL, servem só como referência de experiência. PDF++ inspira a citação, sem API do Obsidian.
- **Próximo passo:** o mesmo da sessão 17 (decisões humanas, depois Fase 2).

## 2026-11-29 — sessão 19

- **Feito:** T010 (commit d40b8d4, forge haiku@low). Tipos de Anotação, `ParseQuads`, `ValidateText` e `Annotation.Validate` com erros sentinela. 52 testes. Mutação do Nexus, revertida: `Rect.Contains` exclusivo na borda → suíte reprova (rc=1).
- **Escopo:** Michel incluiu copiar Seleção (AC9.8) e imprimir (AC8.7) na v0.1. Tasks T028 (texto sob quads e render de impressão no motor), T059 (Cmd+C) e T060 (Cmd+P). Constitution §6 e CONTEXT atualizadas.
- **ADR 0008 (Proposto):** impressão por raster do PDFium em WASM a 300 dpi; PDFKit, `lpr` e Preview rejeitados porque põem outro parser sobre o PDF hostil (ADR 0001).
- **Feito:** T013 (commit 05ba6d6). Limites em `limits.go` e catálogo de erros com causa, próximo passo e exit code em `errors.go`; negativo plantado do AC9.5. Unidades: arquivo e memória em binário (500 MiB, 1 GiB), pixels em decimal (64 MP = 64.000.000), decisão do Nexus porque a spec só diz "MB". Mutações do Nexus, revertidas: entrada do catálogo removida → rc=1; checagem de Next desligada → rc=1.
- **Feito:** T012 (commit 3b9fcdb). `URIAllowed` por allowlist, `DecideAction` (OpenAction e `/AA` nunca acionam) e `DisplayURL` com escape de Cf/bidi e host em punycode feito à mão (RFC 3492), sem `net/url` (depguard) nem dependência nova. Limite: só minúsculas, sem UTS #46 completo. Mutações: OpenAction aciona → rc=1; esquema case-sensitive → rc=1; host pelo primeiro `@` → **sobreviveu** (rc=0). O Nexus adicionou o caso com dois `@`; a mutação passou a reprovar (rc=1).
- **Achados baixos abertos:** mensagens do catálogo repetem números das constantes sem teste de drift; overflow do punycode sem caso exercitado; host do `mailto` com dois `@` sem caso.
- **Feito:** T017 (commits 6e3b7fc e a276a9c). `Sanitize` em modo linha única e multilinha. O Nexus corrigiu dois pontos da forge: uma sequência de quebras gerava vários espaços, e havia um U+202E cru num comentário de `sanitize.go` e no exemplo do AC8.5 da spec. Mutação sem a fusão de separadores → rc=1.
- **Feito:** T015 (commit 5909923). Mapa de teclas com 25 ações, aliases e escopo de foco; `ErrKeymap` no catálogo. A ordem em `Key.String` é Cmd, Ctrl, Alt, Shift (convenção de menu do macOS). Mutação: escopo de foco ignorado → rc=1.
- **Feito:** gate `make bidi-check` + `bidi-negative` (tools/bidi-check, só stdlib), no `make ci`. Ele varre a árvore inteira, exceto `.git` e binários (NUL nos primeiros 8 KiB, `.pdf`, `.png`, `.wasm`). O negativo planta U+202E num diretório temporário e exige exit 1. Mutação: faixa 202A–202E fora da lista → bidi-negative reprova. `make ci` exit 0.
- **Lições:**
  - O `grep -P` da primeira varredura deu verde falso por causa do locale; só um script com caso plantado é confiável.
  - Parâmetro das ferramentas Write e Edit decodifica `\uXXXX` em rune crua: três arquivos do próprio gate saíram com bidi cru, e o gate os pegou.
  - Reverter mutação com `git checkout --` apagou uma correção ainda não commitada. Agora a reversão usa backup.
- **Pendências humanas:** aceitar ADR 0007 e ADR 0008; decidir AC4.6; T008.
- **Feito:** T019 (commit 2cb7a46). Cache LRU genérico com orçamento de 256 MiB, mutex e `OnEvict` chamado fora do lock (só em despejo por capacidade). `-race` limpo. Mutação: teto do orçamento afrouxado em 60 → rc=1.
- **Feito:** T019a (commit ac1cc74). `NavStack` com teto de 100 e `Position.Valid` (zoom de 0,1 a 8, decidido agora); `internal/readstate` com `state.json` 0600 em diretório 0700, chave sha256, escrita atômica, teto de 1.000 entradas, estado corrompido descartado. Gate novo `lint-negative-cli`: depguard `cli-sem-estado` proíbe `internal/cli` de importar readstate. Mutações: regra apontando para outro pacote → rc=2; despejo desligado → rc=1. O Nexus reescreveu o teste de despejo (seed direto no JSON e um só Put), que levava 15 s por causa de 1.001 fsyncs; agora 1,8 s com `-race`.
- **Feito:** T011 (commit 59f7be7). `Centi` arredonda half-away-from-zero sobre a representação decimal mais curta do float, então 1.005 vira 101 (com `math.Round` daria 100). `Canonical` e `DedupKey` (32 hex); `SameFields` compara campo a campo com tolerância de 1 centésimo; texto em NFC com `golang.org/x/text` v0.43.0 como require direto, e NOTICE regenerado. Nove vetores golden em `testdata/golden/keys.json`; o canonical foi escrito à mão e as chaves calculadas com `shasum`, fora do Go. A função é `DedupKey`, não `Key`, porque `type Key` do keymap já usa o nome. O campo golden se chama `digest`: com `"key": "<hex>"`, a regra generic-api-key do gitleaks via 8 segredos e reprovava o commit. Mutações: fronteira `>=` virando `>`, tolerância 0 e NFC desligado → todas rc=1.
- **Feito:** T014 (commits 947044b e c2e4bde, o segundo corrige o SA4000 do staticcheck no teste). `EditStack`: Push apaga o ramo de refazer; `Saved` zera a pilha; teto de 1.000 com `ErrEditStackFull` no catálogo.
- **Feito:** T016 (commit 5296144). `SortPanel` estável (página, topo desc, x esquerdo, chave, índice em `/Annots`); `PanelExcerpt` com 80 runes, incluindo a reticência; trecho vazio vira "Trecho indisponível" e nunca o comentário.
- **Feito:** T018 (commit ba6dc60). Catálogo `UITexts` só com rótulos que a spec cita; `validateUITexts` reprova botão OK/Sim/Não/Yes/No (sem caixa, com trim), ID duplicado e texto vazio.
- **Mutações do Nexus (T014/T016/T018), revertidas:** Push sem apagar o redo, topo ascendente, corte sem a reticência, "OK" fora da lista e trim desligado → todas rc=1.
- **Fase 2 concluída.**
- **Feito:** T020 (commit 4c6a7d7). Interface `Engine` sem tipos do go-pdfium, e fake configurável em `internal/engine/fake`. O plano foi estendido com `PageInfo` (MediaBox e rotação), que a ordenação do painel exige. `AnnotInfo.Visible` segue o ADR 0005 Emenda 1: flags Invisible/Hidden/NoView, `/OC`, `CA < 0,1` e Rect de área zero. O caso "/AP ausente" fica para T037. `Annotations` acima de 10.000 corta a lista e devolve o aviso `ErrAnnotsTruncated` (AC6.12). `RenderOptions.Print` só registra a intenção até o ADR 0008 ser aceito. Mutações: `/OC` ignorado, NoView fora da máscara e `CheckRenderSize` desligado no fake → todas rc=1.
- **Feito:** T021 (commit 98a2b83). `internal/cache`:
  - `Ensure` cria com 0700 só os diretórios que ainda não existiam; pasta pré-existente insegura é recusada, não consertada.
  - Recusa symlink, permissão diferente de 0700, setuid/setgid/sticky e dono diferente do uid.
  - O seam `lstat` só existe sob a tag `integration`.
  - `Reset` só apaga caminho terminado em `OpenLitePDF/wazero`.
  - `WithRecovery` recompila uma única vez depois do reset (spike A15: o wazero não se recupera sozinho).
  Mutações: perm, guarda do Reset, sem segunda tentativa e uid (com tag) → todas rc=1. A primeira mutação da guarda deu falso "sobreviveu" por precedência (`false && A || B`); refeita com a condição inteira.
- **Achado baixo:** `Ensure` valida só `wazero`, não o pai `OpenLitePDF`. Risco baixo, porque `~/Library/Caches` é do usuário.
- **Feito:** T022 (commit b17bfd0). Adapter `internal/engine/pdfium` para go-pdfium v1.21.4 em wazero v1.12.0, com uma instância só.
  - FSConfig vazio e não-nil.
  - `CheckFileSize` antes de ler, depois `LimitReader` em `ReadCapBytes` como segunda trava.
  - Bytes do PDF ficam em memória (`OpenDocument{File}`), o que cobre o AC4.14.
  - `WithMemoryLimitPages` e `WithCloseOnContextDone`; a instância é recarregada quando o ctx dela morre.
  - Cache via `cache.WithRecovery`.
  - Render, busca, anotações, links, outline e seleção devolvem `ErrNotImplemented` até T023-T028.
  - Entram também as indiretas uuid, go-commons-pool e x/sys; NOTICE regenerado.
  - O teste de isolamento usa o caminho absoluto de `basic.pdf`, não `/etc/hosts`: com FS montado, `/etc/hosts` falha por formato e daria um falso "isolado".
- **Correções do Nexus:** `PageInfo` passou a ser 1-based com `domain.ErrPageRange`, como o contrato e o fake; antes era 0-based com erro genérico. `go mod tidy` tirou o `// indirect` das deps diretas. Teste sem tag da config de produção: os testes de integração só exercitavam `config_integration.go`. Mutações: FSConfig nil em produção, FSConfig nil na integração, sem LimitReader e sem teto de memória → todas reprovam.
- **Achados abertos:**
  - O teste de teto do AC6.10 reprova já no `New` (o módulo não compila abaixo de cerca de 289 páginas WASM), não num render abaixo de 64 MP. O AC6.10 de verdade precisa do render: fica para T023, com um teto entre o piso de compilação e o consumo do render.
  - O ctx da instância é o do `New`. Para o timeout de 5 s por página (AC6.5), T023 precisa de um ctx por render, o que provavelmente exige recriar a instância por cancelamento.
  - `WithRecovery` apaga o cache em qualquer falha de compilação, inclusive por teto. Em produção o teto é 16.384 páginas e a falha não ocorre.
  - Binário da CLI continua em 2,49 MB porque ainda não importa o adapter.
- **Feito:** T023 (commits 5523cd0 e e5ffc89). `RenderPage` por pixels:
  - Tamanho = ceil(MediaBox × Scale), com w e h trocados em 90 e 270 graus; Scale NaN, Inf ou ≤ 0 → `ErrRenderSize`.
  - `CheckRenderSize` antes do motor; flags ANNOT e PRINTING.
  - O resultado é copiado para um `*image.RGBA` próprio antes do `Cleanup`.
  - Prazo por página: `WithTimeout` + `context.AfterFunc(rctx, instCancel)`. Estouro → `ErrRenderTimeout`, e a chamada seguinte recria a instância. O timeout é injetável só sob `integration`, e `config_default_test` trava o valor de produção.
  Medidas: AC6.5 com 1 ms a Scale 8 (4760×6736) → timeout; com prazo normal, 42 ms. AC6.10 real com teto de 512 páginas (32 MiB) e render de 39,3 MP → erro sem panic; sem teto, passa.
- **Correção do Nexus (e5ffc89):** a forge amarrava a vida da instância ao ctx de quem chamava `New` ou `ensure`. Na UI, cada ação com ctx curto mataria a instância e o render seguinte recriaria o runtime, padrão que o A16 mediu pior. Agora a instância vive até `Close` ou até um prazo de página estourar, e `PageCount` chama `ensure`. Teste de regressão novo. Mutações: amarração de volta → reprova; sem AfterFunc no prazo → reprova.
- **Achados abertos:**
  - A ordem de canais RGBA não foi verificada por pixel colorido. O go-pdfium liga REVERSE_BYTE_ORDER para `*image.RGBA`, e o teste só prova fundo branco.
  - O teste de flag de anotação mede uma diferença de 7 pixels em `hidden-dup-oc.pdf`. Os outros fixtures com anotação não mudam nenhum pixel.
- **Feito:** T024 (commits 4469788 e 5b5159d, em duas rodadas da forge para caber no limite de turnos).
  - `Outline`: teto de 10.000 itens, profundidade 64 e conjunto de handles visitados; teto atingido → `ErrOutlineTruncated`. Usa a ação GoTo quando o bookmark não tem /Dest.
  - `Links`: o tipo do PDFium vira `domain.ActionKind`, com teto e `ErrLinksTruncated`.
  - `Annotations`: subtipo, Rect, quads na ordem do arquivo, Contents, NM, Flags, CA (ausente = 1; NaN ou fora de [0,1] = 0) e HasOC; teto de 10.000 com `ErrAnnotsTruncated` (PDF de 10.001 `/Square` gerado no teste, 346 ms).
  - Tudo sob prazo por chamada, que estourado devolve `ErrWorkerTimeout`. Nenhum form fill, nenhuma ação executada.
  Mutações: Launch virando URI, visitados desligado, truncamento sem aviso, ordem do quad trocada, teto +1 e `/OC` ignorado → todas reprovam.
- **Limites registrados:**
  - O PDFium junta JavaScript, Named, SubmitForm e ImportData como "unsupported", e eles viram `ActionUnknown`. A allowlist se sustenta, mas `info --links` não distingue esses tipos.
  - O go-pdfium lê `FPDF_GetPageAAction` sem executar, mas não tem leitura de `/OpenAction`. Para listar as ações de documento do AC6.6 será preciso outra fonte (pdfcpu, já previsto para gravação), a decidir na task da CLI `info`.
  - `hidden-dup-ap.pdf` sai `Visible() = true` porque falta o campo "/AP sem conteúdo desenhável" (T037). O teste trava o estado atual e documenta a lacuna.
  - `hostile-circular.pdf` não tem outline; o ciclo do sumário só é coberto pelo teste puro do `walkGuard`.
- **Feito:** T025 (commit 3a79954). `Search`:
  - Consulta válida tem até 256 runes e passa por `Sanitize`; fora disso → `ErrSearchQuery` (exit de uso). Busca sem diferenciar maiúsculas (flags 0); teto de 10.000 ocorrências com `ErrSearchTruncated`. O fake também passou a ignorar maiúsculas.
  - Golden `testdata/golden/search.json` derivado das bboxes de glifo do AFM da Helvetica, com tolerância de 0,05 pt. O `FPDFText_GetRect` usa a bbox do glifo, não o descendente da fonte; a primeira derivação, pelo descendente, estava errada.
- **Feito:** T026 (commit f77caf4). Prova de que o motor não executa JavaScript (AC6.2):
  - (a) Exports e bytes do `pdfium.wasm` sem `FXJS_`, `CJS_`, `v8::` nem `CXFA_`. O binário não tem custom section `name` (499 exports, 0 nomes), então a checagem por nome sozinha era vazia; a varredura de bytes vê strings de RTTI e de log do código interno.
  - **Correção do spike:** a linha 2 dizia "só `FPDF_GetXFAPacket*`", mas o binário também exporta `FPDF_LoadXFA`. Decisão humana: exceção com prova. `TestLoadXFAEhStub` abre um documento com pacote XFA real (contagem ≥ 1, senão a prova seria cega) e exige que `FPDF_LoadXFA` devolva false.
  - (b) O go-pdfium não expõe `IPDF_JSPLATFORM`; o harness registra todos os callbacks `FFI_*` contando. `js-action.pdf` renderizado → contador 0.
  - (c) Negativo: clique em widget de campo de texto dispara `FFI_SetTextFieldFocus`, o que prova que o harness enxerga chamadas.
  Mutações: exceção de `LoadXFA` removida, token que existe no binário (`FPDF_`), documento sem `/XFA` e varredura desligada → todas reprovam.
- **Pendente do AC6.2:** (d) `render` com exit 0 e nenhum processo filho além do worker fica para a task da CLI `render`.
- **Feito (parcial):** T027 (commit 9544880).
  - `testdata/golden/basic-p1.png` (144 dpi, 1190×1684), revisado e aprovado pelo humano.
  - `testdata/golden/pdfium-wasm.sha256` fixa o binário. O teste de render e o de busca reprovam se o wasm mudar.
  - `diffRGBA` aceita diferença ≤ 2 por canal em até 0,1% dos pixels.
  Mutações: render da página 2 (3.129 pixels, 0,156%), limite em 1%, pin trocado e Scale 2,001 → todas reprovam.
- **Achados abertos:**
  - A página 2 diverge só 0,156% da página 1, pouco acima do limite de 0,1%. O golden tem pouca folga contra páginas de texto curto parecidas.
  - O `basic.pdf` é preto no branco, então a ordem de canais RGBA continua sem verificação.
- **Bloqueio:** o golden de anotações (AC5.2), com o negativo "render sem `FPDF_ANNOT` reprova", depende do `annots-preview.pdf` (T008, humano).
- **Feito:** T028 (commit 55a85de).
  - `SelectionText` chama `FPDFText_GetBoundedText` na caixa envolvente de cada quad. Cada quad vira uma linha, e as linhas se juntam com "\n". Cada linha passa por `Sanitize` multilinha, e o espaço e o tab do fim da linha saem.
  - O espaço final sai porque o PDFium devolve "termo-conhecido " para o retângulo exato do golden: o glifo do espaço seguinte começa na borda do quad. A correção do Nexus tira esse espaço em `joinLines` e mantém o recuo do início da linha.
  - Impressão: `PrintDPI = 300`. Com `Print`, o tamanho passa por `FitPixels`, que reduz em vez de recusar, e as flags são sempre ANNOT|PRINTING. basic p1 sai em 2480×3509. `hostile-giant-page.pdf` sai em 8000×8000 (64 MP exatos); a mesma página sem `Print` continua `ErrPageTooLarge`.
  - `ErrNotImplemented` foi removido, porque nenhum método o devolve mais.
  Mutações: flag ANNOT fora da impressão, impressão sem redução, sem `Sanitize`, sem o corte do espaço final, caixa por ponto fixo e junção com espaço → todas reprovam.
- **Checkpoint da Fase 3:** os AC do motor estão verdes sob `integration`, exceto o golden de anotações (T027, bloqueado por T008).
- **Feito:** T030 (commit 4e2c3ab). Lado filho do worker de gravação.
  - Subcomando interno `__worker`, fora do usage. Exige pipe (FIFO) no fd 3 com nonce de 64 hex; sem isso sai com exit 2 (AC7.4). O PDF vem do fd 4 e a escrita vai só para o temporário do fd 5. Pedido JSON no stdin (1 MiB, sem campo desconhecido) e resposta JSON com eco do nonce, que o pai confere (T031).
  - `Annotate` copia a entrada e chama `AddAnnotationsAsIncrement` do pdfcpu v0.16.4 com `ConfigPath = "disable"` (A13). Highlight, underline e note, com `/NM olp-<chave>` (ADR 0005). O original é prefixo exato e há um `%%EOF` a mais (AC4.3).
  - Dependência nova: pdfcpu v0.16.4 e transitivas (x/crypto, x/image, yaml); NOTICE regerado. Binário em 15,3 MB (limite 41,9 MB).
  - depguard `pdfcpu-so-no-worker`: import de pdfcpu fora do worker reprova o lint (negativo plantado em internal/cli).
- **Correções do Nexus na revisão:**
  - O negativo "arquivo regular no fd 3" era cego: o cursor ficava no fim do que fora escrito, a leitura vinha vazia e o teste reprovava pelo formato, não pelo fstat. Com `Seek(0)`, a mutação que desliga a checagem de FIFO passou a reprovar.
  - Os testes de exit 2 não distinguiam "handshake recusado" de "subcomando desconhecido" (o usage também sai com 2). Agora conferem que o stderr vem do worker; a mutação que tira o `case __worker` da CLI reprova.
  Mutações: FIFO desligado, campo extra aceito, case da CLI removido, NM da nota sem texto, sem `Sanitize` e pedido processado sem handshake → todas reprovam. Mutação equivalente: tirar o `Seek` ao fim antes do incremento não reprova, porque o `WriteIncr` do pdfcpu já faz esse `Seek`; o comentário registra isso.
- **Achados abertos:**
  - O nonce é lido com teto de 65 bytes e o resto do pipe é ignorado. "64 hex + \n + lixo" passa. Risco baixo, porque o pipe é do pai.
  - O handshake espera EOF no pipe: o pai (T031) tem de fechar o lado de escrita depois do nonce, senão o filho cai no prazo de 2 s.
  - O pdfcpu recusa incremento em PDF < 1.4 ("incremental writing not supported"). A T036 decide entre `--rewrite` e erro.
  - Em erro, o temporário fica parcialmente escrito; quem descarta é o pai (T031/T034).
- **Feito:** T031 (commit 9e6da2c). Lado pai do worker, `internal/writer`.
  - `Supervisor` lança o próprio binário como `__worker` em grupo próprio (`Setpgid`), com `GOMEMLIMIT=768MiB` (decisão do Nexus: limite mole abaixo do teto de 1 GiB). Nonce de 256 bits vai pelo fd 3 e o pai fecha o lado de escrita.
  - Amostra RSS com `ps` a cada 10 ms e confere `ru_maxrss` depois de qualquer saída normal. Mata o grupo acima de 1 GiB + 15% (AC6.4), no prazo (AC6.11) ou no cancelamento do ctx. `domain.WorkerTimeout = 30 s` (decisão do Nexus; a spec não fixava valor).
  - Sucesso só com exit 0, `ok` e eco do nonce. Morte por sinal sem causa do pai vira `ErrWorkerKilled` (caminho do sandbox, T032); resposta fora do contrato vira `ErrWorkerProtocol`. Stdout limitado a 64 KiB.
  - Fake de `AnnotWriter` para os testes do store.
- **Correções do Nexus na revisão:**
  - O kill por tamanho (AC4.11) passava em só 2 de 10 rodadas, porque o filho terminava antes do primeiro tick de 10 ms. Agora o worker tem ganchos só sob `integration` (pausa e alocação depois da cópia), lidos de variáveis de ambiente. Com a pausa, o kill no fixture circular passou 5 de 5 rodadas.
  - O teste de RSS usava teto de 8 MiB e só exercia o `ru_maxrss` pós-saída. Agora aloca 256 MiB com pausa de 2 s, teto de 64 MiB, e exige morte antes da pausa acabar: só o amostrador passa.
  - O `ru_maxrss` era conferido só no exit 0. Um filho que estoura memória e sai com erro próprio era reportado pelo erro errado; agora vale para toda saída normal.
  - `TestGanchoForaDaProducao` compila sem a tag e exige que os nomes dos ganchos não estejam no binário; o build com a tag é o negativo plantado.
  Mutações: amostrador desligado, sem `Setpgid`, sem prazo e sem kill por tamanho → todas reprovam. Sobrevive: tirar a checagem de `ru_maxrss` (não há como cegar só o amostrador num processo real).
- **Achados abertos:**
  - A bomba `hostile-bomb.pdf` pica em ~15 MB no pdfcpu, longe de 1 GiB. O AC6.4 está provado com teto reduzido e alocação de teste, não com um PDF que estoure o teto de produção.
  - Exit 2 do worker (handshake) cai como `worker.ErrHandshake`, e o exit 1 vira erro de texto. Os dois saem como `internal` no `Classify`; a CLI (Fase 5) decide a mensagem.
  - O stderr do worker é capturado (16 KiB) mas não entra em nenhum erro.
  - A remoção do temporário em erro é da T034.
- **Feito:** T032. Perfil SBPL de produção embutido, `internal/writer/sandbox`.
  - O writer só lança o worker via `sandbox-exec -D SELF=<realpath> -p <perfil>`. O caminho viaja só no `-D` e nunca entra no texto do perfil, então aspas ou parênteses no nome não quebram o SBPL.
  - Sem `/usr/bin/sandbox-exec` executável o save recusa com `ErrSandboxMissing` antes de criar pipe ou processo.
  - O perfil nega rede, escrita por caminho, fork e exec. Leitura de conteúdo fora da allowlist do A13 mata o worker com SIGKILL.
- **Fatos medidos:**
  - Com `deny process-exec*` puro, o próprio `sandbox-exec` não consegue fazer exec do worker (EPERM, exit 71). Por isso o perfil tem `allow process-exec` só para o `SELF`.
  - A escrita pelo fd 5 herdado passa sob `deny file-write*`. O deny vale para abrir por caminho.
  - O `os/exec` abre `/dev/null` para escrita quando um fd padrão é nil. O deny de escrita nega esse open, e o `Start` falha antes do fork.
  - No Go, o fork vem antes do exec. Tirar só o deny de exec ainda deixa o deny de fork barrando, e vice-versa. As duas regras juntas formam a defesa.
- **Correções do Nexus na revisão:**
  - O teste de exec da forge era cego. Ele usava `/usr/bin/true`, que já cai no deny de leitura, e a sonda falhava no open de `/dev/null`, não na regra de processo. A sonda agora passa fds herdados. `TestSandbox_ExecProducao` tenta exec de uma cópia do worker dentro da allowlist com o perfil real. O negativo (perfil sem fork e exec) exige o exit 97.
  - A mutação que apagava a checagem do bit de execução sobrevivia. Entrou `TestCommandSandboxNaoExecutavel` (arquivo sem bit x e diretório).
  Mutações: sem deny de rede, sem deny de escrita, leitura liberada, sem checagem de existência, sem checagem de bit x, writer sem sandbox. Todas reprovam.
- **Achado aberto:** a mensagem de `ErrSandboxMissing` diz "necessário para ler PDFs", mas o sandbox é exigido no save. A CLI (Fase 5) ou a T042 (doctor) devem corrigir o texto.
- **Feito:** T033. Caminho canônico e backup com rotação, `internal/store/backup.go`.
  - `Canonical` resolve symlink (Abs + EvalSymlinks) e exige arquivo regular. `BackupDir` é `backups/<sha256 inteiro do caminho canônico>`, igual à chave do readstate.
  - `Backup` copia para temporário no mesmo diretório, faz Sync e publica com `os.Link`, que falha se o nome existe. Rename sobrescreveria em silêncio dois saves no mesmo instante.
  - Nome `<instante UTC com ns>.pdf`, e na colisão `_001`, `_002`. O separador é `_` porque `-` (0x2D) ordena antes de `.` (0x2E) e inverteria a ordem de criação (decisão da forge, conferida).
  - Diretórios 0700 e arquivo 0600 com Chmod explícito, porque MkdirAll obedece o umask e não aperta diretório que já existe.
  - Rotação conta só arquivos com nome de backup e mantém 5.
- **Correção do Nexus na revisão:** com relógio atrasado (NTP, data trocada à mão), o backup novo ordenava como o mais antigo e a rotação o apagava logo depois de criar. O save seguiria sem backup do estado atual. Agora a rotação nunca apaga o recém-publicado. `TestRotacaoComRelogioAtrasadoPreservaORecemCriado` reprova a versão anterior.
  Mutações: sem EvalSymlinks, sem filtro de nome, Link trocado por Rename, separador `-`, hash truncado, sem Chmod de diretório, sem Chmod de arquivo, rotação com 6, sem checagem de regular. Todas reprovam. Sobrevive: tirar o Sync (provar durabilidade exige crash real).
- **Achados abertos:**
  - APFS ignora caixa por padrão: `Doc.pdf` e `doc.pdf` abrem o mesmo arquivo, mas o EvalSymlinks preserva a caixa digitada e gera hashes diferentes. O AC4.13 cobre só symlink; fica para decisão humana.
  - `os.Open` de um FIFO bloqueia. `Canonical` recusa não regular, mas há janela entre `Canonical` e `Backup`. A T034 deve abrir com O_NONBLOCK ou checar o fd.
  - Caminhos de erro sem teste: falha no io.Copy ou no Sync (limpeza do temporário), 999 colisões, rotação que falha depois de publicar.
- **Feito:** T034. Save base, `internal/store/save.go`.
  - Ordem do `Saver.Save`:
    1. Canonical.
    2. Open com O_NONBLOCK e Fstat de arquivo regular, que fecha o achado do FIFO da T033.
    3. `access(W_OK)` (`ErrReadOnly`).
    4. sha do fd contra o sha da abertura (`ErrDiskChanged`, sem backup nem temporário).
    5. Backup.
    6. Temporário O_EXCL no diretório do alvo.
    7. Worker.
    8. Rechecagem do sha em disco.
    9. Prova de prefixo por blocos (`ErrNotIncremental`, sentinela nova com exit 1).
    10. Modo e xattrs copiados.
    11. Sync, rename no alvo e fsync do diretório.
  - `Result.SHA256` vira o sha da abertura do próximo save. O teste de integração reabre pelo pdfium, lista a anotação e faz o segundo save (AC4.16e).
  - A forge inverteu os passos 8 e 9 do plano, e está certo. Com a prova de prefixo primeiro, um arquivo trocado por outro programa dava "não incremental", e a causa real é o arquivo mudado.
  - AC4.11 no store: o teste mata o grupo do worker de fora (`pgrep -P`) durante a pausa do gancho. O sha fica igual e nenhum `.tmp` sobra; passou em 3 de 3 rodadas.
- **Correção do Nexus na revisão:** o temporário era `.<nome do PDF>.<16 hex>.tmp`, que soma 22 bytes ao nome. PDF com nome de 234 bytes ou mais teria save recusado com ENAMETOOLONG (limite de 255 bytes do APFS). Agora o nome é `.openlitepdf-<16 hex>.tmp`. `TestSaveNomeNoLimiteDoSistemaDeArquivos` reprova a versão anterior.
- **Medido:** os xattrs `com.apple.provenance`, `com.apple.macl` e `com.apple.quarantine` de um PDF real de Downloads regravam num arquivo novo sem erro. Copiar todos os xattrs não trava o save de arquivo baixado.
  Mutações (16): sem access, sem sha inicial, sem rechecagem, sem checagem de tamanho, sem prova de prefixo, sem chmod, sem xattrs, sem limpeza, sem O_NONBLOCK, sem checagem de regular, O_EXCL trocado por O_TRUNC, rename no caminho do symlink, sha errado no Result, sem backup, sem os dois checks de ctx. Todas reprovam. Cada check de ctx sozinho sobrevive, porque o outro cobre. O segundo existe para cancelamento durante o hash de arquivo grande e não tem teste.
- **Achados abertos:**
  - O rename troca o inode. Hard link para o original fica com o conteúdo antigo, e o dono do arquivo vira quem salvou. Num arquivo de outro usuário com escrita de grupo, o dono muda.
  - Setuid, setgid e sticky não são copiados (só `Perm()`).
  - Erro de fsync do diretório depois do rename volta como erro, mas o arquivo já foi gravado. A CLI precisa de mensagem própria.
  - A sentinela nova cai no catálogo com exit 1; a mensagem final é da Fase 5.
- **Feito:** T035. Sinais e limpeza, `internal/store/signals.go`.
  - O worker roda em grupo próprio, então o Ctrl+C do terminal não chega a ele. Sem tratamento, SIGINT e SIGTERM matavam o pai pelo padrão do SO: o defer do Save não rodava, o `.tmp` ficava e o worker ficava órfão até o prazo.
  - `WithSignals` transforma o primeiro SIGINT ou SIGTERM em cancelamento do ctx, com causa `domain.ErrInterrupted` (sentinela nova, exit 1). O caminho de ctx que já existia mata o grupo do worker, e o defer do Save remove o temporário.
  - Sinais seguintes ficam absorvidos até o `stop`, para não matar o processo no meio da limpeza.
  - `Save` devolve a causa do ctx no lugar de "context canceled", e só nesse caso.
  - AC4.12 provado em processo separado. Um helper roda o Save com o worker real e recebe SIGTERM (e SIGINT) durante a pausa do gancho. O helper sai com exit 1 e code `interrupted`, nenhum `.tmp` sobra, o sha do original fica igual e o worker morre. Passou em 3 de 3 rodadas.
  - Negativo plantado: o mesmo helper sem `WithSignals` morre pelo sinal, deixa o `.tmp` e o worker vivo. O teste exige esse resultado e limpa depois.
  Mutações: `porCausa` inerte, sem Notify, Stop no início do handler, causa sem `%w`, stop sem cancel, entrada fora do catálogo. Todas reprovam. Sobrevive: a goroutine sair no primeiro sinal sem drenar o canal, que é equivalente porque o Notify ativo já absorve os sinais. O código foi simplificado por isso.
- **Achados abertos:**
  - Nenhum chamador de produção usa `Saver` ou `WithSignals` ainda. A ligação é da Fase 5 (T046 annotate) e da UI.
  - Sinal que chega depois de o worker terminar não aborta o save: o rename acontece e o save conclui. Isso é aceito, porque o original nunca fica pela metade.
  - Os testes de sinal ordenam a entrega com sleeps de 100 a 200 ms, porque o runtime não expõe gancho de entrega. A prova depende de tempo.
- **Decisão humana (2026-11-30):** a versão do PDF é a efetiva, o maior entre cabeçalho e `/Version` do catálogo, como manda a spec do PDF e como o pdfcpu faz (`xreftable.go:249`). O `signed-v13.pdf` tem efetiva 1.5 (o pdfsign grava `/Version /1.5`, `sign/pdfcatalog.go:32-33`, sem opção) e passou a provar a regra da versão efetiva e o AC4.10. Para o AC4.6 entrou uma fixture nova. Spec AC4.5 e AC4.6 atualizadas.
- **Feito:** T036, em duas frentes paralelas.
  - Fixtures (`testdata/gen`):
    - `v13.pdf`: sem assinatura, efetiva 1.3, conferido byte a byte (13 fixtures).
    - `signed-v13-strict.pdf`: assinado, efetiva 1.3. Ele troca `/Version /1.5` por espaços de mesmo tamanho, então a assinatura fica quebrada de propósito (fallback aprovado, registrado no PROVENANCE) e a fixture fica fora do verificador de ByteRange.
  - Worker: o pedido ganhou `rewrite` e `force`.
    - Efetiva ≥ 1.4 grava incremento mesmo com `rewrite`, o que preserva a assinatura.
    - Abaixo de 1.4, sem `rewrite`, recusa com `ErrNeedRewrite`. Assinado sem `force`, recusa com `ErrSignatureWillBreak`.
    - Com consentimento, faz reescrita completa: AddAnnotations sem incremento, Truncate e WriteContext.
    - "Assinado" vale por `/SigFlags` bit 1 ou por campo `/FT /Sig` com `/V`.
  - Protocolo: a resposta traz `code` (do catálogo) e `rewritten`. O pai devolve o sentinela do domínio, o que fecha o achado da T031, em que todo erro do worker virava `internal`. `AnnotWriter.Write` devolve `(Outcome, error)`.
  - Store:
    - Reescrita sem consentimento vira `ErrWorkerProtocol`.
    - Reescrita com consentimento pula a prova de prefixo, mas exige temporário não vazio.
    - `Result.Rewritten` serve para o aviso de assinatura invalidada.
  - Integração: AC4.5, AC4.6 e AC4.10 com o worker real. O AC4.10 usa o `signed.pdf` e o `signed-v13.pdf` (efetiva 1.5): incremento, com a assinatura do trecho original íntegra no verificador.
- **Correções do Nexus na revisão:** três mutações sobreviviam, e cada uma ganhou um teste.
  - Ignorar o campo `/V`: teste com o strict sem `/SigFlags`.
  - Ignorar `/SigFlags`: teste com o strict sem `/V`.
  - Trocar `< 1.4` por `<= 1.4`: teste com o basic com cabeçalho 1.4.
  Mutações (14, entre forge e Nexus): todas reprovam.
- **Achados abertos:**
  - A CLI ainda não tem `annotate`. As flags `--rewrite` e `--force`, o aviso de assinatura invalidada e a mensagem exit 1 na borda ficam para a T046.
  - `force` sem `rewrite` é ignorado em silêncio; decidir na T046 se é erro de uso.
  - O verificador de ByteRange aceita uma revisão só. O AC4.10 verifica o trecho original do arquivo salvo, e quem prova que o resto é incremento é a prova de prefixo do store.
  - O sha256 do `signed-v13-strict.pdf` está no PROVENANCE, mas nenhum gate o confere.

## 2026-11-30 — T037

- **Decisões humanas (2026-11-30):**
  - Emenda 2 do ADR 0005. O pdfcpu grava highlight, underline e nota sem `/AP`. Para esses três subtipos, `/AP` ausente conta como visível, porque o leitor sintetiza a aparência. `/AP` presente sem conteúdo desenhável continua invisível.
  - Emenda 3 do ADR 0005. O pdfcpu recusa ID repetido na página (`annotation.go:752`). O worker grava `olp-<chave>` e, se esse ID já existir, usa `-2`, `-3` e assim por diante, com teto de 1000.
- **Feito:** T037.
  - Domínio: `AnnotKeyFields` e `NoteRect` são a única montagem da chave. O worker usa essa montagem para o `/NM`, e o store para a duplicata. O `/NM` dos três tipos é igual ao de antes (`TestNMIgualAoCodigoAnterior`).
  - Engine: `AnnotInfo` ganhou `HasAP` e `APDrawable` (`FPDFAnnot_HasKey`, `FPDFAnnot_GetAP` modo normal). `Visible()` aplica a Emenda 2.
  - Store: passo 4b, entre o sha conferido e o backup.
    - Duplicata visível devolve `Result{Duplicate: true}`, sem backup, temporário nem worker.
    - `AllowDuplicate` pula a checagem.
    - Erro de leitura das anotações barra o save.
    - `Inspector` nil desliga a checagem.
  - Integração (worker e pdfium reais):
    - A segunda gravação igual não grava: sha igual, `%%EOF` igual.
    - Os negativos (a), (e), (f) e o de 0,02 pt gravam. A diferença de 0,004 pt não grava.
    - `AllowDuplicate` grava, e a marca nova sai com `-2`.
    - O PDFium renderiza amarelo no highlight sem `/AP`. O negativo plantado é a mesma região sem anotação, que não tem amarelo.
  - Fixtures: o gerador plantava o `/NM` com o subtipo em minúscula, então o negativo (a) passava sem exercitar a colisão. O gerador foi corrigido e três fixtures foram regenerados. Um gate novo prova que o `/NM` do fixture é o que o worker gravaria.
- **Mutações (5):** todas reprovam.
  - `Visible` sem a exceção de `/AP` ausente.
  - Store ignorando `AllowDuplicate`.
  - Store sem o filtro `Visible`.
  - `desenhavel()` sempre true.
  - `/NM` sem sufixo.
- **Achados abertos:**
  - O caso (b) do AC4.15, `/NM olp-<chave>` com campos diferentes, não tem fixture.
  - O caso (d), outra página, só tem teste unitário com fake, porque falta um PDF de duas páginas.
  - O store valida os quads pela MediaBox do PDFium, e o worker pela do pdfcpu. A divergência entre as duas não foi medida.
  - O texto entra na chave de todo subtipo (ADR 0005, linha 17). Um highlight externo com `/Contents` não conta como duplicata.
  - O teto de 1000 sufixos só foi testado na função pura.
  - O aviso no stderr e a flag `--allow-duplicate` na CLI ficam para a T046.
  - A `/CreationDate` do pdfcpu usa o relógio do worker, então não é determinística.
- **Próximo passo:** T040. A T038 e a T039 não existem no tasks.md, e a Fase 4 termina na T037.

## 2026-11-30 — T040

- **Feito:** T040, a infraestrutura da CLI headless (`internal/cli/`). Ainda não há subcomando real registrado.
  - Registro de subcomandos. `dispatch` recebe o `*Registry`, e os testes montam fakes sem código exposto só a teste. O `__worker` fica fora do registro e do uso.
  - Parser de flags:
    - Flags e posicionais podem vir em qualquer ordem (`render arquivo.pdf --page 1`, AC1.1).
    - Depois de `--`, tudo é posicional. `-` sozinho é posicional.
    - Token com `-` fora de `--` é erro de uso (AC7.4). Flag repetida também.
    - Valor inválido passa por `fs.Set` e dá exit 2. Nesses erros o comando nunca roda e o stdout fica vazio.
  - Exit codes vêm do catálogo do domínio (`Classify`, `UserError.Exit`). Erro desconhecido dá 1. `UserError` com exit 0 vira 1. O exit 3 só vem de `ErrSandboxMissing`.
  - Saída: o erro vai para o stderr, inclusive com `--json`, porque a spec manda assim (linha 28). O JSON de erro é `{"error":{"code","message","hint"}}`. `writeText` sempre sanitiza C0, C1 e bidi.
- **Mutações (8):** todas reprovam.
  - Seis do parser: sem a checagem de `-`; sem `--`; flag repetida aceita; sem intercalar; valor consumindo `--`; erro `--json` no stdout.
  - Duas de saída: erro desconhecido virando 0; sem sanitização.
- **Achados abertos:**
  - O JSON de sucesso não é sanitizado, porque o encoder só escapa C0. Quem garante é o comando.
  - O AC2.3 real (`render --page 0`) e o AC7.4 com `render` real ficam para a T041. Por ora só o fake prova.
  - A flag não booleana consome o token seguinte mesmo quando ele começa com `-`, por exemplo `--text -abc`.

## 2026-11-30 — T041

- **Feito:** T041, os subcomandos `render`, `info` e `search` (`internal/cli/`).
  - Abertura:
    - `openRegular` usa O_NONBLOCK e Fstat, então FIFO e diretório dão erro sem travar.
    - Depois abre o PDFium com o cache de produção.
    - O opener é injetável: os testes unitários usam o engine fake.
  - `render`:
    - Padrões `--page 1` e `--dpi 144`, a resolução do golden.
    - A página é validada contra `PageCount` antes do render (AC2.3).
    - O PNG é codificado num buffer e só então vai para o stdout, então um erro não deixa PNG truncado.
  - `info`:
    - `pages` e `outline` (AC2.1, AC2.2); `--annots` lista as anotações (AC5.1).
    - Sem `--json`, o texto sai sanitizado (AC7.4).
    - Truncamento vira aviso no stderr, e a lista parcial segue.
  - `search`: mesmo formato do `search.json`. Sem resultado devolve `[]` (AC3.3).
  - Integração com o PDFium real: AC1.1 com golden e tolerância, AC2.1, AC2.2, AC3.1, AC3.2, AC3.3 e AC7.4 (`-x.pdf` e `-- -x.pdf`).
- **Correção do Nexus na revisão:** erro de tamanho do render.
  - O forge tratava "dpi acima de 144" como culpa do usuário. Com isso, uma página hostil gigante a 200 dpi dava exit 2.
  - Agora `culpaDoDPI` testa se a página cabe nos 64 MP no dpi padrão. Se cabe, o `--dpi` estourou: exit 2 (AC2.4). Se não cabe, a página é grande demais: exit 1 (AC6.1).
  - Teste novo com negativo plantado: a regra antiga faz o teste dar 2.
- **Mutações (8):** todas reprovam.
  - Seis do forge: sem validar página; PNG escrito antes; `null` no search; sem sanitização; sem O_NONBLOCK; sem checar arquivo regular.
  - Duas do Nexus: regra antiga do dpi; `culpaDoDPI` sempre falso.
- **Achados abertos:**
  - O AC3.1 fala em QuadPoints, mas o golden aprovado usa rects `[x0,y0,x1,y1]`. Segui o golden; a spec precisa ser alinhada.
  - O JSON não sanitiza C1 nem bidi, porque o ADR 0002 só exige a limpeza sem `--json`. Um título hostil sai cru no JSON.
  - `openRegular` duplica o `store.abreRegular`, que não é exportado.
  - "Arquivo não existe" e "não é arquivo comum" usam UserError locais com exit 2, fora do catálogo.
  - O helper de tolerância de pixel foi copiado do pacote pdfium.

## 2026-11-30 — T042

- **Feito:** T042, o subcomando `doctor` (`internal/cli/cmd_doctor.go`).
  - O relatório traz:
    - as versões do app, do go-pdfium e do pdfcpu, lidas do BuildInfo, com fallback "desconhecida";
    - `wasm_loaded`;
    - o cache: caminho, permissão, se existe, se está ok, o problema e se foi recuperado;
    - o caminho do backup;
    - os 5 limites: MaxFileBytes, MaxPages, MaxRenderPixels, PageTimeout e EngineMemoryBytes;
    - o `sandbox-exec`: caminho e presença.
  - Exit codes:
    - Cache com permissão diferente de 0700 ou de outro dono dá exit 1. A mensagem cita a camada config e a correção: `chmod 700` ou `rm -rf`, conforme o caso (AC7.2).
    - Motor falhando dá exit 1.
    - `sandbox-exec` ausente dá exit 3 (ADR 0006, `ErrSandboxMissing`).
  - O doctor não cria nada (AC7.5):
    - `cache.Inspect` usa lstat;
    - sem cache, o motor sobe com CacheDir vazio;
    - com cache válido, usa o cache real pelo caminho de produção.
  - AC7.3, cache corrompido:
    - `cache.WithRecoveryNotify` e `pdfium.Options.OnRecover` avisam quando a recuperação acontece.
    - Medido: o wazero detecta o cache corrompido na compilação. O doctor reporta `recovered:true` e sai com exit 0, porque o app se recuperou.
  - `sandbox.Available()` é exportado. O doctor e o save decidem a presença do `sandbox-exec` do mesmo jeito.
  - Integração:
    - binário real com `go build`, com as versões exigidas iguais às do go.mod;
    - HOME temporário, sem criar o cache;
    - cache 0755 e cache de outro dono, este pela seam de lstat;
    - cache corrompido recompilado.
- **Correções do Nexus na revisão:**
  - O gate de versão aceitava "desconhecida", então nunca reprovava. Agora usa o binário construído.
  - O doctor compilava sem cache, então nunca via o checksum do AC7.3.
- **Mutações (11):** todas reprovam.
- **Achados abertos:**
  - Uma versão fixa igual à do go.mod só é pega pelo teste unitário.
  - O stderr mostra só o primeiro problema; o JSON mostra todos.
  - A spec não nomeia "os 5 limites". A escolha foi pelos limites que aparecem nas mensagens ao usuário.

## 2026-11-30 — T046

- **Decisão humana (2026-11-30):** rodar a sequência inteira sem parar, com aprovação prévia. A ordem é T046, depois T050, T051 e T080 (primeiro `.app`), depois T043 a T045, T052 a T060 e T090 a T092.
- **Feito:** T046, o subcomando `annotate` (`internal/cli/cmd_annotate.go`, `annotate_prod.go`).
  - Flags: `--page`, `--type`, `--quads`, `--text`, `--rewrite`, `--force`, `--allow-duplicate` e `--json`.
  - `--force` sem `--rewrite` dá exit 2, o que fecha o achado da T036.
  - Validação antes do save, sem gravar nada: `worker.Normalize`, que agora é exportado e reusa a regra do worker, e `domain.ParseQuads` com a MediaBox real. Erro de entrada dá exit 2 com a causa do catálogo (AC4.9).
  - Produção: o writer é o Supervisor real (`os.Executable`), o backup vai para `store.DefaultRoot`, o Inspector é o PDFium com o cache do render, e a data é o relógio UTC injetável.
  - Saída:
    - a duplicata dá exit 0, aviso no stderr e `duplicate:true`;
    - a reescrita avisa no stderr, e com `--force` avisa que a assinatura foi invalidada.
  - O texto de `ErrSignatureWillBreak` mudou para o que o AC4.6 pede: "será invalidada" e "rode com --rewrite --force".
  - `Run` instala `WithSignals` em todo subcomando, menos o `__worker`. WHY: `signal.Notify` tiraria do filho a ação padrão de SIGTERM.
  - Integração com o binário real e HOME temporário:
    - AC4.1 e AC4.2 com `info --annots`;
    - AC4.3 e AC4.4: prefixo, um `%%EOF` a mais, backup 0700/0600;
    - AC4.15 ponta a ponta, com `--allow-duplicate`;
    - AC4.5 com `v13.pdf` e AC4.6 com `signed-v13-strict.pdf`;
    - AC4.7 com symlink e modo preservado;
    - AC4.10 só pelo prefixo;
    - AC4.13: seis saves geram cinco backups;
    - AC4.16 (b): arquivo 0444;
    - AC4.12: SIGTERM com o gancho de pausa do worker. O teste exige que o processo ainda esteja vivo no sinal e saia diferente de 0.
- **Mutações (9):** todas reprovam.
  - Nos testes unitários: force sem rewrite aceito; sem validação de geometria; sem aviso de assinatura; causa de uso trocada (sobreviveu na rodada 1, até o teste passar a conferir a causa); data sem relógio injetado; sem aviso de duplicata; openSHA ignorado.
  - Na integração: Inspect nil em produção.
- **Achados abertos:**
  - AC4.10 pela CLI não roda o verificador de ByteRange. A prova segue na integração do store (T036).
  - Os negativos (a) a (f) do AC4.15 são provados no store (T037), não pela CLI.
  - O desvio dos sinais no `__worker` é provado só por inspeção.
  - AC4.8 é da T044. AC4.11 e AC4.16 (a), (c) e (d) seguem provados nos níveis do writer e do store.

## 2026-11-30 — T050

- **Feito:** T050, o shell Gio (`internal/ui/`), com gioui.org v0.10.3 no go.mod e o NOTICE regenerado.
  - Entrada: sem argumentos, ou com um único `-psn_...`, o binário abre a UI. Com argumentos, segue `cli.Run`.
  - `viewer` é o modelo puro, sem Gio:
    - zoom de 0,25 a 4,0, com passo 1,25;
    - páginas visíveis por busca binária nos topos;
    - página atual é a do topo, e o indicador mostra "n / total";
    - a escala de render cabe nos 64 MP.
  - `render`:
    - uma goroutine é dona do motor e serializa abrir, PageCount, PageInfo, render e Close;
    - as páginas vão para o pagecache LRU de 256 MB (AC1.6);
    - os renders fora da tela são cancelados;
    - reabrir fecha o motor anterior uma vez, antes de servir o novo.
  - Janela: a tela vazia usa o texto do catálogo (AC9.5), Cmd+O abre `explorer.ChooseFile`, as teclas passam pelo keymap do domínio, e um erro de abertura mostra a causa e o próximo passo.
  - Binário: 32,9 MB, abaixo do limite de 40 MB. Lançado sem argumentos, segue vivo depois de 3 s.
- **Mutações (5):** todas reprovam.
  - Quatro reprovam na asserção certa: zoom sem teto, cache sem despejo, indicador off-by-one e motor anterior sem Close.
  - O render concorrente reprova por timeout do helper, não pela asserção do contador de chamadas simultâneas.
- **Para o checklist manual:**
  - AC8.2: rolar 300 páginas, zoom com Cmd+/Cmd-;
  - a unidade do scroll do Gio, que foi assumida como pixels;
  - abrir pelo Cmd+O;
  - erro de PDF hostil na janela;
  - RSS rolando, abaixo de 600 MB.
- **Achados abertos:**
  - A tela vazia diz "Arraste", mas o drop só entra na T051.
  - Não há teste dedicado para trocar de documento com render pendente.
  - O linker avisa "duplicate libraries -lobjc". O aviso é benigno.

## 2026-11-30 — T051

- **Feito:** T051, a ponte Objective-C (`internal/ui/macbridge/`), registrada como Emenda 1 do ADR 0003.
  - Ancoragem no Gio: `app.AppKitViewEvent.View` é a NSView (`app/os_macos.go:350-355`). O menu mínimo do Gio (`os_macos.m:444-458`) é substituído pelo nosso.
  - Drop:
    - `class_addMethod` com os três seletores de arrasto na classe `GioView`, que não tem nenhum deles;
    - `registerForDraggedTypes` com URL de arquivo;
    - o Go escolhe o primeiro `.pdf` (`EscolhePDF`) e abre pelo `abreCaminho`, o mesmo caminho do Cmd+O.
  - Menu:
    - App, Arquivo, Editar, Visualizar e Ir, com os rótulos do catálogo e os atalhos gerados do keymap do domínio;
    - as ações `DocumentOnly` ficam sem `keyEquivalent`, para não roubar teclas de um campo de texto;
    - toda ação, venha do menu ou do teclado, passa por `aplicaAcao`.
  - `SetEdited` chama `setDocumentEdited:`. Ele ainda não tem chamador de edição, que vem da T052.
  - Threads: toda chamada AppKit vai para a main queue.
- **Testes:**
  - 24 testes unitários, entre eles: o menu bate com o keymap (com 4 divergências plantadas); `EscolhePDF` com 7 casos; rótulos do catálogo.
  - Integração: `SetEdited` lido de volta em `isDocumentEdited`, com a janela criada no `TestMain` porque o AppKit exige a main thread.
- **Mutações (3):** atalho divergente, drop aceitando não-PDF e `SetEdited` ignorado. Todas reprovam na asserção esperada.
- **Checklist manual:**
  - arrastar um PDF do Finder;
  - arrastar um não-PDF ou vários arquivos misturados;
  - menu visível;
  - Cmd+O abre o diálogo uma vez só, o que o AppKit garante porque o `GioView` não implementa `performKeyEquivalent`;
  - a bolinha de não salvo, depois da T052.
- **Achados abertos:**
  - Uma ação sem UI ainda (Salvar, Imprimir, Buscar, Fechar) cai no default do modelo, que não foi provado.
  - A revisão de segurança da ponte fica para a T091.

## 2026-12-01 — T080

- **Feito:** T080, o alvo `make app`. É o primeiro `.app`.
  - `packaging/Info.plist`:
    - id `dev.openlitepdf.app`, versão `0.1.0-dev` (um teste exige que seja igual à const do CLI), macOS mínimo 11.0 `[hyp]`;
    - PDF (`com.adobe.pdf`) declarado como Editor com `LSHandlerRank Alternate`, para não roubar o padrão do Preview.
  - `make app`:
    - monta `build/OpenLitePDF.app` do zero;
    - `plutil -lint`;
    - `codesign` ad-hoc com `--timestamp=none`, depois `codesign --verify`.
    - `build/` entra no `.gitignore`.
  - Gates no `ci`:
    - `app-check` (`scripts/app-check.sh`): plist, assinatura, executável e o tipo PDF;
    - `app-negative`: troca 1 byte do executável depois de assinar e exige reprovação.
  - "Abrir com":
    - o Gio já trata `application:openURLs:` (`app/os_macos.m:426-435`) e entrega `app.URLEvent` pelo iterador global (`app/app.go:62-67`);
    - a UI troca `app.Main()` por `app.Events`, que não descarta esse evento;
    - o arquivo que chega antes da janela fica pendente na `Fila` e é entregue no `Attach`.
  - `open -n build/OpenLitePDF.app`: o processo segue vivo depois de 3 s.
- **Mutações (2, rodadas pelo Nexus):** todas reprovam.
  - Plist sem `com.adobe.pdf`: o `app-check` reprova.
  - Pendente descartado: o teste reprova em `abertura_test.go:19`.
- **Checklist manual:**
  - abrir com duplo clique;
  - "Abrir com" do Finder, a frio e com o app já aberto. O Launch Services precisa enxergar o bundle;
  - ícone no Dock;
  - menu.
- **Achados abertos:**
  - `CFBundleShortVersionString` com `-dev` foge do formato numérico da Apple. O build ad-hoc aceita.
  - `LSMinimumSystemVersion` 11.0 é hipótese.
  - O app não tem ícone.
  - O `app-negative` usa offset fixo, 16384.
  - Segundo a doc do `URLEvent`, ele pode exigir esquema registrado. Não foi provado pelo Finder.
- **Próximo passo:** T043, T044 e T045, para fechar a Fase 5.

## 2026-12-01 — T044

- **Feito:** T044, interop com `pdfcpu annotations list` (AC4.8).
  - Teste `internal/worker/interop_integration_test.go` (tag integration). Fica em `internal/worker` porque o depguard só permite pdfcpu ali.
  - Grava highlight, underline e note pelo binário real, com HOME temporário.
  - Lê o resultado por dois caminhos:
    - PDFium: `info --annots --json`;
    - pdfcpu: `api.Annotations` + `pdfcpu.ListAnnotations`, o mesmo par que o comando `pdfcpu annotations list` usa.
  - Exige nas duas leituras exatamente {1/highlight, 1/text, 1/underline}. A contagem "N annotations available" tem de bater com a lista. Cada /NM tem de casar `olp-<32 hex>(-N)?` (ADR 0005), sem repetição.
  - Negativos plantados, todos reprovam:
    - o `basic.pdf` original;
    - a lista sem uma anotação;
    - /NM fora do padrão.
- **Mutação (rodada pelo Nexus):** `domain.NMLabel` com prefixo `xlp-` faz o teste reprovar com "/NM fora do padrão olp-<chave>".
- **Achados abertos:**
  - O PDFium não expõe /NM no `info --json`. A coerência de /NM é conferida só do lado pdfcpu; o lado PDFium compara página e subtipo.
  - O lint com a tag integration acha 4 errcheck antigos em `internal/worker/worker_integration_test.go`. O `make lint` não usa a tag.

## 2026-12-01 — T043 e T045

- **Feito:** T043, higiene (AC6.1, AC6.9, AC7.5), e T045, perf e RSS (AC1.3, AC1.4). Vão num commit só porque dividem `pdfium.go` e o gerador de fixtures, e o teste de higiene usa o conversor de `ru_maxrss` do teste de perf.
- **T043, testes:** `internal/cli/hygiene_integration_test.go`.
  - AC6.1 pelo binário real:
    - cada fixture hostil sai com exit 1, causa no stderr e término normal (sem sinal);
    - o circular é testado com `render --page 2` e `search`, porque o ciclo está na página 2 e a página 1 é válida;
    - a bomba tem também teto de RSS de 2 GiB.
  - Arquivo > 500 MB esparso: exit 1. A prova de bytes lidos já existe em `internal/engine/pdfium/pdfium_test.go`.
  - AC6.9: sha256 igual antes e depois de `info`, `render` e `search` em todas as fixtures.
  - AC7.5: snapshot de HOME, CWD e diretório do PDF. Só podem aparecer o PDF anotado, o backup e o cache.
  - Negativos plantados para os comparadores: 1 byte alterado e arquivo extra plantado.
- **T043, defeitos reais achados e corrigidos:**
  - **Página que o PDFium não carrega caía em "internal".** `traduzCarga` mapeia para `ErrMalformed`:
    - `ErrFormat`, `ErrPage` e `ErrSecurity` do go-pdfium;
    - trap do WASM, que também derruba a instância para a próxima chamada recarregar. Só a primeira linha do trap vai para a mensagem, sem o stack trace do WASM.
  - **A bomba antiga expandia só 16,9 MB**, então o teto de 1 GiB nunca era exercitado.
    - Agora são duas camadas Flate: 99 KB em disco, 2 GiB expandidos.
    - A camada externa é escrita à mão (`flatePeriodico`, Huffman fixo, cópias de 258 a distância 13) para continuar determinística.
  - **Cópia de memória no grow do WASM.** Com bomba de verdade, cada `memory.grow` copiava a memória linear para um slice novo do heap Go. Um PDF de 4 KB levava o processo a 3,7–4,7 GB de RSS.
    - Novo `internal/engine/pdfium/linearmem.go`: alocador do wazero que reserva o teto com `mmap` uma vez e cresce no lugar.
    - Resultado: ~1,4 GB na bomba; arquivos normais sem mudança.
  - **Crash do runtime na suíte integration do `internal/cli`** (`signal_recv: inconsistent state`, `kevent on fd 4 failed with 9`).
    - Causa: `dispatch_test` chamava `__worker` no próprio processo, e `Run` embrulha os fds 3, 4 e 5 com `os.NewFile`. No go test o fd 4 é o kqueue do runtime.
    - O caso agora roda num subprocesso.
    - Produção não é afetada: o worker roda num filho que herdou esses fds.
- **T045:** fixture `testdata/perf-300p.pdf` (gerador) e `internal/cli/perf_integration_test.go`.
  - Medido no M5:
    - quente: mediana 96 ms (teto 1 s);
    - frio: ~0,62 s (teto 1,5 s);
    - RSS página 1: 79 MiB (teto 250 MiB);
    - pico com as 300 páginas: ~450 MiB (teto 600 MiB);
    - PDF real fora do repo (18 MB, `OLP_REAL_PDF`): página 1 com 132 MiB e todas as páginas com 446 MiB.
  - **Frio estava em 1,9 s.** O wazero compilava o PDFium numa thread só, e o spike também mede 1,89 s hoje nesta máquina. `experimental.WithCompilationWorkers` com 4 workers resolve. Com 8 ou 15 o frio ganha ~0,15 s, mas o pico de RSS sobe para ~660 MiB.
  - **Pico oscilava entre 410 e 660 MiB.** O GC deixava o heap dobrar entre bitmaps de 8 MB.
    - Limite macio de 384 MiB (`domain.GoSoftMemoryLimitBytes`), ligado no `main` por `cli.AplicaLimiteDeMemoria`. `GOMEMLIMIT` no ambiente vence.
    - Com 256 MiB o GC roda sem parar na compilação e o frio sobe para ~1,2 s.
  - O pico de todas as páginas é medido num filho do teste que usa `cli.OpenDocument` e um engine só, como a UI. Não é o binário headless, porque a CLI não tem modo "todas as páginas" e flag nova ficou fora de escopo.
- **Mutações (rodadas pelo Nexus):** todas reprovam.
  - Sem o alocador mmap: RSS da bomba 4,7 GB contra o teto de 2 GiB.
  - Trap sem mapeamento: "Erro interno inesperado".
  - 1 worker de compilação: frio 1,85 s.
- **Achados abertos:**
  - **`__worker` frágil.** O `__worker` chamado à mão por um usuário embrulha fds que podem ser do runtime. O processo sai logo, então não há efeito prático, mas o caminho continua frágil.
  - **`info` no `hostile-giant-page.pdf` sai com 0.** O AC6.1 não diz qual comando; o render recusa.
  - **Teto do processo maior que o do motor.** RSS de ~1,4 GB na bomba: o motor tem teto de 1 GiB, mas o processo inteiro não.
  - **Detalhe técnico na mensagem.** Entre parênteses, `MediaBox: : wasm error: unreachable` vai para a mensagem do usuário.
  - **Unidade dos tetos.** Usei MiB (1<<20); o AC não diz.

## 2026-12-01 — T052

- **Feito:** T052, seleção, ferramentas, Cmd+S, pergunta ao fechar e aviso de duplicata (AC8.3, AC8.4, AC4.15). Em quatro commits: 992b0c0, 61ac570, 5a52846 e o desta entrada.
  - Motor: `Engine.TextQuads(page, de, ate)` transforma o arrasto em quads por linha. O PDFium usa `FPDFText_GetCharIndexAtPos` e `CountRects/GetRect`. A tolerância horizontal é de 1000 pt, para o arrasto na margem pegar a linha inteira.
  - Lógica sem Gio:
    - `ui/edicao` converte tela em página e página em tela, com zoom e `/Rotate`;
    - `Editor` cuida da ferramenta ativa, das pendências, do save anotação por anotação, da confirmação de duplicata e da decisão ao fechar;
    - `desenho.go` calcula as formas de seleção, realce e sublinhado.
  - Adaptador: `ui/gravacao` liga `store.Saver` à janela e encadeia o SHA entre saves. `cli.ProductionSaver` é o único lugar que monta o Saver.
  - Janela:
    - arrasto com a ferramenta ativa e atalhos H, U, N, Escape, Cmd+Z e Cmd+Shift+Z;
    - nota pede o texto num NSAlert com campo;
    - Cmd+S grava; o aviso de duplicata tem "Anotar mesmo assim" e Cancelar;
    - bolinha de não salvo;
    - Salvar/Descartar/Cancelar ao trocar de PDF, fechar a janela (botão vermelho, Cmd+W) e sair (Cmd+Q).
  - Cmd+Q: o item Sair usa `pedeSair:` em vez de `terminate:`, porque o delegate do app é do Gio e não implementa `applicationShouldTerminate:`. Com `terminate:`, o app sairia sem perguntar e perderia as pendências.
  - Threads: toda pergunta (NSAlert com `dispatch_sync` para a main thread) roda numa goroutine e fora de `e.mu`. Com a trava presa, a main thread, parada num frame do Gio que pede `e.mu`, nunca mostraria o alerta, e o app travaria. O forge tinha entregue o Cmd+S com esse deadlock; foi corrigido antes do commit.
- **Testes:** rotação ida e volta nos 4 ângulos, editor, adaptador, troca, nota, fechar e o item Sair. Há testes de "pergunta fora da trava" para o Cmd+S, a troca e a nota.
- **Mutações (todas reprovam):**
  - permissão de duplicata vazando;
  - fechar sem salvar tudo;
  - Descartar sem limpar;
  - Adiciona sem validar;
  - tabela de rotação (3);
  - SHA não encadeado;
  - min/max dos índices de caractere;
  - pergunta dentro da trava (Cmd+S, troca, nota);
  - Cancelar na troca virando "troca";
  - linha de base do sublinhado no topo;
  - filtro de página da seleção;
  - texto vazio criando nota;
  - Sair com `terminate:`.
- **Checklist manual** (não marcado; precisa de humano):
  - arrastar com H e U sobre texto: o realce e o sublinhado aparecem no lugar certo, inclusive em página com rotação e zoom diferente de 1;
  - a seleção some com outro clique ou ao trocar de ferramenta;
  - Nota: o campo recebe foco sem clique; texto cria a nota; vazio ou Cancelar não cria;
  - Cmd+S grava e apaga a bolinha; duplicata mostra "Anotar mesmo assim" e Cancelar;
  - botão vermelho, Cmd+W e Cmd+Q com pendências: pergunta; Cancelar mantém; Descartar e Salvar fecham; sem pergunta duplicada;
  - abrir outro PDF com pendências: pergunta antes de trocar.
- **Achados abertos:**
  - Duas colunas: a tolerância de 1000 pt pode pegar a coluna vizinha numa borda vazia. O PDFium escolhe o caractere mais próximo, mas isso não foi testado com fixture.
  - Enquanto o worker grava, o laço de frames espera `e.mu`. Custo de UX conhecido.
  - Fora do macOS, fechar não pergunta, porque a ponte é no-op ali.
  - As cores do realce e do sublinhado foram escolhidas pelo forge, não vêm da spec.

## 2026-12-01 — T053

- **Feito:** T053, o painel de anotações (AC9.4).
  - Coluna lateral de 280 dp, sempre visível com documento aberto. WHY: a spec não pede alternância, e o keymap de 25 ações é fixo (AC9.3).
  - Cada linha mostra "Página N · tipo", o trecho e o comentário em campo separado. Clicar na linha rola até a página.
  - `montaPainel` junta as anotações do arquivo e as pendentes, e reusa `domain.SortPanel` e `PanelExcerpt` (T016).
  - Rotação: `FPDFAnnot_GetRect` devolve o Rect sem rotação, e o AC9.4 ordena em coordenadas rotacionadas. `paraVisual` converte com o MediaBox e o `/Rotate`.
  - O painel lê pelo motor do render (`rend.Faz`), sem abrir um segundo motor.
  - Um contador de geração descarta a leitura de um documento que já foi trocado.
- **Bug da T052 corrigido aqui:** depois do Cmd+S, o motor do render ainda tinha os bytes antigos, e a anotação gravada sumia da tela. Agora, depois de um save bem-sucedido, o documento é recarregado no motor (`recarregaMotor`), com zoom e rolagem mantidos.
- **Deadlock corrigido:** `solta` chamava `rend.Faz` com `e.mu` preso. Um `Abre` na fila do render pede `e.mu`, e cada lado esperava o outro. Os quads agora saem numa goroutine sem trava (`concluiArrasto`), e o resultado é descartado se a geração mudou.
- **Gate novo:** `TestNadaBloqueanteComTravaPresa` (`internal/ui/trava_test.go`) lê o código do pacote com `go/ast`. Ele reprova chamada a `rend.Faz`, `rend.Abre`, `macbridge.Pergunta` ou `PedeTexto` num trecho com `e.mu` preso, direta ou por um método do estado. Negativos plantados (3, todos reprovam):
  - `Faz` sob trava;
  - `concluiArrasto` chamado sob trava, caso transitivo;
  - `Pergunta` sob trava.
- **Mutações do painel (todas reprovam):** sem `SortPanel`; sem a guarda de realce e sublinhado; sem a guarda de quads; sem `paraVisual`; geração sempre aplicada.
- **Checklist manual** (não marcado):
  - página girada a 90 e a 270 graus: a ordem do painel bate com a tela;
  - salvar uma marcação: ela continua na tela e aparece no painel;
  - clicar numa linha rola até a página;
  - PDF sem anotações mostra "Nenhuma anotação neste PDF.";
  - a roda do mouse sobre o painel também rola as páginas, porque o filtro de rolagem não foi restrito à área da página.
- **Achados abertos:**
  - Erro de `SelectionText` vira "Trecho indisponível" sem log por linha.
  - A recarga recusa a troca se o número de páginas mudou, e mantém o motor antigo.

## 2026-12-01 — T054

- **Feito:** T054, a busca na janela (AC3.x e a parte de foco do AC9.3).
  - Estado da busca no pacote `internal/ui/busca`, sem Gio:
    - termo e ocorrências;
    - posição "n de m";
    - próxima e anterior, com volta ao início e ao fim.
  - `busca.Foco(campoAberto)`: com o campo focado, o keymap recebe `FocusTextField`, então H, U e N viram texto e não ferramenta.
  - Janela:
    - Cmd+F abre e foca o campo no topo;
    - Enter busca pelo motor (`rend.Faz` numa goroutine, sem trava, com descarte por geração);
    - Cmd+G e Cmd+Shift+G navegam, também com o campo focado;
    - Esc fecha a busca e limpa o realce.
  - Realce: verde nas ocorrências e laranja na atual. Os Rects do PDFium vêm sem rotação e passam por `QuadDeRect` e `RetanguloTela`, que aplicam zoom e `/Rotate`.
  - Cmd+G com o campo focado foi acrescentado pelo coordenador: o Gio entrega as teclas ao campo, não ao raiz, e o forge tinha deixado como lacuna.
- **Mutações (todas reprovam):**
  - `Proxima` sem volta;
  - `FormasDaBusca` sem rotação;
  - `rend.Faz` sob `e.mu`, pego pelo gate de trava;
  - geração sempre aplicada;
  - Cmd+Shift+G avançando em vez de voltar;
  - G sem Cmd navegando.
- **Checklist manual** (não marcado):
  - Cmd+F mostra e foca o campo;
  - H, U e N digitam no campo;
  - Enter mostra "n de m" ou "nenhuma ocorrência";
  - Cmd+G e Cmd+Shift+G navegam e dão a volta, dentro e fora do campo, e a página da ocorrência atual entra na vista;
  - cores distintas da seleção e do realce, inclusive em página girada a 90 graus;
  - Esc fecha a busca; sem busca aberta, Esc cancela a seleção;
  - trocar de PDF no meio de uma busca não mostra o resultado antigo.
- **Achado aberto:** a vista rola até o topo da página da ocorrência, não até o retângulo. Numa página alta, a ocorrência pode ficar fora da vista.

## 2026-12-01 — T055

- **Feito:** T055, o diálogo de link (AC8.5).
  - Com a ferramenta Seleção, um clique sem arrasto (até 2 pt) sobre um link decide em `decideClique`, que é pura e reusa `domain.DecideAction` e `DisplayURL` da T012:
    - link interno rola até a página, sem pergunta;
    - URI fora da allowlist mostra o aviso "Este link usa um endereço que o OpenLitePDF não abre." e não abre nada;
    - URI permitida pergunta "Abrir link?" com a URL inteira escapada e o host em punycode.
  - `abreLinkURI` revalida `URIAllowed` imediatamente antes de `macbridge.AbreURL` (`NSWorkspace openURL:`) e passa a URL original, nunca a exibida.
  - Coordenadas: o ponto vindo de `paraPt` e o Rect do PDFium estão no mesmo espaço da página sem rotação, então a comparação é direta.
  - A leitura dos links (`rend.Faz`) e as perguntas rodam numa goroutine, sem `e.mu`. A rolagem só acontece se a geração não mudou.
  - Conferido pelo coordenador: um `\n` cru na URL é recusado pela allowlist e aparece escapado como `\u000A`; `%0A` aparece literal. Uma URL não consegue forjar linhas no texto do alerta.
- **Mutações (todas reprovam):** `achaLink` sem `Normalize`; `abreLinkURI` sem revalidar; exibir a URI crua em vez da escapada.
- **Checklist manual** (não marcado):
  - link https mostra o alerta com a URL escapada; Abrir abre o navegador; Cancelar não abre nada;
  - link interno rola sem alerta;
  - `javascript:` ou esquema desconhecido mostra o aviso e não abre;
  - arrastar continua sendo seleção;
  - link em página com `/Rotate` 90 ou 270 reage ao clique no lugar certo;
  - trocar de documento com o alerta aberto não rola o documento novo.
- **Achado aberto:** se o documento for trocado enquanto o alerta de URI está aberto, a confirmação ainda abre a URL do documento antigo. A URL continua validada, então o risco é baixo.

## 2026-12-01 — T056

- **Feito:** T056, desfazer/refazer e o escopo de foco dos atalhos (AC9.1 e AC9.3, sem o Cmd+C, que é da T059). Começou por uma auditoria de cada cláusula do AC contra o teste que a prova. Quatro lacunas foram fechadas.
  - `Editor.Salvar`: um save que grava todas as pendências agora chama `EditStack.Saved()` e zera o ramo de refazer (AC9.1, "salvar zera a pilha"). Antes, Cmd+Shift+Z depois do save trazia de volta uma anotação que já estava no arquivo. O save parcial (duplicata ou erro) mantém o refazer.
  - Teste da tabela de atalhos principais das 25 ações do AC9.3 (`keymap_ac93_test.go`).
  - Com o campo focado, Cmd+Z e Cmd+Shift+Z não chegam ao documento: são `DocumentOnly`, e o teste cobre a cadeia `Foco` até `Resolve`.
  - Análise AST de `window.go`: o ramo de edição de `aplicaAcao` sincroniza a marca de não salvo.
- **Mutações (todas reprovam):**
  - sem `Saved()` no fim do save;
  - Undo sem `DocumentOnly`;
  - sem a sincronia da marca;
  - zoom real fora de Cmd+0.
- **Checklist manual** (não marcado):
  - Cmd+Z e Cmd+Shift+Z desfazem e refazem a anotação, e a bolinha de não salvo acompanha;
  - com o campo de busca focado, Cmd+Z edita o campo e não mexe nas anotações;
  - salvar tudo e depois Cmd+Shift+Z não traz nada de volta;
  - Cmd+Z com um arrasto em curso: conferir na tela, porque o AC não define esse caso.

## 2026-12-01 — T058

- **Feito:** T058, a posição de leitura e a pilha de navegação (AC9.7).
  - `viewer.Posicao` e `AplicaPosicao`: página, rolagem em pt (independe do zoom) e zoom, com clamp da página.
  - Abrir um documento:
    - grava a posição do documento que sai;
    - restaura a posição do que entra (estado corrompido ou ausente = página 1);
    - zera a pilha.
  - Fechar e sair (`encerra`) gravam a posição antes de fechar.
  - I/O em goroutine, fora de `e.mu`. A recarga após o save não empilha nem reseta.
  - Saltos por busca, link e painel passam por um ponto único, `saltaParaLocked`, que empilha a posição anterior. Um salto para a mesma posição não empilha.
  - Cmd+[ volta para a posição exata e Cmd+] avança. Um salto novo apaga o ramo de avançar.
  - `domain` navstack: o zoom aceito passou de 0,1–8 para 0,25–4, igual à tela. Antes, a posição guardada aceitava um zoom que a tela não alcança.
- **Gate de trava ampliado** pelo coordenador. O forge achou o ponto cego: `TestNadaBloqueanteComTravaPresa` só olhava `e.mu.Lock()` no corpo de cima da função, e o Lock dentro de um `if` em `aplicaAcao` passava sem checagem.
  - Agora o gate desce em if, for, switch, select e blocos.
  - I/O de disco também conta como chamada bloqueante: `e.leitura.Put`, `e.leitura.Get` e `store.Canonical`.
  - Negativos plantados, os dois reprovam: `Pergunta` sob o Lock dentro do `if`, que a versão antiga deixava passar; e `Faz` transitivo via `voltaOuAvancaLocked`.
- **Mutações do forge (todas reprovam):**
  - salto sem `Jump`;
  - salto para a mesma posição empilhando;
  - gravação desligada;
  - rolagem em dp;
  - página sem clamp;
  - voltar sem aplicar a posição;
  - zoom 0,1–8;
  - estado com modo 0644.
- **Nota:** o "fixtures-check: FALHA hostile-hidden-dup.pdf" que aparece no log do `make ci` é a saída do `fixtures-negative`, que roda o check contra uma cópia com 1 byte trocado. O check real logo acima diz "ok (14 fixtures)". Não é regressão.
- **Checklist manual** (não marcado):
  - fechar e reabrir o documento volta à mesma página e zoom;
  - Cmd+[ e Cmd+] depois de um salto por busca, link e painel;
  - trocar de documento e voltar ao primeiro restaura a posição.
- **Achados abertos:**
  - Não há sumário (bookmarks) na UI da v0.1. Quando existir, o salto deve passar por `saltaParaLocked`.
  - A posição não é gravada durante a rolagem, só ao trocar de documento, fechar ou sair. Um crash perde a posição da sessão.
  - O estado habilitado de Voltar e Avançar no menu nativo não acompanha a pilha.

## 2026-12-01 — T059

- **Feito:** T059, Cmd+C copia a Seleção (AC9.8, AC9.3).
  - `domain.TextoParaCopiar`: passa o texto por `Sanitize` multilinha e recusa texto vazio depois do TrimSpace.
  - `ui.decideCopia` é a decisão pura: sem seleção não faz nada; erro do motor ou texto vazio mostra aviso; texto válido vai para o clipboard.
  - `copiaSelecao` lê `SelectionText` numa goroutine via `rend.Faz`, fora de `e.mu`, e só aplica se a geração não mudou.
  - O layout grava `clipboard.WriteCmd` no frame seguinte, também fora da trava.
  - Sem texto recuperável (página escaneada), aviso `copia_sem_texto` e o clipboard fica intacto.
  - Com o campo de busca focado, Cmd+C copia o campo (ação DocumentOnly não dispara).
- **AC para teste:**
  - AC9.8 texto e quebra de linha: `domain/copia_test.go`, `ui/copia_test.go`;
  - AC9.8 sem texto e clipboard intacto: `ui/copia_test.go`;
  - AC9.3 foco em campo: keymap DocumentOnly, já coberto por `keymap_ac93_test.go`.
- **Mutações (todas reprovam):** checagem de TrimSpace desligada; ramo de erro removido.
- **Checklist manual** (não marcado):
  - Cmd+C e colar no Obsidian dá texto puro;
  - página escaneada mostra o aviso e o clipboard não muda;
  - Cmd+C com o campo de busca focado copia o campo.
- **Achados abertos:**
  - A quebra de linha do AC9.8(a) é testada com PDF sintético, não com basic.pdf; trocar a fixture mexe em goldens, que precisam de olho humano.
  - O menu Editar > Copiar com o campo de busca aberto não faz nada; só a tecla Cmd+C copia o campo.
  - Erro do motor e texto vazio mostram o mesmo aviso.

## 2026-12-01 — T060

- **Feito:** T060, Cmd+P imprime por raster do motor (AC8.7, ADR 0008).
  - Decisão pura `decidePrint` e fluxo `fluxoImprime` com portas: com alteração pendente, a pergunta "Salvar e imprimir" / "Cancelar" vem antes de qualquer página; o painel só abre depois do save, e o motor é recarregado antes (senão o papel perderia as anotações gravadas).
  - Save por `gravaPendentes`, que serve Cmd+S e Cmd+P. Devolve também se o arquivo ficou limpo: duplicata cancelada não conta como salva.
  - Ponte: `NSPrintOperation` com `GioImpressaoView` (knowsPageRange, rectForPage, drawRect). O raster vem do Go por `gioPrintaPagina`, copiado para memória C e liberado pelo CGDataProvider.
  - Go valida o índice que vem do C, o tamanho de página e o tamanho do raster antes de cruzar a fronteira.
  - Render com `Print: true`, `Annotations: true` e `PrintDPI`; o teto de 64 MP e o prazo de 5 s já estão no motor.
  - `ActPrint` roteado para `tentaImprimir` em `aplicaAcao`, sem ação nova no keymap.
- **Gate de trava:** `macbridge.Imprime` e `e.impressora` entram em `primitivasBloqueantes`.
- **AC8.7(a):** `TestPrintBasicP1Tamanho` (300 dpi), `TestPrintGiganteReduzDentroDoTeto` (64 MP) e `TestRenderFlags` (ANNOT|PRINTING, unitário sobre a função que o RenderPage chama).
- **AC8.7(b):** `TestDecidePrint`, `TestFluxoImprimeCancelar`, `TestFluxoImprimeSalvaAntesDoPainel`, `TestFluxoImprimeFalhaDoSaveNaoImprime`, `TestFluxoImprimeLimpoNaoPergunta`.
- **Mutantes (reprovam):** M1 decisão sempre direta; M2 painel antes do save; M3 Cancelar ignorado; M4 falha do save ignorada; M5 rotação sem troca; M6 página zero aceita; M7 tamanho sem teto; M8 buffer maior aceito; M10 página vazia aceita; G1 e G2 (chamada de impressão sob trava, reprovadas pelo gate).
- **Mutante sobrevivente:** o teto de área em `rasterValido` (M9). A checagem de comprimento do buffer já recusa o caso que o teto cobriria; a checagem fica como defesa contra overflow, sem teste que a distinga.
- **Checklist manual (AC8.7c)** (não marcado):
  - Cmd+P abre o painel nativo;
  - intervalo de páginas e "Salvar como PDF" funcionam;
  - anotações salvas aparecem no papel;
  - com alteração não salva, a pergunta aparece e Cancelar não imprime nada.
- **Achados abertos:**
  - Cada página é renderizada a cada `drawRect`, sem cache entre prévias. Medir o tempo por página no M5 (ADR 0008 revisa acima de 2 s).
  - `C.CBytes` copia até 256 MB por página de 64 MP, então o pico transitório dobra. Medir.
  - Falha de render vira página em branco com aviso depois do painel, não antes.
  - A checagem de geração da `desenha` e o `TryLock` não têm teste unitário; ficam pela revisão e pelo checklist.
  - O estado habilitado de Imprimir no menu não reflete o documento aberto.

## 2026-12-01 — T057

- **Feito:** T057, aparência, indicador de carregamento e Reduzir movimento (AC9.2, AC9.6).
  - Gio v0.10.3 não expõe claro/escuro em `app.Config`; a leitura vem da ponte. `Escuro()` lê `AppleInterfaceStyle` do NSUserDefaults e `ReduzMovimento()` lê `accessibilityDisplayShouldReduceMotion` do NSWorkspace. Nenhuma das duas faz dispatch_sync.
  - `observaAparencia` roda numa goroutine e relê as duas preferências a cada 1 s; guarda em atômicos e pede redesenho só quando muda.
  - `paletaPara(escuro bool)` é a única fonte das cores de chrome (fundo, painel, texto, página pendente, indicador). O tema do Gio recebe as mesmas cores.
  - A imagem da página não recebe tinta: o ColorOp só vai para o retângulo pendente. O golden de AC1.2 não foi tocado.
  - `deveMostrarCarregando(inicio, agora, pendente)` com `limiarCarregando` = 200 ms. Antes do limiar, a página pendente pede redesenho em `instanteDoLimiar` via `op.InvalidateCmd`, então o indicador aparece sem evento do usuário.
  - `UsaAnimacao(reduzMovimento)` é o ponto de decisão. Rolagem e zoom hoje não têm animação, então nada é animado de fato.
- **AC9.2:** n/total (`m.Indicador()`, rodapé) e marca de não salvo (`setDocumentEdited:`, `SetEdited`) já existiam; verificados pela leitura do código, sem mudança. Só o indicador de carregamento é novo.
- **AC -> teste:**
  - AC9.6 claro e escuro diferentes, página pendente clara inalterada: `TestPaletaParaClaroEEscuro`;
  - AC9.2 limiar, pendente, página pronta, início zero: `TestDeveMostrarCarregando`;
  - AC9.2 agendamento no limiar: `TestInstanteDoLimiarEAgendado`;
  - AC9.6 Reduzir movimento: `TestUsaAnimacao`.
- **Gate de trava:** `TestNadaBloqueanteComTravaPresa` verde. Nenhuma chamada nova de ponte entrou no `e.mu`; as leituras novas não bloqueiam o laço e não entraram na lista.
- **Mutantes (todos reprovam, restaurado por cópia):** M1 escuro cai no claro; M2 pendente ignorado; M3 limiar estrito (`>` em vez de `>=`); M4 animação sempre; M5 agendamento no início; M6 cor da página pendente alterada no claro.
- **Gates:** `make lint` exit 0 (0 issues); `make ci` exit 0 (a linha `fixtures-check` Error 1 é o negativo esperado de `fixtures-negative`); `make integration` em execução no fechamento (ver resultado abaixo).
- **Checklist manual** (não marcado):
  - trocar o modo do sistema e ver a janela mudar sem mexer no mouse, em até 1 s;
  - com página grande (render > 200 ms), ver o indicador aparecer e sumir ao chegar a página;
  - ligar "Reduzir movimento" e confirmar que não há animação (hoje não há, então o item só vale quando a animação existir);
  - n/total e marca de não salvo continuam aparecendo nos dois modos.
- **Achados abertos:**
  - Polling de 1 s em vez de notificação (`AppleInterfaceThemeChangedNotification`): troca de tema demora até 1 s. A notificação exigiria bloco Objective-C exportado.
  - Seleção, busca e destaques usam as cores de `corDaForma`, que não mudam com o tema. Os overlays são semitransparentes e leem bem nos dois modos, mas não passam pela paleta.
  - Indicador de carregamento fica para sempre se o render falhar sem devolver a página. Falta tratar o erro do motor como pronto-com-falha.
  - Sem teste unitário da cor de imagem sem tinta nem da limpeza de `carregando` no quadro; ficam pela revisão e pelo checklist.
  - NSWorkspace é lido fora da main thread. A documentação não garante isso para todos os acessores; a leitura é só de propriedade.
  - Fora do macOS, `GOOS=linux go vet` não roda por causa de `gioui.org/internal/vk` (dependência do Gio sem cgo), não por este código.
- **Revisão do coordenador:**
  - Bug corrigido em `desenhaPaginas`: o `PaintOp` da página vinha depois de `desenhaCarregando`, então, passado o limiar de 200 ms, a página inteira saía na cor do indicador. Agora o fundo é pintado antes do indicador.
  - Flake de tempo em `make integration`: na primeira rodada falharam `TestPerfRenderPagina1/AC1.3-frio` (mediana de 1,76 s, limite de 1,5 s) e `TestHygieneAC61FixturesHostisBinario/hostile-bomb.pdf_search` (enumeração passou do prazo de 5 s, em vez de erro de malformado). A segunda rodada passou sem mudança de código. Os dois testes ficam perto do limite com a máquina carregada; vale revisar na Fase 8 (T090).

## 2026-12-01 — T090

- **Feito (parcial):** T090 segue `[ ]`. A parte que depende de T008 (`annots-preview.pdf`) não foi feita.
  - Fuzz nativo do Go, 8 alvos, cada um com seeds hostis em `f.Add` e invariantes que checam o efeito, não só ausência de panic:
    - `edicao.FuzzPaginaIdaEVolta`: paraTela inverte paraPt para qualquer caixa finita e qualquer /Rotate; zoom escala o par.
    - `edicao.FuzzClampPonto`: resultado finito e dentro da caixa, inclusive com NaN e Inf na entrada.
    - `domain.FuzzURIAllowed`: só mailto, http e https; sem espaço, controle ou byte UTF-8 inválido; DisplayURL sem caractere invisível ou bidi cru.
    - `domain.FuzzSanitize`: sem controle nem bidi; SingleLine sem quebra nem tab; idempotente; TextoParaCopiar igual ao Sanitize MultiLine.
    - `domain.FuzzParseQuads`: sem NaN, Inf, contagem errada nem ponto fora do MediaBox; MediaBox infinito também coberto por seed.
    - `engine.FuzzAnnotVisible`: bits Invisible, Hidden e NoView, /OC, /CA abaixo de 0,1 e Rect de área não positiva sempre dão invisível; Visible true exige aparência visível.
    - `store.FuzzCanonical`: absoluto, arquivo regular, sem NUL, sem symlink no resultado, idempotente. Roda num TempDir com t.Chdir.
    - `cli.FuzzOpenRegular`: o que abre é arquivo regular; pasta sai como erro de uso (ExitUsage).
  - Alvo `make fuzz` no Makefile, `FUZZTIME := 10s`, um `go test -fuzz` por alvo. Fora do `ci`: medido 89,85 s no total, acima do limite de 60 s.
- **Bugs achados e corrigidos** (corpus de reprodução em `testdata/fuzz/`):
  1. `edicao.clamp` e `ClampPonto` devolviam NaN, porque NaN não passa em `<` nem `>`. Correção: NaN vai para a borda inferior da caixa. Corpus: `internal/ui/edicao/testdata/fuzz/FuzzClampPonto/bug-nan-x` e `bug-nan-y`.
  2. `engine.AnnotInfo.Visible` contava como visível /CA NaN e Rect com área NaN. Correção: a regra vira a negação de `>=` e `> 0`, então NaN cai em invisível. Corpus: `internal/engine/testdata/fuzz/FuzzAnnotVisible/bug-nan-ca` e `bug-nan-rect`.
  3. Preventivo, não achado por fuzz: `edicao.Localiza` deixava passar clique com x, y ou esquerda não finitos, com `ok = true` e ponto NaN. Correção: guarda `finitos` no início. Sem teste dedicado (ver achados abertos).
- **Mutantes** (cada um restaurado por cópia `.bak`, conferido com `filecmp`):
  - M1 paraTela rotação 90 trocada: FuzzPaginaIdaEVolta reprovou (seed#1).
  - M2 ClampPonto com teto Y1+1: FuzzClampPonto reprovou (seed#0).
  - M3 isCleanURI sem controle: FuzzURIAllowed reprovou (seed#16).
  - M4 Sanitize sem bidi: FuzzSanitize reprovou (seed#3).
  - M5 finitude de checkQuads desligada: FuzzParseQuads reprovou (seed#4, MediaBox infinito).
  - M6 volta ao `CA < 0.1` (bug 2): FuzzAnnotVisible reprovou (seed#8).
  - M7 Canonical sem EvalSymlinks: FuzzCanonical reprovou (seed#0).
  - M8 openRegular sem checar IsRegular (`&& false`): FuzzOpenRegular reprovou (seed#1, pasta). A primeira tentativa, `if false`, quebrou a compilação (fi sem uso) e não provava nada; foi refeita.
- **Fuzz real (10 s por alvo):** nenhum caso novo além dos seeds, em ~4 milhões de execuções nos alvos de geometria e ~1 milhão nos de texto e URL.
- **Gates:**
  - `make lint`: exit 0 (0 issues).
  - `make ci`: exit 0. Os FALHA da saída são dos negativos esperados: size-negative, notice-negative, fixtures-negative, signed-negative, app-negative.
  - `make integration`, rodada 1: exit 2. Falharam `TestPerfRenderPagina1/AC1.3-frio` (mediana 2,08 s, limite 1,5 s; flake conhecido) e `TestSaveIntegracaoWorkerMortoNoMeio` (o kill caiu em 3,18 s, depois da pausa; flake não listado, de temporização).
  - `make integration`, rodada 2: exit 0, todos os pacotes ok (cli 143,9 s, store 77,3 s).
  - `make perf`: exit 0 (cli 6,8 s).
  - Nenhum limiar foi afrouxado.
- **Checklist manual:** nada novo nesta entrega.
- **Achados abertos:**
  - T008 pendente: o caso de integração com `annots-preview.pdf` não existe. T090 segue `[ ]`. Não criei fixture nem toquei `testdata/golden`.
  - `edicao.Localiza` com a guarda NaN não tem teste unitário. Falta um caso com NaN em x, y ou esquerda.
  - Não fuzzei `renderFlags` (pdfium, `ANNOT`/`PRINTING`) nem o comportamento de Hidden no PDFium. A decisão Hidden está coberta só em `Visible`.
  - `store.Canonical` não tem invariante de escape: ele resolve o caminho, não limita a raiz. Não há raiz para checar.
  - FuzzURIAllowed e FuzzParseQuads mostraram "0/sec" por alguns segundos no fim do run. Não virou hang, mas vale observar se reaparece em run longo.
  - Flake de temporização novo em `make integration`: `TestSaveIntegracaoWorkerMortoNoMeio`, observado uma vez em duas rodadas. Os dois flakes ficam perto do limite sob carga; não afrouxei nenhum.
- **Revisão do coordenador:** o achado "Localiza sem teste" foi fechado com `TestLocalizaRecusaCliqueNaoFinito` (NaN e Inf em x, y e esquerda). Negativo plantado: guarda de finitos desligada, o teste reprova com `Localiza([NaN 20 0]) = pág 1, {NaN 280}, ok true`.

## 2026-12-02 — T091 (auditoria do shield, lote 1 de correções)

- **Auditoria:** duas passadas do shield, só leitura. Nenhum BLOCKER (perda de dado, execução de código, esquema de URL proibido aberto, crash com PDF hostil). `go vet` limpo e `go test -race` verde em ui, domain e store, rodados pelo coordenador porque o hook do shield bloqueia o binário `go`.
- **Corrigido neste lote:**
  - F-02 impressão: a view nascia com frame zero e desenhava em `bounds`, o que pode dar páginas em branco. Agora `apilhaPaginas` (Go) empilha as páginas, a view tem frame com todas e `drawRect` desenha em `rectForPage:`. Teste `TestApilhaPaginas`; mutante Y fixo em 0 reprova. O efeito no AppKit real fica no checklist manual.
  - F-03 link: `confirmaLink` confere a geração depois de ler os links e de novo depois da pergunta; documento trocado = clique descartado. Teste `TestConfirmaLinkDescartaTrocaDeDocumento`; mutante sem a segunda checagem reprova.
  - F-05 save: falha do fsync do diretório depois do rename devolve o `Result` com o SHA novo junto com `ErrSyncDiretorio`; o adaptador da UI guarda o SHA e só loga. Antes, todo save seguinte reprovava com `ErrDiskChanged`. Teste `TestSaveFalhaDoSyncDoDiretorioDevolveSHANovo`; mutante `return Result{}` reprova.
  - F-08 URI: `URIAllowed` recusa acima de 2048 bytes. Teste 2048 aceita, 2049 recusa; mutante sem teto reprova.
  - F-06/F-07 parcial: `ponte_impressao.m` ganhou `@autoreleasepool`, release da view e do `NSPrintInfo` copiado (o projeto compila sem ARC) e título nulo vira `@""`.
- **Gates:** `make lint` 0, `make ci` 0, `make integration` 0, `go test -race` ui e store verdes.
- **Em aberto (próximo lote):**
  - F-01 (MEDIUM): `e.mu` fica presa durante todo o save (`travado(func(){ ed.Salvar(...) })`), então a janela congela; o gate de trava não vê porque não analisa closures nem funções livres.
  - F-04 (MEDIUM): `OpenDocument` e `PageInfo` rodam sem o prazo de 5 s.
  - F-06/F-07 resto: `ponte_aparencia.m` e `ponte_darwin.m` sem `@autoreleasepool` e sem checagem de nil em `stringWithUTF8String`.
  - Segunda passada: F-11 sandbox com `(allow default)` e mach-lookup e signal abertos; F-12 reescrita aceita qualquer saída não vazia do worker; F-14 sem teto de tamanho do temporário em produção; F-17 texto de erro chega ao NSAlert sem `Sanitize`; F-15 ambiente inteiro vai ao worker; F-18 a F-21 menores; F-22 pin do wasm só checado com `-tags integration`.
  - Ramo novo de `gravacao.go` (ErrSyncDiretorio) sem teste unitário.

## 2026-12-02 — T091 (lote 2 de correções; fecha a T091)

- **Corrigido neste lote** (cada item com negativo plantado ou mutante, restaurado por cópia):
  - F-01 (MEDIUM): o save sai de baixo de `e.mu`. `edicao.Editor` ganhou `IniciaSalvar` / `RegistraSalvar` / `Confirma`; `salvaComConfirmacao` trava só para ler e registrar, e `g.Grava` roda solto. Durante a gravação, Desfaz/Refaz/Descartar recusam com `ErrSalvandoEmAndamento`; pendência que mudou no meio dá `ErrPendenciaMudou`. O gate `trava_test.go` passou a seguir closures e funções livres e ganhou `g.Grava`, `store.Save`, `ed.Salvar`, `ed.ConfirmaDuplicata` e `ChooseFile`. Três mutantes reprovaram.
  - F-04 (MEDIUM): `OpenDocument`, `PageCount` e `PageInfo` rodam sob `prazoCarga` (5 s, derruba a instância, `ErrRenderTimeout`). Mutante "AfterFunc sem cancel" reprova `TestRodaComPrazoDerrubaInstancia`.
  - F-06/F-07: `@autoreleasepool` em todas as funções `ponte_*`, `gioTexto` (NULL ou UTF-8 inválido vira `@""`), releases MRC de NSAlert, NSTextField, NSMenuItem e view. Só compilado; sem teste em execução.
  - F-11: perfil do sandbox ganhou `(deny mach-lookup)`, `(deny iokit-open)` e `(deny signal)` + `(allow signal (target self))`. Medido: `(deny signal (target others))` sozinho NÃO barrava o kill ao pai neste macOS; a forma geral com exceção de self barra. `TestSandbox_SinalAoPaiNegado` exige exit 0 da sonda; o negativo plantado (perfil sem as regras de sinal) dá breach 97.
  - F-12/F-13: `store.Saver.Verify` reabre original e temporário com o PDFium antes do rename: mesmas páginas e exatamente +1 anotação na página do pedido, nos dois ramos. Mutante `+1` para `+0` reprova 4 testes. `TestProductionSaverLigaVerificacao` (novo, do coordenador) prova que o Saver de produção liga o Verify; apagar a linha reprova.
  - F-14: em produção o temporário tem teto `2 × original + 64 MiB` (`limiteTemporario`); o gancho de teste continua mandando quando ligado.
  - F-15: o worker herda só `PATH`, `HOME`, `TMPDIR`, `PWD`, `__CF_USER_TEXT_ENCODING` e um `GOMEMLIMIT`. PWD e a variável do CoreFoundation entraram por medida (sem elas o worker morre sob o sandbox). Sob a tag integration o seam `prefixoEnvDeTeste` deixa passar `OLP_TEST_*`: a primeira versão da allowlist apagava os ganchos dos testes de sandbox e derrubou 7 testes de writer e 4 de store/cli; o coordenador achou e corrigiu.
  - F-17: `textoErro` passa causa e próximo passo por `Sanitize(SingleLine)` e corta em 300 runes.
  - F-18: `info` do CLI sanitiza título de sumário e subtipo de anotação.
  - F-19: `Sanitize` trata U+2028/2029 como quebra e remove U+200B, U+200C, U+2060, U+FEFF, U+FFF9–FFFB e as tags E0000–E007F. U+200D (ZWJ) fica, porque o teste commitado de emoji exige.
  - F-20: detalhe de erro do worker cortado em 200 runes depois do Sanitize.
  - F-21: `ps` por caminho absoluto (`/bin/ps`).
  - F-22: `TestWasmPinSemTag` confere o hash do `pdfium.wasm` sem a tag integration (pula se o módulo não estiver no cache), com negativo.
- **Gates:** `make lint` 0 (0 issues); `make ci` 0 (os FALHA são dos negativos; o bidi-check pegou um U+202E cru num comentário de teste, trocado pelo escape); `make integration` 0 na primeira rodada; `go test -race` em ui, store e writer verde.
- **Checklist manual (humano):** impressão real (F-02), alerta com caminho hostil e menus da ponte ObjC (F-06/F-07) rodando no app.
- **Em aberto (não bloqueante):**
  - `PageInfo` ainda chama `PageCount` a cada página para checar limite; guardar a contagem ao abrir muda o contrato do Engine. Decisão pendente.
  - `AbreURL` segue sem devolver sucesso ao Go; exige mudar `ponte_outros.go`.
  - `PATH` e `HOME` na allowlist porque `TestWorkerEnv_UmSoGOMEMLIMIT` (commitado) exige; tirar pede sentinela humano.
  - `iokit-open` negado sem medida isolada (os testes de sandbox e supervisor passam com ele).
  - Mutante de F-14 não rodado. Gate de trava não lista `ed.Responde`; hoje é seguro porque `podeTrocar` manda Salvar por `salvaComConfirmacao` e só Descartar/Cancelar chegam a `Responde`.
  - Itens de lotes anteriores seguem: M9 vivo, ramo `ErrSyncDiretorio` de `gravacao.go` sem teste unitário.
- **T091:** marcada `[x]`. As duas passadas do shield não acharam BLOCKER, e todos os MEDIUM foram corrigidos; o que sobra acima é LOW ou decisão de contrato.

## 2026-12-02 — T092 (verify-report, parte automática)

- **Entregue:** `docs/verify-report.md`. Tabela dos 63 AC do spec, cada um com teste ou gate citado e status: 41 automático PASS, 20 parcial, 2 manual pendente (AC8.1, AC8.2), 0 não coberto.
- **Conferência do coordenador:** os 160 nomes de função de teste citados existem (`^func Nome(` em internal, cmd, tools, testdata/gen); os 63 AC aparecem; nenhum item humano marcado `[x]`. Caminhos de log da sessão foram tirados do documento.
- **Medido hoje** (`go test -v -tags integration -run Perf ./internal/cli/`, exit 0): quente mediana 94 ms, frio mediana 606 ms, RSS pág. 1 79,5 MiB, pico 300 pág. 465,9 MiB (no filho do teste, não no binário). `make size` 33.553.026 bytes; `make app` e negativos exit 0. Lote de 347 subtestes nomeados com `-tags integration`: 0 FAIL, 0 SKIP.
- **Checklist manual (humano), no verify-report seção 3:** US8, US9, RSS rolando documento grande na UI (AC1.6), impressão real e ponte ObjC (T091 F-02, F-06/F-07), tabela openlitepdf × Foxit (frio, quente, primeira página, percorrer, RSS após fechar).
- **Em aberto:** AC1.4 com PDF real (`OLP_REAL_PDF`) não medido hoje; T008 bloqueia AC5.1/AC5.2 e o golden de T027; alguns casos finos (AC6.7 espaço/tab em URI, AC9.4 desempate do painel, exit codes de AC6.4/AC6.10/AC7.4) passaram mas o relatório não afirma o caso exato; AC1.3-frio e AC4.11 têm histórico de flake.
- **T092:** segue `[ ]` com nota de parcial até o humano preencher os checklists.

## 2026-12-02 — Pendências pequenas pós-T091

- **ErrSyncDiretorio na UI:** `gravacao.Adaptador` ganhou o seam não exportado `salva`. `TestSyncDiretorioGuardaSHANovo` prova que o SHA novo é guardado, o erro vira log e o próximo save usa o SHA novo. Mutante "ramo desligado" reprova.
- **F-14:** mutantes "produção devolve 0" e "sem a folga de 64 MiB" reprovam os testes de `teto_temporario_test.go`. Nenhum reforço preciso.
- **Imprimir sem documento:** já era no-op (`tentaImprimir` sai com documento nil). `TestImprimeSemDocumentoEhNoOp` trava isso. Mutante só no guard de `tentaImprimir` sobrevive por ser equivalente (`imprimeSalvo` tem guard próprio); tirando os dois, reprova. O item de menu continua habilitado: desabilitar exige `validateMenuItem` na ponte ObjC.
- **Indicador de carregando eterno:** `render.Renderer` marca a página em `falhou` quando o render dá erro com o contexto vivo; `Imagem` não pede de novo e `Falhou` avisa a janela. `atualizaCarregando` (função pura) tira a chave do mapa em imagem pronta ou falha; a página que falhou fica só com o fundo. Troca de documento zera as marcas. Três mutantes reprovam.
- **Mudança de comportamento:** página com erro do motor, inclusive `ErrRenderTimeout`, não é mais pedida a cada quadro. Antes um PDF hostil fazia o motor tentar 5 s por quadro sem fim. Volta a tentar com outro zoom ou ao reabrir o documento.
- **Correção no verify-report:** o commit `b63b431` levou um U+202E cru e o `make ci` (bidi-check) reprovou; trocado por texto. Eu não tinha rodado `make ci` antes daquele commit.
- **Gates:** `make lint` 0; `make ci` 0; `make integration` 0; `go test -race ./internal/ui/... ./internal/writer/...` verde.
- **Em aberto:** item de menu Imprimir habilitado sem documento (ObjC); sem estado visual de erro por página; o ramo `ctx.Err() == nil` do render sem teste próprio.

## 2026-12-02 — Menu Imprimir apagado sem documento

- **Pedido do humano:** desabilitar Imprimir quando não há documento aberto.
- **Como:** `GioPonteAlvo` ganhou `validateMenuItem:` (ObjC). Para itens de ação ele pergunta ao Go pelo export `gioPonteHabilitada`, que delega à regra pura `macbridge.AcaoHabilitada` (callback nil = item ativo, o comportamento anterior). A janela liga `Callbacks.Habilitada` a `acaoHabilitada(a, e.temDocumento.Load())`: só `ActPrint` apaga sem documento. `temDocumento` é atômico porque o AppKit pergunta da main thread, que não pode esperar `e.mu`. Item cinza também bloqueia o Cmd+P no AppKit.
- **Testes:** `TestAcaoHabilitada` (macbridge), `TestAcaoHabilitadaImprimirPedeDocumento` e `TestCallbacksHabilitadaSegueDocumento` (ui). Mutantes reprovados: regra devolve true sempre; `callbacksMac` sem `Habilitada`; `AcaoHabilitada` ignora o callback.
- **Gates:** `make lint` 0, `make ci` 0, `make integration` 0, `go test -race ./internal/ui/...` verde.
- **Checklist manual (humano):** abrir o app sem documento e ver Arquivo > Imprimir cinza e Cmd+P sem efeito; abrir um PDF e ver o item ativo. O caminho ObjC só foi compilado.

## 2026-12-02 — Pendências da noite (autorizadas pelo humano)

- **Gate novo `fmt-check`** (no `make ci`): `gofmt -l` sobre todo `.go` versionado ou novo, fora `spike/` e `third_party/`, inclusive `_test.go`. Fecha o buraco "lint não pega gofmt em teste"; antes só o pre-commit pegava. Negativo plantado `fmt-negative`: um `_test.go` mal formatado reprova e o arquivo é citado.
- **Render cancelado não vira falha:** `TestRenderCanceladoNaoViraFalha` (ui/render). Mutante "marca sempre" reprova.
- **M9 morto:** `TestRasterValidoRecusaAreaAcimaDoTeto` (raster 16000×4001, acima de 64 MP com cada lado dentro do limite e buffer de tamanho exato). Mutante "sem teto de área" reprova. M9 sai da lista de mutantes vivos.
- **Contagem de páginas em cache no Engine:** `openDoc` conta uma vez e guarda; `PageCount` lê o cache e roda `CheckPageCount` a cada chamada; `closeDoc`, `dropInstance` e `Close` invalidam. `PageInfo` de N páginas deixa de fazer N chamadas a `FPDF_GetPageCount`. Testes de integração: `TestPageInfoNaoVoltaAoMotorDepoisDoOpen`, `TestContagemDepoisDeRecargaContinuaCerta`, `TestContagemTrocaComOOpenDeOutroDocumento`. Mutante "PageInfo volta ao motor" reprova. Mutante do coordenador "sem invalidação" sobreviveu: `openDoc` sempre reconta, então a invalidação só importa se a recontagem falhar, caso que o motor real não produz. Por isso `openDoc` agora zera `pagesOK` antes de contar; nenhum caminho guarda a contagem do documento anterior.
- **Não feito:** `AbreURL` devolver bool. Mudar a assinatura muda o tipo de `abreURLFn`, e `window_link_gen_test.go` e `link_test.go` (commitados) atribuem `func(string)`. Editar esses testes pede o sentinela humano do hook `guard-test-edit`. A ponte ObjC já devolve 1/0.
- **Gates:** `make lint` 0; `make ci` 0 (com `fmt-check` e `fmt-negative`); `make integration` 0; `go test -race ./internal/ui/... ./internal/engine/...` verde.

## 2026-12-03 — Polimento de UI e impressão (pendências baixas)

- **Página com render que falhou:** deixa de ficar só com o fundo. `estadoPagina(pronta, falhou, mostrarCarregando)` (função pura, `internal/ui/pagina_estado.go`) escolhe imagem, carregando, falhou ou vazio; na falha a janela mostra `pagina_falhou` ("Não foi possível mostrar esta página.") centralizado na cor de texto da paleta. Testes `TestEstadoPagina` e `TestPaginaFalhouNoCatalogo`; mutante "falhou vira carregando" reprova.
- **Overlays e tema: fechado sem mudança.** O forge passou as cores de seleção, realce, busca etc. pela paleta e, para passar num teste de contraste contra `pal.Pagina`, escureceu as cores do tema claro. O coordenador reverteu: os overlays pintam sobre o pixel do PDF, que não muda com o tema (AC9.6), então cor fixa é o certo, e o critério de contraste media contra o fundo errado. Mudar a aparência do tema claro não foi pedido.
- **Tema claro/escuro por notificação:** `ponte_aparencia.m` registra (uma vez, `dispatch_once`) observadores de `AppleInterfaceThemeChangedNotification` e `NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification`; o export `gioPonteAparenciaMudou` sinaliza um canal Go de buffer 1 sem bloquear. `laçoAparencia` relê na notificação e num tique de segurança de 30 s (antes: polling de 1 s). Quatro testes do laço; mutante do coordenador "laço não ouve o canal" no arquivo real reprova `TestLacoAparenciaSinalAplicaSemEsperarTique`. O lado ObjC só compilou. `observaAparencia` usa `context.Background()` porque a janela ainda não tem contexto de saída.
- **Prévia de impressão com cache:** `executaImpressao` guarda os rasters da operação num LRU de 256 MiB (chave página + escala; raster maior que o orçamento não entra) e esvazia ao terminar. Rolar a prévia não re-renderiza. Seis testes; mutantes "cache desligado" e "sem Esvazia" reprovam.
- **C.CBytes (pico Go + C): não feito, de propósito.** O `CGImage` pode ser retido pelo Quartz depois que o `drawRect` retorna, então passar ponteiro Go violaria a regra do cgo. Opções (motor rasterizar em buffer C, ou cache guardar a cópia C) mudam contrato de memória; pedem decisão humana e shield.
- **Gates:** `make lint` 0; `make ci` 0; `make integration` 0; `go test -race ./internal/ui/...` verde.
- **Checklist manual (humano):** ver o aviso de página com falha; trocar o tema do sistema com o app aberto e ver a mudança na hora; rolar a prévia de impressão.

## 2026-12-09 — Sandbox no macOS 27.2.1 e seis AC parciais fechados

- **Save quebrado por arquivo de log do sistema (correção de causa após shield):** todo save pelo worker falhava (`worker morto pelo sinal killed`), inclusive `TestSupervisor_Feliz` no HEAD. Log do kernel: `deny file-read-data /Library/Preferences/Logging/com.apple.diagnosticd.filter.plist`. A primeira atribuição ao macOS 27.2.1 estava errada: o 27.2.1 foi instalado em 2026-11-12 e a suíte passou até 12-03. O plist nasceu em 2026-12-03 10:11, criado pelo diagnosticd quando um filtro de log foi ligado, e a libsystem só o lê quando ele existe. Qualquer usuário com esse arquivo perderia todo save. Correção em duas camadas: (1) `OS_ACTIVITY_MODE=disable` fixo no ambiente do worker (`workerEnv`), que evita a leitura; (2) `literal` só desse arquivo na allowlist de `profile.go`, porque a variável é comportamento não documentado. Medido com mutantes: sem as duas, `TestSupervisor_Feliz` reprova; com só uma delas, passa. `TestSandbox_LeituraVizinhaDoPlistDeLog` (novo) reprova se o literal virar `subpath`; `TestWorkerEnv_DesligaLogDoSistema` (novo) reprova sem a variável. Revisão shield: ACEITAR COM AJUSTE; ajustes feitos (causa corrigida, negativo de caminho vizinho, medida da alternativa por env). O plist é root:wheel 644, 92 bytes, só nome de subsistema e máscara. Emenda 2 da ADR 0006 aprovada pelo humano em 2026-12-09.
- **AC4.9:** `TestAnnotateInfNaoChamaSave` (+Inf e -Inf). Mutantes reprovados: finitude só com NaN (forge); `IsInf(v, 1)` (coordenador, reprova os casos de -Inf).
- **AC7.4:** `TestWorkerDiretoBinarioReal`, binário real. Mutante do coordenador `return 0` no handshake inválido reprova.
- **AC9.4:** `TestSortPanelCascata*` no domínio. Mutantes "topo ascendente" e "sem desempate por x" reprovam. A UI usa o mesmo `SortPanel`; o caminho de `montaPainel` não tem teste de desempate próprio.
- **AC6.4:** `TestIntegAC64RSSEstouradoDevolveExit1ComMensagem` e negativo, com seam `OLP_TEST_RSS_CAP_MB` (só build tag integration). Mutantes do coordenador: writer devolve `ErrWorkerKilled` em vez de `ErrWorkerRSS` reprova pela mensagem; annotate engole o erro do save reprova pelo exit. O mutante "catálogo com `ExitOK` para `worker_rss`" é equivalente: `exitOf` já troca 0 por 1 em todo erro.
- **AC6.10:** `TestIntegAC610TetoDeMemoriaReduzidoDevolveExit1` e negativo, com seam `OLP_TEST_ENGINE_MEM_PAGES` (só integration). Mutante "erro do open vira nil" reprova. A mensagem sai como "Erro interno inesperado", não a do catálogo `engine_memory`; o AC pede só exit 1 sem crash. Mapear em `classificaCarga` fica como melhoria.
- **AC6.12:** `Annotations` já rodava sob `e.deadline`. `TestAnnotationsEstouraPrazoDePagina` e negativo. Mutante "sem prazo" reprova. O erro é `ErrWorkerTimeout`, o mesmo de Links e Outline.
- **verify-report:** automático PASS 47, parcial 14, manual 2.
- **Gates:** `make lint` 0; `make ci` 0; `make integration` 0; `go test -race ./internal/ui/... ./internal/cli/...` verde.

## 2026-12-09 — AC6.6 sem processo filho e mensagem de memória do motor

- **AC6.6 fechado:** `TestAC66CaminhoDeLinkNaoCriaProcesso` varre com go/parser os .go de produção de `internal/ui` (com subpacotes) e `internal/domain` e reprova `os/exec`, `syscall.ForkExec`, `syscall.Exec` e `os.StartProcess`; nos .m/.h, sem comentários, reprova NSTask, posix_spawn, system( e popen(, e exige o openURL do NSWorkspace em `ponte_darwin.m`. Piso de população (20 .go, 3 .m/.h) contra verde por diretório vazio. Negativos do verificador com fonte sintética. Mutantes: `os/exec` plantado em `internal/ui` (forge) e em `internal/ui/macbridge` (coordenador), NSTask num .m: reprovam.
- **AC6.10, mensagem:** com o teto de memória do motor reduzido, o CLI mostrava "Erro interno inesperado". A recusa do wazero ("over limit of") sai de `newPool`/`GetInstance` em `Engine.start` e nunca passava por `classificaCarga`; além disso o `WithRecovery` do cache tratava a recusa como cache corrompido, apagava e recompilava. `recusaDoTeto` agora traduz a recusa para `domain.ErrEngineMemory` fora do `WithRecovery`. Teste `TestIntegAC610TetoDeMemoriaMensagemDoCatalogo`. Mutantes: voltar ao `return err` (forge) e `start` devolver nil em vez do sentinela (coordenador; o render entra em panic) reprovam.
- **verify-report:** automático PASS 48, parcial 13, manual 2.
- **Gates:** `make lint` 0; `make ci` 0; `make integration` 0; `go test -race ./internal/ui/... ./internal/engine/...` verde.

## 2026-12-09 — ADR 0008 aprovada

- Michel aprovou a ADR 0008 (impressão por raster do motor WASM). Status passou de Proposto para Aprovado.

## 2026-12-09 — v0.2 fechada: citação, export de Anotações e render progressivo (T115)

- **Escopo:** spec 002 (`.specify/specs/002-v02-citacao-export/`), 20 AC: citação Markdown com Página (US10), export de Anotações para `.md` (US11) e render das Páginas vizinhas (US12). Commits `6c45ac8..2b619f8`, 18 commits, com T101–T116.
- **Entregue:** `openlitepdf cite` (`--page/--quads`, `--annot` com ID curto) e `openlitepdf export-annots`, ambos só em stdout; formato Obsidian pela pasta `.obsidian/`; escape Markdown/YAML como fronteira para texto do PDF; Cmd+Shift+C e Arquivo > Exportar Anotações… na UI; render de k−1 e k+1 com prioridade para a visível.
- **Revisão de segurança T114:** três commits (8b174e3, 3ee82df, 2b619f8) fecharam export sobrescrito em silêncio, quebra de linha no nome, autolink e campo Dataview, permissão do arquivo exportado, regra de lock do diálogo e marcas do Obsidian no rótulo do wikilink. Detalhe em `docs/verify-report-v02.md` §2.2.
- **Verificação:** `docs/verify-report-v02.md` por AC: 17 automático PASS, 1 parcial (AC12.4), 2 manual pendente (AC10.6, AC11.7).
- **Gates:** `make lint` 0 (0 issues); `make ci` 0; `make integration` 0; `go test -race ./... -count=1` 0.
- **Pendências humanas:**
  - Revisão dos goldens `cite-simples.md`, `cite-obsidian.md` e `export-annots.md` (pendente revisão humana, não aprovados).
  - Checklist manual da UI: Cmd+Shift+C, "Copiar como citação", NSSavePanel real e nome padrão do arquivo.
  - Render real dos escapes no Obsidian e teste com App Sandbox.
  - AC12.4 parcial: 5 s por página e teto de memória das vizinhas não medidos (só 64 MP provado).

## 2026-12-10 — T406 fechada, fix de teclado, T407

- **Fase / checkpoint:** spec 004 com todas as tasks feitas (T401–T407). A checagem humana ainda está pendente: goldens, checklist manual e ADR 0006 Emenda 3.
- **Feito:** fix do teclado (c157cee): a tag da janela não registrava `key.FocusFilter`, e nenhuma tecla sem Cmd chegava ao keymap. Revisão de segurança T407: a primeira passada deu FAIL, com 3 achados médios. Os achados 1–4 e 6 foram corrigidos (13a0d89), e a segunda passada deu PASS com ressalvas. Relatório em `docs/verify-report-v04.md`.
- **Evidência:** `make lint`, `make ci`, `make integration` e `go test -race ./... -count=1` com exit 0. Os testes novos reprovam com o mutante de cada fix. Michel confirmou no app que o Backspace apaga a marca selecionada.
- **Bloqueio:** nenhum técnico. Aguardam humano: goldens, o checklist da seção 3 do relatório e a Emenda 3 do ADR 0006.
- **Próximo passo:** escolha de Michel. Candidatos: o TOCTOU do cache no render (achado 5); os nomes de tecla do keymap ("Right" contra o "→" do Gio), que exige liberar teste commitado; a impressão sem `Esconder`.
- **Lição:** o atalho com Cmd passava pelo menu nativo e escondia que o roteador do Gio não entregava tecla nenhuma à janela. Teste de teclado tem de passar pelo `input.Router` real.

## 2026-12-10 — spec 006 fechada: busca tolerante a acento, hífen e aspas

- **Escopo:** spec 006 (`.specify/specs/006-busca-tolerante/`), T601–T604. Commits `b12124c..ad3b30e`. A spec nasceu da análise do pdf.js e do SumatraPDF. Só as regras de normalização da busca do pdf.js (Apache 2.0) serviram, reescritas em Go. O SumatraPDF (GPLv3, Win32, MuPDF) ficou de fora.
- **Entregue:** `domain.Normaliza` e `domain.Ocorrencias` com mapa de índices. A busca do adapter lê o texto da Página uma vez e não usa mais `FPDFText_FindStart`. "acao" acha "ação", "prototipo" acha a palavra partida no fim da linha, e aspas retas acham aspas curvas. O trecho da lista mostra "proto-tipo" em vez do U+FFFE do PDFium. Fixture nova `acentos.pdf`.
- **Evidência:** `go vet`, `go test -race ./... -count=1`, `make lint` (0 issues), `make fixtures-check` e a integração do pdfium com exit 0. Mutantes: 8 de 8 na T601, 3 de 3 na T602, 5 de 6 na T603. Sobrevive a guarda de faixa, que só age com caractere fora do plano básico. Busca no `perf-300p.pdf`: 38 ms para 26 ms com 300 ocorrências. Michel confirmou no app.
- **Lacuna fechada de passagem:** nenhum teste cobria o teto de ocorrências da busca. `TestSearchPageRespeitaTeto` cobre agora.
- **Lição:** a sonda com o motor real, antes da spec, mostrou o U+FFFE no trecho da lista. Esse defeito não estava no pedido.

## 2026-12-10 — spec 005 fechada: painel de busca à esquerda

- **Escopo:** spec 005 (`.specify/specs/005-painel-busca/`), T501–T505. Commits `94cd260..90ccb9f`, intercalados com a spec 006.
- **Entregue:** a busca saiu da faixa de cima e virou um painel à esquerda, como o painel de Anotações. No topo ficam o campo, o contador e os botões Anterior e Próxima. Embaixo fica a lista, agrupada por Página, com o trecho de cada ocorrência e o termo em negrito. Clicar numa linha leva à ocorrência, e a lista rola para acompanhar a atual. O teto é de 500 linhas, com um aviso das que ficaram de fora. Esc no campo devolve o foco à Página e apaga o realce, e o painel continua aberto. Para alternar o painel: Cmd+Shift+F, o item Visualizar > "Painel de busca" ou o botão de busca da barra.
- **Defeitos achados no teste no app (T503):**
  - O marca-texto saía 280 dp à direita, porque o ponteiro não descontava o painel. Agora `larguraColunaBusca` serve ao desenho e ao clique.
  - Backspace apagava a busca em vez da Anotação, porque o campo guardava o foco depois do clique na Página. Agora o clique na Página devolve o foco à janela.
- **Evidência:** `go vet`, `go test -race ./... -count=1` e `make lint` (0 issues) com exit 0. Mutantes: todos reprovam na T501 e na T502, 13 de 13 na T503 e 7 de 7 na T504. Michel confirmou no app o painel, a lista, o marca-texto, o Backspace, o atalho, o menu e o botão.
- **Testes commitados editados:** com a liberação do Michel em 2026-12-10, `keymap_test.go` (lista e contagem de 28 para 29 ações), `itens_test.go` e `toolbar_test.go`.
- **Lição:** um painel novo à esquerda muda a origem da área da Página. Todo código que converte coordenada de janela em coordenada de Página precisa usar a mesma largura que o layout usa.

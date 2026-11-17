# Tasks — 001 v01-leitor-anotador

Legenda: `[P]` = paralelizável com as outras `[P]` do mesmo bloco. `→` = depende de. Teste sempre antes da implementação. Um commit por task, com o ID na mensagem.

## Fase 0 — Spike

Fase 0 — Spike: concluída na F3 (docs/spike/).

## Fase 1 — Esqueleto (F5)

- [ ] T001 → none. go.mod `openlitepdf`, deps fixadas, go.sum commitado. go.mod. AC: constitution §2.
- [ ] T002 → T001. Makefile `test vet lint build integration perf`. Makefile.
- [ ] T003 [P] → T001. golangci com depguard proibindo I/O em internal/domain; negativo plantado. .golangci.yml.
- [ ] T004 → T002. Pre-commit (gofmt + gitleaks --redact) e CI com permissions mínimas, install travado no lockfile; negativos plantados (segredo, hash divergente). .pre-commit-config.yaml, .github/workflows/ci.yml.
- [ ] T005 [P] → none. NOTICE (OpenLitePDF, Copyright 2026 Michel Csasznik + atribuições Apache-2.0 de pdfcpu e wazero). NOTICE.
- [ ] T006 → T001. Gerador de fixtures determinísticas e goldens. testdata/gen/. AC: AC1.2, AC6.1, AC6.6, AC6.8.

Checkpoint: CI verde num commit vazio; gitleaks reprova segredo plantado; depguard reprova import plantado.

## Fase 2 — Núcleo puro (internal/domain)

- [ ] T010 [P] → T001. Tipos, validação de Quad e texto. annotation.go. AC: AC4.9.
- [ ] T011 [P] → T010. Chave de idempotência. key.go. AC: AC4.15.
- [ ] T012 [P] → T001. Política de URI. uri.go. AC: AC6.7.
- [ ] T013 [P] → T001. Limites e catálogo de erros com causa e próximo passo. limits.go, errors.go. AC: AC6.1, AC9.5.
- [ ] T014 [P] → T010. Pilha de edição. editstack.go. AC: AC9.1.
- [ ] T015 [P] → T001. Mapa de teclas. keymap.go. AC: AC9.3.
- [ ] T016 [P] → T010. Ordenação e trecho do painel. panel.go. AC: AC9.4.
- [ ] T017 [P] → T001. Sanitização C0/C1. sanitize.go. AC: AC7.4.
- [ ] T018 [P] → T013. Catálogo de textos da UI. strings.go. AC: AC9.5.

Checkpoint: suíte verde, sem rede, sem binário externo.

## Fase 3 — Motor (internal/engine, internal/cache)

- [ ] T020 → T010. Interface Engine e fake. engine.go, fake/.
- [ ] T021 [P] → T013. Cache do wazero. internal/cache. AC: AC7.2, AC7.3.
- [ ] T022 → T020, T021. Adapter pdfium: FSConfig vazio não-nil, ReadSeeker, teto de memória, CloseOnContextDone, bytes em memória. engine/pdfium. AC: AC6.3, AC6.10, AC4.14.
- [ ] T023 → T022. Render com FPDF_RENDER_FLAG_ANNOT, 64 MP, timeout 5 s com instância recriada. AC: AC1.1, AC1.2, AC2.4, AC5.2, AC6.5.
- [ ] T024 → T022, T012. Info: páginas, bookmarks, anotações, links com ignorados. AC: AC2.1, AC2.2, AC5.1, AC6.6.
- [ ] T025 → T022. Busca case-insensitive com QuadPoints. AC: AC3.1, AC3.2, AC3.3.
- [ ] T026 → T022. Prova de JS: exports do wasm, contador de callbacks JS, fake plantado. AC: AC6.2.

Checkpoint: AC do motor verdes sob `integration`.

## Fase 4 — Gravação (internal/worker, internal/writer, internal/store)

- [ ] T030 → T010. Worker filho pdfcpu (ConfigPath disable, stdin JSON, grava temp). internal/worker. AC: AC4.1, AC4.2, AC4.3.
- [ ] T031 → T030. Supervisor pai: GOMEMLIMIT, RSS 10 ms + ru_maxrss, teto 1 GB + 15%, timeout, gancho SIGKILL só sob `integration`. internal/writer. AC: AC6.4, AC6.11, AC4.11.
- [ ] T032 → T031. Gate SBPL do worker (caso limpo + negativo /etc/hosts). internal/writer/sandbox_integration_test.go. AC: AC6.8.
- [ ] T033 [P] → T010. Caminho canônico e backup com rotação. internal/store/backup.go. AC: AC4.4, AC4.13.
- [ ] T034 → T031, T033, T011, T024. Fluxo de save: versão, assinatura, --rewrite/--force, temp + rename, modo, sinais, idempotência. internal/store/save.go. AC: AC4.5, AC4.6, AC4.7, AC4.10, AC4.12, AC4.15.

Checkpoint: AC4.x verdes com fakes e sob `integration`.

## Fase 5 — CLI headless (internal/cli)

- [ ] T040 → T013, T017. Dispatcher, flags, exit codes, `--`, JSON. AC: AC2.3, AC7.4.
- [ ] T041 → T040, T023, T024, T025, T034. Subcomandos render, info, search, annotate. AC: AC1.1, AC2.1, AC3.1, AC4.1, AC4.2.
- [ ] T042 → T040, T021. doctor. AC: AC7.1, AC7.2, AC7.3.
- [ ] T043 → T041. Higiene: sha256 da entrada inalterado, nenhum arquivo extra, fixtures hostis. AC: AC6.1, AC6.9, AC7.5.
- [ ] T044 → T041. Interop com `pdfcpu annotations list`. AC: AC4.8.
- [ ] T045 → T041, T006. Perf 300 páginas e RSS por subprocesso. AC: AC1.3, AC1.4.

Checkpoint: todos os AC headless verdes.

## Fase 6 — UI (internal/ui)

- [ ] T050 → T023, T018. Shell Gio: janela, tela vazia, página, rolagem, zoom, indicador n/total, carregamento > 200 ms, claro/escuro. AC: AC8.2, AC9.2, AC9.5, AC9.6.
- [ ] T051 → T050. Ponte Objective-C: drop, menu nativo, setDocumentEdited:, aparência, Reduzir movimento. internal/ui/macbridge. AC: AC8.1, AC9.2, AC9.6.
- [ ] T052 → T050, T014, T015, T034. Seleção, ferramentas, desfazer/refazer, Cmd+S, pergunta ao fechar. AC: AC8.3, AC8.4, AC9.1, AC9.3.
- [ ] T053 → T052, T016. Painel de anotações. AC: AC9.4.
- [ ] T054 [P] → T050, T025. Busca na UI (Cmd+F, Cmd+G). AC: AC9.3.
- [ ] T055 [P] → T050, T012. Diálogo de link com URL inteira. AC: AC8.5.

Checkpoint: checklist manual de US8 e US9 preenchível.

## Fase 7 — Empacotamento

- [ ] T080 → T051. `.app` e DMG por `make dmg` [ABERTO: decisão humana sobre assinatura e notarização; bloqueada].

## Fase 8 — Verificação

- [ ] T090 → T043, T044, T045, T053. Integração real e fuzz das bordas (Quad, flags, caminho).
- [ ] T091 → T090. Auditoria de segurança (shield) e code-review 2 eixos; corrigir bloqueantes.
- [ ] T092 → T091. verify-report.md por AC, com checklist manual de US8 e US9. docs/verify-report.md.

## Cobertura

| AC | Task(s) |
|---|---|
| AC1.1 | T023, T041 |
| AC1.2 | T006, T023 |
| AC1.3 | T045 |
| AC1.4 | T045 |
| AC2.1 | T024, T041 |
| AC2.2 | T024 |
| AC2.3 | T040 |
| AC2.4 | T023 |
| AC3.1 | T025, T041 |
| AC3.2 | T025 |
| AC3.3 | T025 |
| AC4.1 | T030, T041 |
| AC4.2 | T030, T041 |
| AC4.3 | T030 |
| AC4.4 | T033 |
| AC4.5 | T034 |
| AC4.6 | T034 |
| AC4.7 | T034 |
| AC4.8 | T044 |
| AC4.9 | T010 |
| AC4.10 | T034 |
| AC4.11 | T031 |
| AC4.12 | T034 |
| AC4.13 | T033 |
| AC4.14 | T022 |
| AC4.15 | T011, T034 |
| AC5.1 | T024 |
| AC5.2 | T023 |
| AC6.1 | T006, T013, T043 |
| AC6.2 | T026 |
| AC6.3 | T022 |
| AC6.4 | T031 |
| AC6.5 | T023 |
| AC6.6 | T006, T024 |
| AC6.7 | T012 |
| AC6.8 | T006, T032 |
| AC6.9 | T043 |
| AC6.10 | T022 |
| AC6.11 | T031 |
| AC7.1 | T042 |
| AC7.2 | T021, T042 |
| AC7.3 | T021, T042 |
| AC7.4 | T017, T040 |
| AC7.5 | T043 |
| AC8.1 | T051 |
| AC8.2 | T050 |
| AC8.3 | T052 |
| AC8.4 | T052 |
| AC8.5 | T055 |
| AC9.1 | T014, T052 |
| AC9.2 | T050, T051 |
| AC9.3 | T015, T052, T054 |
| AC9.4 | T016, T053 |
| AC9.5 | T013, T018, T050 |
| AC9.6 | T050, T051 |

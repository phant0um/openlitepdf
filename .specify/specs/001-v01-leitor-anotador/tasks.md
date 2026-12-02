# Tasks — 001 v01-leitor-anotador

Legenda: `[P]` = paralelizável com as outras `[P]` do mesmo bloco. `→` = depende de. Teste sempre antes da implementação. Um commit por task, com o ID na mensagem.

## Fase 0 — Spike

Fase 0 — Spike: concluída na F3 (docs/spike/).

## Fase 1 — Esqueleto (F5)

- [x] T001 → none. go.mod `openlitepdf`, deps fixadas, go.sum. golang.org/x/text v0.43.0 entra como require direto na T011 (NFC, AC4.15), quando o código importar, porque `go mod tidy` apaga require sem import. go.mod. AC: constitution §2.
- [x] T002 → T001. Makefile `test vet lint build integration perf size app`. Makefile.
- [x] T003 → T001. golangci com depguard; negativo plantado. .golangci.yml.
- [x] T004 → T002, T003. Hook git nativo (`.githooks/pre-commit` com `core.hooksPath`, sem install global) e CI com permissions mínimas, pin por SHA e lockfile; negativos plantados. .githooks/pre-commit, .github/workflows/ci.yml, tools/{actionlint,gitleaks,golangci-lint,go-licenses,workflow-check}/go.mod, scripts/gitleaks-args, scripts/*.sh.
- [x] T005 → T001. NOTICE gerado por `go-licenses` (versão fixada, em tools/go-licenses) + componentes do `pdfium.wasm` + NOTICE do wazero; negativo plantado: dependência sem atribuição reprova. NOTICE, Makefile (`make notice`), scripts/notice.sh, third_party/notices/.
- [x] T006 → T001. Gerador de fixtures determinísticas (sem goldens), incluindo `hostile-hidden-dup.pdf` e `actions.pdf` com a lista do AC6.6, `hidden-dup-oc.pdf` (`/OC` OFF) e `hidden-dup-ap.pdf` (`/AP` vazio). testdata/gen/. AC: AC4.15, AC6.1, AC6.6, AC6.8.
- [x] T007 → T006. Fixtures assinadas `signed.pdf` e `signed-v13.pdf` em módulo separado; conferir licença do gerador antes de usar; verificador de ByteRange (prefixo original e messageDigest). testdata/gen/. AC: AC4.6, AC4.10.
- [ ] T008 [P] → none. HUMANO: anotar `annots-preview.pdf` no Preview.app; versionar com SHA-256 e procedência; contar `%%EOF` (A10). testdata/. AC: AC5.1.
- [x] T009 → T002. Gate `make size` com negativo plantado. Makefile. AC: AC1.5.

Checkpoint: CI verde num commit vazio; gitleaks, depguard e size reprovam negativo plantado.

## Fase 2 — Núcleo puro

- [x] T010 [P] → T001. Tipos, validação de Quad (≤ 1.024, finitos, múltiplo de 8) e texto. Teto 1.024 quads, MediaBox. internal/domain/annotation.go. AC: AC4.9.
- [x] T011 → T010. Chave conforme ADR 0005 e vetores golden `testdata/golden/keys.json`. Comparação campo a campo + vetor na fronteira x,xx5. internal/domain/key.go. Fixar golang.org/x/text v0.43.0 direto. AC: AC4.15.
- [x] T012 [P] → T001. Política de URI e de ação (allowlist) e exibição segura de URL. internal/domain/uri.go. AC: AC6.6, AC6.7, AC8.5.
- [x] T013 [P] → T001. Limites e catálogo de erros. internal/domain/limits.go, errors.go. AC: AC6.1, AC9.5.
- [x] T014 → T010. Pilha de edição. internal/domain/editstack.go. AC: AC9.1.
- [x] T015 [P] → T001. Mapa de teclas com aliases e escopo. internal/domain/keymap.go. AC: AC9.3.
- [x] T016 → T010. Ordenação e trecho do painel; trecho e comentário em campos distintos, trecho ausente sem substituto. internal/domain/panel.go. AC: AC9.4.
- [x] T017 [P] → T001. Sanitização C0, C1 e bidi. internal/domain/sanitize.go. AC: AC7.4, AC9.4.
- [x] T018 → T013. Catálogo de textos da UI. internal/domain/strings.go. AC: AC9.5.
- [x] T019 [P] → T001. Cache LRU de páginas com orçamento. internal/pagecache/. AC: AC1.6.
- [x] T019a [P] → T001. Pilha de navegação (voltar/avançar) e estado de leitura: formato, chave sha256 do caminho canônico, 0600, escrita atômica, descarte de estado corrompido. internal/domain/navstack.go, internal/readstate/. AC: AC9.7.

Checkpoint: suíte verde, sem rede, sem binário externo.

## Fase 3 — Motor

- [x] T020 [P] → T010. Interface Engine (Annotations expõe NM, Flags, CA, Rect; SelectionText por quads; render com flag de impressão) e fake. internal/engine/. AC: AC4.15, AC5.1.
- [x] T021 [P] → T013. Cache do wazero. internal/cache/. AC: AC7.2, AC7.3.
- [x] T022 → T020, T021. Adapter pdfium: FSConfig vazio não-nil, stat + LimitReader de 500 MB, teto de memória, CloseOnContextDone, bytes em memória, recarga. internal/engine/pdfium/. AC: AC6.1, AC6.3, AC6.10, AC4.14.
- [x] T023 → T022. Render com flag de anotação, 64 MP, timeout 5 s. AC: AC1.1, AC2.4, AC6.5.
- [x] T024 → T022, T012. Info: páginas, bookmarks, anotações (teto 10.000), links por allowlist. AC: AC2.1, AC2.2, AC5.1, AC6.6, AC6.12.
- [x] T025 → T022. Busca. AC: AC3.1, AC3.2, AC3.3.
- [x] T026 → T022. Prova de JS. AC: AC6.2.
- [ ] T027 → T023, T025. Goldens (PNG de basic p1, PNG com anotações, search.json) com revisão humana e hash do `pdfium.wasm` fixado no commit. testdata/golden/. AC: AC1.2, AC3.1, AC5.2. Parcial em 2026-11-29: basic-p1.png (aprovado por humano), search.json e hash do wasm feitos; falta o golden de anotações, que depende de T008.

- [x] T028 → T022, T017. Texto sob as quads (`FPDFText_GetBoundedText` por quad, quebra de linha entre linhas, sanitização C0/C1/bidi) e render de impressão a 300 dpi com `FPDF_ANNOT | FPDF_PRINTING`, reduzido para 64 MP. AC: AC9.8, AC8.7.

Checkpoint: AC do motor verdes sob `integration`.

## Fase 4 — Gravação

- [x] T030 [P] → T010. Worker filho: handshake por fd 3 com nonce, fds herdados, ConfigPath disable. internal/worker/. AC: AC4.1, AC4.2, AC4.3, AC7.4.
- [x] T031 → T030. Supervisor: Setpgid, GOMEMLIMIT, RSS, teto, timeout, LimitReader, gancho SIGKILL só sob `integration`. internal/writer/. AC: AC6.4, AC6.11, AC4.11.
- [x] T032 → T031. Perfil SBPL de produção embutido (ADR 0006): allowlist de leitura, rede e escrita negadas, exec/fork negados, escrita por caminho negada, `-D` param, exit 3 sem `sandbox-exec`; negativos plantados: `"`/`)` no nome; `/usr/bin/true`. internal/writer/sandbox/. AC: AC6.8.
- [x] T033 [P] → T010. Caminho canônico e backup com rotação. internal/store/backup.go. AC: AC4.4, AC4.13.
- [x] T034 → T031, T033. Save base: temporário O_EXCL, rename, modo, xattrs, sha em disco, W_OK, prefixo, recarga. internal/store/save.go. AC: AC4.7, AC4.16.
- [x] T035 → T034. Sinais e limpeza do grupo do worker. internal/store/signals.go. AC: AC4.12.
- [x] T036 → T034, T007. Versão < 1.4, assinatura, `--rewrite`/`--force`, ByteRange. internal/store/rewrite.go. AC: AC4.5, AC4.6, AC4.10.
- [x] T037 → T034, T011, T024. Idempotência no save (ADR 0005), `--allow-duplicate`, visibilidade ampliada. internal/store/idempotency.go. AC: AC4.15.

Checkpoint: AC4.x verdes com fakes e sob `integration`.

## Fase 5 — CLI headless

- [x] T040 [P] → T013, T017. Dispatcher, flags, exit codes (0, 1, 2, 3), `--`, JSON. internal/cli/. AC: AC2.3, AC7.4.
- [x] T041 → T040, T023, T024, T025. Subcomandos render, info, search. AC: AC1.1, AC2.1, AC3.1.
- [x] T042 → T040, T021, T032. doctor (inclui `sandbox-exec`). AC: AC7.1, AC7.2, AC7.3.
- [x] T043 → T041, T046. Higiene: sha256 inalterado, nenhum arquivo extra, fixtures hostis. AC: AC6.1, AC6.9, AC7.5.
- [x] T044 → T046. Interop com `pdfcpu annotations list`. AC: AC4.8.
- [x] T045 → T041, T006. Perf e RSS. AC: AC1.3, AC1.4.
- [x] T046 → T040, T035, T036, T037, T032. Subcomando annotate. AC: AC4.1, AC4.2, AC4.15.

Checkpoint: todos os AC headless verdes.

## Fase 6 — UI

- [x] T050 [P] → T023, T018, T019. Shell Gio: janela, tela vazia, página, rolagem com cache LRU, zoom, indicador n/total. internal/ui/. AC: AC8.2, AC9.2, AC9.5, AC1.6.
- [x] T051 → T050. Ponte Objective-C: drop, menu nativo, setDocumentEdited:. internal/ui/macbridge/. AC: AC8.1, AC9.2.
- [x] T052 → T050, T034, T037. Seleção, ferramentas, Cmd+S, pergunta ao fechar, aviso de duplicata com botão "Anotar mesmo assim". AC: AC8.3, AC8.4, AC4.15.
- [x] T053 → T052, T016. Painel de anotações. AC: AC9.4.
- [x] T054 → T050, T025. Busca na UI. AC: AC9.3.
- [x] T055 → T054, T012. Diálogo de link com URL escapada. AC: AC8.5.
- [x] T056 → T052, T014, T015. Desfazer/refazer e escopo de foco dos atalhos. AC: AC9.1, AC9.3.
- [x] T058 → T050, T019a, T024, T054. Restaurar Posição de leitura ao abrir; empilhar posição em salto por sumário, busca e link; Cmd+[ e Cmd+]. internal/ui/. AC: AC9.7.
- [x] T059 → T052, T028. Cmd+C copia a Seleção pelo clipboard do Gio; sem texto recuperável, aviso e clipboard intacto; foco em campo de texto copia o campo. internal/ui/. AC: AC9.8.
- [x] T060 → T051, T028, T034. Cmd+P: pergunta "Salvar e imprimir" com alteração pendente; `NSPrintOperation` com `NSView` que pede cada Página rasterizada ao Go (ADR 0008). internal/ui/, internal/ui/macbridge/. AC: AC8.7.
- [x] T057 → T050, T051. Claro/escuro, carregamento > 200 ms, Reduzir movimento. AC: AC9.2, AC9.6.

Checkpoint: checklist manual de US8 e US9 preenchível.

## Fase 7 — Empacotamento

- [x] T080 → T051, T032. `make app`: `.app` ad-hoc com Info.plist (tipo PDF), `codesign --verify`. Makefile, packaging/. AC: AC8.6.

## Fase 8 — Verificação

- [ ] T090 → T004, T005, T008, T009, T026, T027, T042, T043, T044, T045, T053, T055, T056, T057, T058, T059, T060, T080. Integração real e fuzz das bordas (Quad, flags, caminho, URL). Parcial em 2026-12-01: 8 alvos `Fuzz*` com seeds hostis e invariantes (edicao: PaginaIdaEVolta, ClampPonto; domain: URIAllowed, Sanitize, ParseQuads; engine: AnnotVisible; store: Canonical; cli: OpenRegular), alvo `make fuzz` fora do ci (~90 s), 2 bugs achados e corrigidos (NaN em ClampPonto/Localiza e em AnnotInfo.Visible), 8 mutantes reprovados. Falta a parte dependente de T008: o caso annots-preview.pdf da integração real, que espera a fixture humana; T090 segue `[ ]` até lá.
- [x] T091 → T090. Auditoria de segurança (shield) e code-review 2 eixos; corrigir bloqueantes.
- [ ] T092 → T091. verify-report.md por AC, com checklist de US8, US9 e RSS rolando na UI. docs/verify-report.md. Inclui comparação com o Foxit nos mesmos PDFs: abrir a frio e a quente, primeira Página visível, percorrer o Documento, RSS após fechar. Parcial em 2026-12-02: docs/verify-report.md escrito com os 63 AC (41 automático PASS, 20 parcial, 2 manual pendente), números de `make perf` medidos no dia e checklists humanos abertos (US8, US9, RSS rolando na UI, impressão e ponte ObjC, Foxit). T092 segue `[ ]` até o humano preencher os checklists e a tabela do Foxit.

## Cobertura

| AC | Task(s) |
|---|---|
| AC1.1 | T023, T041 |
| AC1.2 | T027 |
| AC1.3 | T045 |
| AC1.4 | T045 |
| AC1.5 | T009 |
| AC1.6 | T019, T050 |
| AC2.1 | T024, T041 |
| AC2.2 | T024 |
| AC2.3 | T040 |
| AC2.4 | T023 |
| AC3.1 | T025, T027, T041 |
| AC3.2 | T025 |
| AC3.3 | T025 |
| AC4.1 | T030, T046 |
| AC4.2 | T030, T046 |
| AC4.3 | T030 |
| AC4.4 | T033 |
| AC4.5 | T036 |
| AC4.6 | T007, T036 |
| AC4.7 | T034 |
| AC4.8 | T044 |
| AC4.9 | T010 |
| AC4.10 | T007, T036 |
| AC4.11 | T031 |
| AC4.12 | T035 |
| AC4.13 | T033 |
| AC4.14 | T022 |
| AC4.15 | T006, T011, T020, T037, T046, T052 |
| AC4.16 | T034 |
| AC5.1 | T008, T020, T024 |
| AC5.2 | T027 |
| AC6.1 | T006, T013, T022, T043 |
| AC6.2 | T026 |
| AC6.3 | T022 |
| AC6.4 | T031 |
| AC6.5 | T023 |
| AC6.6 | T006, T012, T024 |
| AC6.7 | T012 |
| AC6.8 | T006, T032 |
| AC6.9 | T043 |
| AC6.10 | T022 |
| AC6.11 | T031 |
| AC6.12 | T024 |
| AC7.1 | T042 |
| AC7.2 | T021, T042 |
| AC7.3 | T021, T042 |
| AC7.4 | T017, T030, T040 |
| AC7.5 | T043 |
| AC8.1 | T051 |
| AC8.2 | T050 |
| AC8.3 | T052 |
| AC8.4 | T052 |
| AC8.5 | T012, T055 |
| AC8.6 | T080 |
| AC8.7 | T028, T060 |
| AC9.1 | T014, T056 |
| AC9.2 | T050, T051, T057 |
| AC9.3 | T015, T054, T056 |
| AC9.4 | T016, T017, T053 |
| AC9.5 | T013, T018, T050 |
| AC9.6 | T057 |
| AC9.7 | T019a, T058 |
| AC9.8 | T017, T028, T059 |

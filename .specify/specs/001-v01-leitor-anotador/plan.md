---
id: 001
feature: v01-leitor-anotador
type: plan
status: tasks
created: 2026-11-17
updated: 2026-11-17
---

# Plano 001 — Leitor e anotador v0.1

## Contexto técnico

- Go 1.26. `go version` local: go1.26.4 darwin/arm64. Diretiva `go` nas spikes: 1.26.0 em `engine` e `pdfcpu`, 1.26.4 em `ui-gio`.
- macOS arm64. cgo ligado (Gio e ponte Objective-C).
- Módulo `openlitepdf`. Nome local, sem remote. Trocar o path quando houver remote é mecânico. Suposição declarada.

## Constitution check

| Regra | Como o plano atende | Tasks |
|---|---|---|
| §2 stdlib primeiro; dependência justificada | Seis dependências com motivo na seção Dependências; go.mod e go.sum fixados na F5 | T001, T004 |
| §2 domínio sem I/O | `depguard` proíbe I/O em `internal/domain`; negativo plantado reprova import proibido | T003 |
| §3 dois parsers hostis isolados | PDFium roda em WASM sem mount (`FSConfig` vazio); pdfcpu roda em worker subprocess | T022, T030, T031 |
| §3 limites com fixtures plantadas | Limites em `limits.go`; fixtures hostis cobrem cada limite | T006, T013, T043 |
| §4 testes offline com fakes; `integration` para o real | Fakes em `engine/fake` e no writer; motor e worker reais só sob tag `integration` | T020, T031, T040 |
| §5 gravação atômica, backup, incremental | Temporário no mesmo diretório, rename, backup com rotação de 5, `%%EOF` incremental | T033, T034 |
| §6 Gio, ponte Objective-C e headless | UI fina sobre o mesmo núcleo da CLI; ponte só para o que Gio não cobre | T041, T050, T051 |
| §7 performance e RSS | Teste `Perf` sob `integration`, medido por subprocesso | T045 |

## Arquitetura (packages)

- `cmd/openlitepdf` — entrada. Sem argumentos abre a UI. Com subcomando roda headless. O subcomando interno do worker não aparece na lista de comandos.
- `internal/domain` — puro, sem I/O. Contém Documento, Página, Quad, Anotação, chave de idempotência, política de URI, limites, catálogo de erros, pilha de edição, mapa de teclas, ordenação do painel e sanitização C0/C1.
- `internal/engine` — interface `Engine` pequena: `Open` por `io.ReadSeeker`, `PageCount`, `RenderPage(ctx)`, `Search`, `Annotations`, `Links`, `Outline`, `Close`. `engine/pdfium` é go-pdfium em WASM. `engine/fake` é o fake para testes.
- `internal/cache` — diretório de cache do wazero com permissão 0700 e dono = uid. Recusa caso contrário. Checksum inválido: apaga e recompila. Seam de `stat` só sob `integration`.
- `internal/worker` — lado filho. Usa pdfcpu com `ConfigPath="disable"`. Lê o pedido JSON do stdin, grava só o temporário e responde JSON no stdout.
- `internal/writer` — lado pai. Lança o próprio binário como worker, define `GOMEMLIMIT`, amostra RSS a cada 10 ms e confere `ru_maxrss` no fim. Mata acima de 1 GB + 15% e aplica timeout. Interface `AnnotWriter`, com fake para testes.
- `internal/store` — fluxo de save. Resolve o caminho canônico (symlink resolvido). Faz backup com rotação de 5. Detecta versão < 1.4 e assinatura. Trata `--rewrite` e `--force`. Escreve temporário no mesmo diretório, faz rename e preserva o modo. Limpa em SIGINT e SIGTERM. Checa idempotência antes de gravar.
- `internal/cli` — subcomandos `doctor|info|render|search|annotate`, flags, exit codes, `--`, JSON no stdout e erro no stderr.
- `internal/ui` — Gio: janela, tela vazia, página, rolagem, zoom, seleção, ferramentas, painel de anotações, busca e diálogo de link.
- `internal/ui/macbridge` — cgo em Objective-C: drop do Finder, menu nativo, `setDocumentEdited:`, aparência do sistema e "Reduzir movimento".

Regra: UI e CLI chamam o mesmo núcleo (engine + store). A UI é camada fina.

## Dependências (justificativa, constitution §2)

| Módulo | Versão | Licença | Por que a stdlib não cobre |
|---|---|---|---|
| github.com/klippa-app/go-pdfium | v1.21.4 | MIT | Render e extração com PDFium. |
| github.com/tetratelabs/wazero | v1.12.0 | Apache-2.0 | Runtime WASM em Go puro. Isola o PDFium (ADR 0001). |
| github.com/pdfcpu/pdfcpu | v0.16.4 | Apache-2.0 | Gravação incremental de Anotação. |
| gioui.org | v0.10.3 | Unlicense OR MIT | UI com Metal (ADR 0003). |
| gioui.org/x | v0.10.3 | Unlicense OR MIT | Diálogo nativo de abrir. Versão da `spike/ui-gio/go.mod`. |
| golang.org/x/text | v0.43.0 (engine, pdfcpu); v0.32.0 (ui-gio) | BSD-3 | Normalização NFC da chave, se a stdlib não bastar. Já é transitiva nas spikes, em `// indirect`. Entra como dependência direta só se a NFC exigir. Versão única fixada na F5 (T001). |

## Fluxos

1. Abrir e renderizar: UI ou CLI → engine abre o Documento por bytes em memória → `RenderPage(ctx)` com limite de 64 MP e timeout de 5 s → PNG ou tela.
2. Buscar: UI ou CLI → engine `Search` → lista de Ocorrências com QuadPoints.
3. Anotar e salvar: UI ou CLI → domain valida Quad e texto → store canonicaliza o caminho → store checa idempotência via `engine.Annotations` → backup → writer lança o worker → worker grava o temporário → pai faz rename.
4. Worker morto ou timeout: pai devolve erro com causa e próximo passo. O original fica intacto.

## Decisões

- Idempotência: chave em `/NM` = `olp-` + 32 hex do sha256 da forma canônica. Conferida antes do save. Anotação externa sem `/NM` é comparada pelos campos (AC4.15).
- Pilha de desfazer vive só em memória e zera ao salvar. Desfazer depois de salvar fica para a v0.2.
- Uma instância do motor por Documento. Não recicla (ADR 0004).
- IPC do worker: pedido JSON no stdin, caminho do temporário por argumento, resultado JSON no stdout. Nada passa por shell.
- Documento fica em memória (bytes) enquanto aberto (AC4.14).

## Estratégia de teste

Pirâmide:
- Unitário com fakes: padrão, offline.
- `integration`: motor e worker reais.
- `Perf`: sob `integration`.

Todo gate novo tem negativo plantado. Fixtures são geradas por `testdata/gen`: determinísticas e versionadas. Exceção: arquivos > 500 MB e PDFs com > 10.000 páginas são gerados no próprio teste.

## Riscos e itens abertos

- A10: Preview.app pode reescrever o PDF inteiro ao salvar. Pendente com humano.
- A14: ByteRange de PDF assinado. Cobrir na F8 (AC4.10).
- Empacotamento: [ABERTO: decisão humana] sobre `.app`, DMG, assinatura e notarização. T080 bloqueada.
- VoiceOver fica fora da v0.1.
- RSS do WASM acima da meta antiga (ADR 0004).

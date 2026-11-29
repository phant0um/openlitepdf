---
id: 001
feature: v01-leitor-anotador
type: plan
status: tasks
created: 2026-11-17
updated: 2026-11-29
---

# Plano 001 — Leitor e anotador v0.1

## Contexto técnico

- Go 1.26. `go version` local: go1.26.4 darwin/arm64. Diretiva `go` nas spikes: 1.26.0 em `engine` e `pdfcpu`, 1.26.4 em `ui-gio`.
- macOS arm64. cgo ligado (Gio e ponte Objective-C).
- Módulo `openlitepdf`. Nome local, sem remote. Trocar o path quando houver remote é mecânico. Suposição declarada.

## Constitution check

| Regra | Como o plano atende | Tasks |
|---|---|---|
| §2 stdlib primeiro; dependência justificada | Seis dependências com motivo na seção Dependências; go.mod e go.sum fixados na F5; golang.org/x/text entra como require direto na T011, quando o código importar | T001, T004, T011 |
| §2 domínio sem I/O | `depguard` proíbe I/O em `internal/domain`; negativo plantado reprova import proibido | T003 |
| §3 dois parsers hostis isolados | PDFium roda em WASM sem mount (`FSConfig` vazio); pdfcpu roda em worker subprocess | T022, T030, T031 |
| §3 limites com fixtures plantadas | Limites em `limits.go`; fixtures hostis cobrem cada limite | T006, T013, T043 |
| §4 testes offline com fakes; `integration` para o real | Fakes em `engine/fake` e no writer; motor e worker reais só sob tag `integration` | T020, T031, T040 |
| §5 gravação atômica, backup, incremental | Temporário no mesmo diretório, rename, backup com rotação de 5, `%%EOF` incremental | T033, T034 |
| §6 Gio, ponte Objective-C e headless | UI fina sobre o mesmo núcleo da CLI; ponte só para o que Gio não cobre | T041, T050, T051 |
| §7 performance e RSS | Teste `Perf` sob `integration`, medido por subprocesso | T045 |
| §5 idempotência (ADR 0005) | Chave derivada dos campos lidos; só anotação visível conta como duplicata | T011, T037 |
| §3 isolamento do worker (ADR 0006) | Worker sob `sandbox-exec` com perfil embutido; rede e escrita negadas | T032 |

## Arquitetura (packages)

- `cmd/openlitepdf` — entrada. Sem argumentos abre a UI. Com subcomando roda headless. O subcomando interno do worker não aparece na lista de comandos.
- `internal/domain` — puro, sem I/O. Contém Documento, Página, Quad, Anotação, chave de idempotência, política de URI, limites, catálogo de erros, pilha de edição, pilha de navegação (voltar/avançar), mapa de teclas, ordenação do painel e sanitização C0/C1.
- `internal/engine` — interface `Engine` pequena: `Open` por `io.ReadSeeker`, `PageCount`, `RenderPage(ctx)`, `Search`, `Annotations`, `Links`, `Outline`, `Close`. `engine/pdfium` é go-pdfium em WASM. `engine/fake` é o fake para testes.
- `internal/cache` — diretório de cache do wazero com permissão 0700 e dono = uid. Recusa caso contrário. Checksum inválido: apaga e recompila. Seam de `stat` só sob `integration`.
- `internal/pagecache` — cache LRU de páginas com orçamento em bytes (AC1.6).
- `internal/readstate` — estado de leitura da UI em `~/Library/Application Support/OpenLitePDF/state.json` (0600, escrita atômica, chave sha256 do caminho canônico; estado corrompido é descartado). Só a UI importa; a CLI nunca (AC9.7, constitution §5).
- `internal/worker` — lado filho. Usa pdfcpu com `ConfigPath="disable"`. Lê o pedido JSON do stdin, grava só o temporário e responde JSON no stdout. Confinado por `sandbox-exec` com perfil embutido (ADR 0006): nega escrita por caminho, exec e fork (Emenda 1).
- `internal/writer` — lado pai. Lança o próprio binário como worker, define `GOMEMLIMIT`, amostra RSS a cada 10 ms e confere `ru_maxrss` no fim. Mata acima de 1 GB + 15% e aplica timeout. Interface `AnnotWriter`, com fake para testes.
- `internal/store` — fluxo de save. Resolve o caminho canônico (symlink resolvido). Faz backup com rotação de 5. Detecta versão < 1.4 e assinatura. Trata `--rewrite` e `--force`. Escreve temporário no mesmo diretório, faz rename e preserva o modo. Limpa em SIGINT e SIGTERM. Checa idempotência antes de gravar.
- `internal/cli` — subcomandos `doctor|info|render|search|annotate`, flags, exit codes, `--`, JSON no stdout e erro no stderr.
- `internal/ui` — Gio: janela, tela vazia, página, rolagem, zoom, seleção, ferramentas, painel de anotações, busca, diálogo de link e copiar Seleção (clipboard do Gio).
- `internal/ui/macbridge` — cgo em Objective-C: drop do Finder, menu nativo, `setDocumentEdited:`, aparência do sistema, "Reduzir movimento" e `NSPrintOperation` com páginas rasterizadas pelo motor (ADR 0008).

Regra: UI e CLI chamam o mesmo núcleo (engine + store). A UI é camada fina.

## Dependências (justificativa, constitution §2)

| Módulo | Versão | Licença | Por que a stdlib não cobre |
|---|---|---|---|
| github.com/klippa-app/go-pdfium | v1.21.4 | MIT | Render e extração com PDFium. |
| github.com/tetratelabs/wazero | v1.12.0 | Apache-2.0 | Runtime WASM em Go puro. Isola o PDFium (ADR 0001). |
| github.com/pdfcpu/pdfcpu | v0.16.4 | Apache-2.0 | Gravação incremental de Anotação. |
| gioui.org | v0.10.3 | Unlicense OR MIT | UI com Metal (ADR 0003). |
| gioui.org/x | v0.10.3 | Unlicense OR MIT | Diálogo nativo de abrir. Versão da `spike/ui-gio/go.mod`. |
| golang.org/x/text | v0.43.0 (engine, pdfcpu); v0.32.0 (ui-gio) | BSD-3 | Normalização NFC da chave (AC4.15); a stdlib não tem NFC. Dependência direta a partir da T011, quando o código importar (`go mod tidy` apaga require sem import). Versão única v0.43.0 fixada na T011. |

**Só em `testdata/gen` (módulo separado, fora do binário):** `github.com/digitorus/pdfsign` candidato para gerar `signed.pdf` e `signed-v13.pdf` — licença conferida na T007 antes de usar [verificar]; se não for permissiva, usar PDF assinado externo com SHA-256 fixado e procedência anotada.

## Fluxos

1. Abrir e renderizar: UI ou CLI → engine abre o Documento por bytes em memória → `RenderPage(ctx)` com limite de 64 MP e timeout de 5 s → PNG ou tela.
2. Buscar: UI ou CLI → engine `Search` → lista de Ocorrências com QuadPoints.
3. Anotar e salvar: UI ou CLI → domain valida Quad e texto → store canonicaliza o caminho → store checa idempotência via `engine.Annotations` → backup → writer lança o worker → worker grava o temporário → pai faz rename.
4. Worker morto ou timeout: pai devolve erro com causa e próximo passo. O original fica intacto.

## Decisões

- Idempotência conforme ADR 0005.
- Pilha de desfazer vive só em memória e zera ao salvar. Desfazer depois de salvar fica para a v0.2.
- Uma instância do motor por Documento. Não recicla (ADR 0004).
- IPC do worker: o pai cria o temporário com `os.CreateTemp` (O_EXCL, 0600) no diretório do original e passa fds por `ExtraFiles` em ordem fixa: fd 3 = pipe de handshake (nonce), fd 4 = entrada (PDF), fd 5 = temporário; nenhum caminho por argumento. Pai usa `Setpgid` e mata o grupo antes de limpar. Stdout do worker lido com `io.LimitReader`.
- Pré-condições do save (AC4.16): sha256 em disco igual ao da abertura; `access(W_OK)`; xattrs copiados; original prefixo exato do temporário antes do rename incremental.
- Depois do save, o Documento é recarregado na mesma instância com os bytes novos.
- Limite de 500 MB checado por `stat` e `io.LimitReader` antes de ler.
- Empacotamento: `make app` gera `.app` ad-hoc; sem DMG nem notarização na v0.1.
- Documento fica em memória (bytes) enquanto aberto (AC4.14).
- NOTICE: gerado por `go-licenses` (versão fixada) sobre o grafo inteiro de dependências, mais a lista de componentes do `pdfium.wasm` e o NOTICE do wazero reproduzido. Dependência de ferramenta: `github.com/google/go-licenses` (Apache-2.0), versão fixada no T005, em `tools/go-licenses/go.mod` (isolamento de ferramentas: ADR 0007).

## Estratégia de teste

Pirâmide:
- Unitário com fakes: padrão, offline.
- `integration`: motor e worker reais.
- `Perf`: sob `integration`.

Todo gate novo tem negativo plantado. Fixtures são geradas por `testdata/gen`: determinísticas e versionadas, exceto: > 500 MB, > 10.000 páginas e > 10.000 anotações (geradas no teste); `annots-preview.pdf` (humano, T008); assinadas (T007).

## Riscos e itens abertos

- A10: Preview.app pode reescrever o PDF inteiro ao salvar. Pendente com humano.
- A14: ByteRange de PDF assinado. Cobrir na F8 (AC4.10).
- `sandbox-exec` deprecated (ADR 0006: exit 3 e doctor).
- VoiceOver fica fora da v0.1.
- RSS do WASM acima da meta antiga (ADR 0004).
- `/private/var/folders` na allowlist do worker (ADR 0006, risco aceito).

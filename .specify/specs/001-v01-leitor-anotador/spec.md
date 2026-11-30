---
id: 001
feature: v01-leitor-anotador
status: plan
created: 2026-11-16
updated: 2026-11-17
---

# Spec 001 — Leitor e anotador v0.1

## Por quê

Foxit e Adobe Reader são pesados para ler e marcar apostila e paper no dia a dia.
Michel quer abrir rápido, marcar e salvar a marca no próprio PDF, com pouca RAM.

## O quê

Um PDF local → páginas renderizadas, busca de texto e Anotações (highlight, sublinhado, nota)
gravadas no próprio arquivo por atualização incremental.

## Nota de verificação

O binário tem modo headless que usa o mesmo núcleo da UI:
`openlitepdf doctor | info | render | search | annotate`.
Os AC rodam contra esse modo (ADR 0002). A UI é camada fina; US8 é verificada por checklist manual no verify-report.

Exit codes: 0 sucesso, 1 erro de execução, 2 uso inválido, 3 dependência ausente.
Saída `--json` vai para stdout. Progresso e erro vão para stderr.

## User stories

### US1 — Abrir e renderizar

Como leitor, quero ver a página nítida, para ler sem esforço.

Critérios de aceitação (cada um verificável por comando):
- AC1.1 `openlitepdf render testdata/basic.pdf --page 1 --dpi 144 > /tmp/p1.png` termina com exit 0 e gera PNG com largura e altura iguais às do golden. `render` escreve PNG só em stdout.
- AC1.2 O PNG difere do golden `testdata/golden/basic-p1.png`: hash do `pdfium.wasm` fixado; tolerância ≤ 2 por canal e ≤ 0,1% dos pixels.
- AC1.3 `go test -tags integration -run Perf` abre `testdata/perf-300p.pdf` e renderiza a página 1 em menos de 1 s, cache de compilação do wazero quente; mediana de 5 execuções, 1 de aquecimento descartada. Primeira abertura a frio (cache vazio) < 1,5 s.
- AC1.4 O mesmo teste mede RSS = `ru_maxrss` do binário headless rodado como subprocesso (`Getrusage(RUSAGE_CHILDREN)`), sem contar o `go test`; RSS menor que 250 MB (pág. 1) e pico menor que 600 MB renderizando todas as páginas, no fixture de 300 páginas e num PDF real fora do repo (env `OLP_REAL_PDF`).
- AC1.5 `make size` reprova binário ≥ 40 MB. Negativo plantado: limiar reduzido abaixo do tamanho real reprova.
- AC1.6 Cache de páginas renderizadas com orçamento em bytes (padrão 256 MB), despejo LRU. Teste unitário: inserir além do orçamento despeja a menos recente; o total nunca passa do orçamento. RSS rolando `perf-300p.pdf` na UI medido no verify-report (< 600 MB).

### US2 — Navegar

Como leitor, quero saber o tamanho do documento e pular para uma página.

Critérios de aceitação (cada um verificável por comando):
- AC2.1 `openlitepdf info testdata/basic.pdf --json` devolve `pages` igual ao número real de páginas.
- AC2.2 `info --json` lista os bookmarks (título e página) de `testdata/outline.pdf`.
- AC2.3 `render --page 0` e `render --page N+1` terminam com exit 2 antes de qualquer render, e nada escrito em stdout.
- AC2.4 `render --dpi 100000` termina com exit 2 antes de alocar. Limite de 64 MP vale para pixels de saída.

### US3 — Buscar texto

Como leitor, quero achar um termo e ir até ele.

Critérios de aceitação (cada um verificável por comando):
- AC3.1 `openlitepdf search testdata/basic.pdf "termo-conhecido" --json` devolve página e QuadPoints de cada ocorrência, iguais ao golden `testdata/golden/search.json`.
- AC3.2 Busca é case-insensitive por padrão: `openlitepdf search testdata/basic.pdf "TERMO-CONHECIDO" --json` == golden de `termo-conhecido`.
- AC3.3 Termo ausente: exit 0 e lista vazia.

### US4 — Anotar e salvar

Como leitor, quero marcar trecho e anotar, e a marca fica no PDF.

Critérios de aceitação (cada um verificável por comando):
- AC4.1 `openlitepdf annotate <cópia de basic.pdf> --page 1 --type highlight --quads 72,700,200,700,72,688,200,688` termina com exit 0; `info --annots --json` lista o highlight com página, tipo e QuadPoints.
- AC4.2 Idem para `--type underline` e `--type note --text "..."`.
- AC4.3 Gravação incremental: os bytes do original são prefixo exato do arquivo salvo, e o arquivo salvo tem um `%%EOF` a mais.
- AC4.4 Antes do primeiro save, o original existe em `~/Library/Application Support/OpenLitePDF/backups/<sha256 do caminho canônico>/` (diretório 0700, arquivo 0600). Teste usa HOME temporário.
- AC4.5 PDF com versão efetiva menor que 1.4 (`testdata/v13.pdf`): annotate sem `--rewrite` termina com exit 1 e mensagem que manda usar `--rewrite`; com `--rewrite`, reescreve. `--rewrite` sempre cria backup (verificar diretório de backup).
- AC4.6 PDF assinado com versão efetiva < 1.4 (`testdata/signed-v13-strict.pdf`; versão efetiva = maior entre cabeçalho e `/Version` do catálogo, decisão humana de 2026-11-30; a assinatura dessa fixture está quebrada de propósito, ver `testdata/signed.PROVENANCE.md`): `--rewrite` sem `--force` → exit 1 e mensagem dizendo que a assinatura será invalidada; `--rewrite --force` → reescreve com backup e avisa que a assinatura foi invalidada. `--force` sempre cria backup (verificar diretório de backup).
- AC4.7 Symlink: annotate sobre um symlink grava no alvo, e o symlink continua symlink. O modo do arquivo é preservado.
- AC4.8 Anotação gravada pelo OpenLitePDF é lida por PDFium (`info --annots`) e por `pdfcpu annotations list` (interop).
- AC4.9 `--quads` com NaN/Inf ou contagem não múltipla de 8 termina com exit 2. `--text` acima de 4.096 bytes termina com exit 2. Mais de 1.024 quads → exit 2; coordenada fora do MediaBox → exit 2.
- AC4.10 PDF assinado ≥ 1.4 (`testdata/signed.pdf`): annotate é incremental (AC4.3 vale), e verificação de ByteRange mostra a assinatura ainda íntegra.
- AC4.11 O pai envia SIGKILL ao worker via gancho de teste após N bytes gravados, no meio do annotate (fixture de referência circular): sha256 do original inalterado e nenhum temporário sobrando. O gancho/teto reduzido existe só sob a tag `integration`; não entra no binário de produção.
- AC4.12 SIGTERM durante annotate: nenhum `*.tmp` no diretório e original intacto.
- AC4.13 6 saves seguidos do mesmo Documento geram 5 backups no subdiretório. Symlink e caminho real do mesmo arquivo caem no mesmo subdiretório (hash do caminho canônico).
- AC4.14 O Documento permanece aberto (bytes em memória ou arquivo aberto) enquanto há páginas carregadas; fechar o leitor cedo faz o PDFium falhar com `incorrect page` (achado do spike).
- AC4.15 Idempotência conforme ADR 0005. `annotate` duas vezes com os mesmos argumentos → a segunda termina com exit 0, sha256 inalterado, nenhum `%%EOF` a mais e aviso no stderr. Vetores golden da chave em `testdata/golden/keys.json`. Negativos plantados, cada um grava (sha muda): (a) `testdata/hostile-hidden-dup.pdf`, anotação oculta com os mesmos campos e `/NM olp-<chave>`; (b) `/NM olp-<chave>` com campos diferentes; (c) quad diferente em 0,02 pt; (d) mesma geometria em outra página. Diferença de 0,004 pt não grava. Duplicata conforme ADR 0005 Emenda 1 (campo a campo, visibilidade ampliada). Negativos plantados extras, cada um grava: (e) duplicata em camada `/OC` desligada; (f) duplicata com `/AP` vazio. `--allow-duplicate` grava mesmo com duplicata visível. Vetor plantado na fronteira x,xx5.
- AC4.16 Estado no save. (a) sha256 em disco diferente do sha da abertura → exit 1 com causa e próximo passo, nada gravado; (b) original sem permissão de escrita (0444) → exit 1; (c) xattrs do original preservados; (d) antes do rename incremental, o original é prefixo exato do temporário, senão exit 1; (e) teste do núcleo: depois do save, o Documento aberto é recarregado e `Annotations` lista a anotação nova sem reabrir o app. Um segundo save na mesma sessão passa (o sha da abertura é atualizado na recarga).

### US5 — Ver anotações existentes

Como leitor, quero ver marcas feitas em outro app.

Critérios de aceitação (cada um verificável por comando):
- AC5.1 `info --annots --json` em `testdata/annots-preview.pdf` (anotado no Preview.app) lista as anotações.
- AC5.2 `render` desenha essas anotações (flag `FPDF_RENDER_FLAG_ANNOT`); diff contra golden: hash do `pdfium.wasm` fixado; tolerância ≤ 2 por canal e ≤ 0,1% dos pixels. Negativo plantado: render sem `FPDF_RENDER_FLAG_ANNOT` reprova.

### US6 — Entrada hostil

Como usuário, quero que PDF malicioso não trave nem comprometa o app.

Critérios de aceitação (cada um verificável por comando):
- AC6.1 Cada fixture hostil termina com exit 1, mensagem de causa e sem crash do processo principal: bomba de compressão, referência circular, página gigante (> 64 MP), arquivo > 500 MB (gerado no teste), PDF com > 10.000 páginas. Arquivo > 500 MB é recusado antes da leitura: o teste afirma que os bytes lidos não passam de 500 MB + 1.
- AC6.2 (a) exports e custom section `name` de `pdfium.wasm` não têm símbolos `FXJS_`, `v8` nem `XFA`, e os bytes do wasm não contêm os tokens `FXJS_`, `CJS_`, `v8::` nem `CXFA_`. Exceção: `FPDF_GetXFAPacketCount`, `FPDF_GetXFAPacketName` e `FPDF_GetXFAPacketContent` só leem o pacote XFA bruto e são permitidos; `FPDF_LoadXFA` é permitido só enquanto um teste provar que devolve false num documento que carrega pacote XFA (decisão humana de 2026-11-29: o binário a exporta como stub). O binário não tem custom section `name`, então a varredura de bytes é a checagem que vê código interno; (b) o go-pdfium não expõe `IPDF_JSPLATFORM`, então o teste chama `FPDFDOC_InitFormFillEnvironment` com todos os callbacks `FFI_*` contando antes do render; o contador fica em 0 ao renderizar `testdata/js-action.pdf`; (c) negativo plantado: um clique em widget de campo de texto tem de disparar callback, o que prova que o harness enxerga chamadas. (d) `render` termina com exit 0 e nenhum processo filho além do worker.
- AC6.3 Teste plantado: configurar o motor com FS montado faz o teste de isolamento reprovar. go-pdfium v1.21.4 monta `/` quando `Config.FSConfig` é nil (verificado pelo Nexus); o teste falha se `FSConfig` for nil ou tiver mount.
- AC6.4 Worker do pdfcpu acima de 1 GB de RSS é morto pelo pai; o app devolve exit 1 com mensagem.
- AC6.5 Página que excede 5 s de render é cancelada; exit 1. Timeout injetável só sob build tag `integration`; após o cancelamento, o render seguinte funciona (instância fechada e recriada).
- AC6.6 Política de ação por allowlist: só GoTo interno e URI com `allowed: true` são acionáveis. `info --links --json` em `testdata/actions.pdf` (Launch, GoToR, ImportData, SubmitForm, JavaScript, GoToE, Named, `/OpenAction`, `/AA`) lista todas as outras com `ignored: true`. Nenhum processo filho. `/OpenAction` e `/AA` nunca abrem URI.
- AC6.7 Teste unitário da política de URI: `javascript:`, `file:`, `smb:` → `allowed: false`; `https`, `http`, `mailto` → `allowed: true`; `info --links` expõe o campo. Esquema é case-insensitive (`HTTPS:` → true); ` javascript:` com espaço inicial e `java\tscript:` → false.
- AC6.8 `testdata/external-refs.pdf`: nenhuma referência externa resolvida; o worker roda sob perfil SBPL de allowlist com `(deny file-read-data (with send-signal SIGKILL) (require-not (require-any ...)))`; o pai detecta `WaitStatus.Signaled()` com SIGKILL. Gate: caso limpo sem SIGKILL e negativo plantado (`/etc/hosts`) com SIGKILL, mesmo binário e perfil. O worker roda sob `sandbox-exec` em produção e em teste (ADR 0006). Negativos plantados: leitura de `/etc/hosts` (SIGKILL), conexão de rede (negada) e escrita fora do temporário (negada), sem efeito observável. `sandbox-exec` ausente (seam sob `integration`) → `annotate` termina com exit 3 e nada gravado. Perfil de referência em docs/spike/f3-pdfcpu.md §A13. Perfil nega rede, toda escrita por caminho, `process-exec*` e `process-fork` (ADR 0006 Emenda 1). Negativos plantados extras: diretório com `"` e `)` no nome não altera o perfil; executar `/usr/bin/true` é negado.
- AC6.9 `info`, `render` e `search` sobre todas as fixtures, hostis incluídas, deixam o sha256 da entrada inalterado.
- AC6.10 Teto de memória do motor: sob a tag `integration`, fixture abaixo de 64 MP com teto `WithMemoryLimitPages` reduzido → exit 1 sem crash. Negativo plantado: sem `WithMemoryLimitPages`, o teste reprova. O gancho/teto reduzido existe só sob a tag `integration`; não entra no binário de produção.
- AC6.11 Worker pdfcpu acima do timeout é morto; exit 1.
- AC6.12 Documento com mais de 10.000 anotações: a lista para em 10.000 com aviso; a enumeração respeita o timeout de 5 s por página. Fixture gerada no teste.

### US7 — Diagnóstico

Como agente ou usuário, quero o estado do sistema num comando.

Critérios de aceitação (cada um verificável por comando):
- AC7.1 `openlitepdf doctor --json` devolve versão do app, versão do go-pdfium e do pdfcpu, WASM carregado (bool), caminho e permissão do cache, caminho do backup e os 5 limites. Inclui presença de `sandbox-exec`.
- AC7.2 Cache sem permissão 0700: `doctor` aponta a camada (config) e o comando de correção; exit 1.
- AC7.3 HOME novo → após `render`, cache `~/Library/Caches/OpenLitePDF/wazero` existe com 0700 e dono = uid. Cache 0755 ou de outro dono → recusa usar e exit 1. Dono diferente é simulado por seam de `stat` injetável sob a tag `integration` (sem `chown`). Cache com checksum inválido → `doctor` aponta, o app apaga o cache e recompila; nunca crash.
- AC7.4 Regras do ADR 0002: subcomando interno do worker chamado direto → exit 2; `info` de PDF com título de bookmark contendo `\x1b` sem `--json` → saída sem caracteres C0/C1; `render -x.pdf` → exit 2 e `render -- -x.pdf` → exit 0. O worker exige handshake por fd herdado (pipe no fd 3 com nonce); chamado direto sem ele → exit 2.
- AC7.5 `render` e `annotate` com HOME e CWD temporários: nenhum arquivo novo fora de stdout, do arquivo anotado, do backup e do cache (snapshot do diretório antes e depois).

### US8 — UI (checklist manual no verify-report)

Como leitor, quero usar com mouse e teclado.

Critérios de aceitação (verificados por checklist manual no verify-report):
- AC8.1 Abrir por diálogo nativo e por arrastar arquivo para a janela. Drop pela ponte Objective-C (ADR 0003).
- AC8.2 Rolar 300 páginas sem travar; zoom com Cmd+/Cmd-.
- AC8.3 Selecionar texto por arrasto e aplicar highlight, sublinhado ou nota.
- AC8.4 Cmd+S salva; fechar com alteração não salva pergunta antes.
- AC8.5 Link URI pede confirmação mostrando a URL inteira; só https, http e mailto. A URL exibida escapa caracteres Cf e bidi (ex.: U+202E aparece como `\u202E`) e mostra o host em punycode. Teste unitário da função de exibição.
- AC8.6 `make app` gera `OpenLitePDF.app` com `Info.plist` que declara PDF como tipo de documento; `codesign --verify` passa (assinatura ad-hoc). Sem DMG e sem notarização na v0.1. Checklist: "Abrir com" do Finder abre o Documento.
- AC8.7 Imprimir (ADR 0008). (a) Teste de integração: o render de impressão de `basic.pdf` p1 usa `FPDF_ANNOT | FPDF_PRINTING`, sai a 300 dpi e respeita 64 MP (página gigante é reduzida, não recusada). (b) Teste do núcleo: com alteração não salva, o pedido de imprimir devolve a pergunta "Salvar e imprimir" / "Cancelar" e nada vai para a impressão antes do save. (c) Checklist: Cmd+P abre o painel nativo; intervalo de páginas e "Salvar como PDF" funcionam; as anotações salvas aparecem no papel.

### US9 — Ergonomia

Como leitor, quero que o app mostre o estado, aceite teclado e me deixe desfazer.

Critérios de aceitação (teste unitário por comando `go test`, mais checklist manual no verify-report):
- AC9.1 Desfazer e refazer: teste da pilha de edição — 3 anotações, desfazer 2, refazer 1 → 2 anotações na ordem; edição nova depois de desfazer apaga o ramo de refazer; salvar zera a pilha. Na UI: Cmd+Z e Cmd+Shift+Z (checklist).
- AC9.2 Estado visível: indicador `n / total` de página; marca de não salvo no botão de fechar da janela (`setDocumentEdited:` pela ponte Objective-C); indicador de carregamento quando o render passa de 200 ms (checklist).
- AC9.3 Atalhos: cada ação tem um atalho principal único; atalhos alternativos são aliases declarados (ex.: PgDn para página seguinte, Cmd++ para zoom mais) e nenhum atalho ou alias mapeia para duas ações. Ações: abrir, salvar, fechar, buscar, próxima ocorrência, ocorrência anterior, página seguinte, página anterior, início, fim, rolar acima, rolar abaixo, zoom mais (Cmd+=), zoom menos (Cmd+-), zoom real (Cmd+0), highlight (H), sublinhado (U), nota (N), desfazer (Cmd+Z), refazer (Cmd+Shift+Z), cancelar seleção (Esc), voltar (Cmd+[), avançar (Cmd+]), copiar (Cmd+C), imprimir (Cmd+P). Teste: negativo plantado com atalho duplicado reprova; com foco num campo de texto, H, U e N não anotam e Cmd+C copia o texto do campo, não a Seleção da Página.
- AC9.4 Painel de anotações: lista todas as Anotações do Documento (próprias e externas), ordenadas por página, depois pelo topo do Rect em coordenadas já rotacionadas (de cima para baixo), desempate por x, depois pela chave e, por fim, posição no `/Annots`; cada linha mostra página, tipo e trecho de até 80 runes, sanitizado (C0, C1 e bidi). Trecho e comentário são campos distintos; sem trecho recuperável a linha mostra "Trecho indisponível" e nunca usa o comentário no lugar. Teste unitário da ordenação, do corte do trecho e do trecho ausente. Clicar na linha leva à página (checklist).
- AC9.5 Microcopy: teste sobre o catálogo de textos da UI — nenhum botão com rótulo `OK`, `Sim`, `Não`, `Yes` ou `No`; todo erro de usuário tem causa e próximo passo não vazios. Negativo plantado: erro sem próximo passo reprova. Tela vazia: "Arraste um PDF para cá ou use Cmd+O".
- AC9.7 Posição de leitura (constitution §5). (a) Teste do núcleo: gravar e reler o estado devolve a mesma Página, rolagem e zoom; o arquivo tem modo 0600 e não contém o caminho em claro; estado corrompido é descartado e o Documento abre na Página 1. (b) Teste da pilha de navegação: saltar por sumário, busca ou link empilha a posição anterior; voltar (Cmd+[) restaura a posição exata; avançar (Cmd+]) refaz; um salto novo depois de voltar apaga o ramo de avançar. (c) Checklist: fechar e reabrir o Documento volta à mesma Página e zoom.
- AC9.8 Copiar Seleção. (a) Teste de integração: o texto sob as quads de uma Seleção conhecida em `basic.pdf` é igual ao esperado, com quebra de linha entre linhas. (b) Teste unitário: o texto copiado remove C0 (exceto `\n` e `\t`), C1 e controles bidi; Seleção sem texto recuperável (página escaneada) não altera o clipboard e mostra aviso. (c) Checklist: Cmd+C cola o trecho no Obsidian como texto puro.
- AC9.6 Aparência: a interface segue claro/escuro do sistema; os pixels da página não mudam (golden de AC1.2 inalterado); com "Reduzir movimento" ligado, rolagem e zoom sem animação (checklist).

## Fora de escopo

- Edição de conteúdo, assinatura, formulário, Export, Módulo IA, OCR, Windows e Linux (v0.1), salvar ou abrir anexo embutido.
- Leitor de tela (VoiceOver): Gio não expõe árvore de acessibilidade, limitação conhecida da v0.1.
- Render progressivo de páginas vizinhas: v0.2.
- Copiar Seleção ou Anotação como citação Markdown e exportar Anotações para `.md`: v0.2 (CONTEXT, roadmap revisto em 2026-11-18).
- DMG e notarização (v0.1 entrega só `.app` ad-hoc).

## ASSUMPTIONS

| # | Suposição | Como validar (spike) | Estado |
|---|---|---|---|
| 1 | go-pdfium WASM abre por `FileReader io.ReadSeeker` com `FSConfig` vazio (nada montado). `FSConfig` precisa ser não-nil e vazio (nil monta `/`). | Teste abre basic.pdf com `wazero.NewFSConfig()` vazio. | confirmada |
| 2 | `pdfium.wasm` (5,8 MB) não tem V8/XFA. | AC6.2 + inspecionar exports do wasm. | confirmada com correção em 2026-11-29: além de `FPDF_GetXFAPacket*`, exporta `FPDF_LoadXFA` como stub (prova de comportamento no AC6.2a) |
| 3 | Binário com WASM embutido e UI fica abaixo de 40 MB. | `go build` do hello-world de cada UI + WASM; `ls -l`. | confirmada (motor 11,6 MB + Gio 6,3 MB ≈ 18 MB) |
| 4 | Abrir 300 páginas e renderizar a página 1 em menos de 1 s em WASM (≈2,08× mais lento que nativo). | AC1.3 no spike. | parcial (quente 41/120 ms; frio 1,2 s; ADR 0004) |
| 5 | RSS abaixo de 150 MB com uma instância WASM (instância pode crescer até 4 GB e não devolve memória). | AC1.4; testar `WithMemoryLimitPages` no `RuntimeConfig`. | refutada (ADR 0004) |
| 6 | `WithMemoryLimitPages` do wazero impõe teto de memória do motor. | Fixture de página gigante. | confirmada (erro controlado; piso 18 MiB) |
| 7 | Kill por RSS do worker pdfcpu funciona no macOS. | AC6.4 com bomba de compressão. | confirmada (kill a 146 MB com teto 128) |
| 8 | Anotação incremental do pdfcpu (`AddAnnotationsAsIncrement`) é exibida pelo Preview.app e pelo PDFium. | AC4.8 + abrir no Preview. | confirmada no PDFium e pdfcpu; Preview pendente (humano) |
| 9 | UI: Gio ou Fyne. | Critérios do spike: drop de arquivo do Finder, menu nativo, diálogo nativo, Retina, atalhos Cmd, cgo, tamanho do binário, overlay de highlight sobre imagem. Validar: hello-world de cada um. | confirmada (Gio, ADR 0003) |
| 10 | Preview.app reescreve o PDF inteiro ao salvar (não incremental). | Contar `%%EOF` num PDF salvo pelo Preview. Usado só como referência de comportamento. | open (humano) |
| 11 | `WithCloseOnContextDone` interrompe render no meio. | AC6.5 no spike. | confirmada |
| 12 | pdfcpu checa `ctx` durante o parse, não só no início. | AC6.5 e AC6.11 no spike. | confirmada (retorno em 5,7 ms) |
| 13 | pdfcpu não resolve referências externas. | AC6.8 no spike. | confirmada para o fixture (A13) |
| 14 | Gravação incremental preserva ByteRange (assinatura íntegra). | AC4.10 no spike. | null (sem PDF assinado; cobrir na F8) |
| 15 | Integridade do cache wazero: cache adulterado é recusado? | AC7.3 no spike. | refutada (não se recupera; AC7.3) |
| 16 | Reciclar instância WASM limita RSS em sessão longa. | AC1.4 e AC6.10 no spike. | refutada (reciclar piora; ADR 0004) |

## Clarificações

- Gate de "verificável por comando" com UI → modo headless + checklist manual para US8 → Nexus, 2026-11-16 (reversível).
- Escolha de UI adiada para o spike F3 → humano, 2026-11-16.
- Exit 3 = `sandbox-exec` ausente (ADR 0006).
- US9 Ergonomia aceita → humano (Michel), 2026-11-17.
- Painel de anotações na v0.1 → humano (Michel), 2026-11-17.
- Render progressivo adiado para a v0.2 → Nexus, 2026-11-17 (suposição declarada, reversível).
- Idempotência de Anotação: ADR 0005 (chave derivada dos campos; `/NM` não confiável; só duplicata visível) → humano (Michel), 2026-11-17, após revisão do shield.
- Empacotamento: `.app` com assinatura ad-hoc, sem DMG e sem notarização na v0.1 → humano (Michel), 2026-11-17.
- Confinamento do worker em produção por `sandbox-exec`: ADR 0006 → humano (Michel), 2026-11-17.
- Posição de leitura e voltar após salto entram na v0.1 (AC9.7), com estado só da UI em `state.json` (emenda da constitution §1 e §5) → humano (Michel), 2026-11-18.
- Copiar Seleção (AC9.8) e imprimir (AC8.7) entram na v0.1 → humano (Michel), 2026-11-29. Impressão por raster do motor: ADR 0008 (proposto).
- Fixture `annots-preview.pdf` é feita à mão no Preview.app pelo humano e versionada com SHA-256 e procedência (T008).
- Emendas 1 de ADR 0005 e ADR 0006 (N1–N4 do shield) → humano (Michel), 2026-11-17.

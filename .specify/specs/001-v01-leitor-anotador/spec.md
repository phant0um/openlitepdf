---
id: 001
feature: v01-leitor-anotador
status: draft
created: 2026-11-16
updated: 2026-11-16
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
Os AC rodam contra esse modo. A UI é camada fina; US8 é verificada por checklist manual no verify-report.

Exit codes: 0 sucesso, 1 erro de execução, 2 uso inválido, 3 dependência ausente.
Saída `--json` vai para stdout. Progresso e erro vão para stderr.

## User stories

### US1 — Abrir e renderizar

Como leitor, quero ver a página nítida, para ler sem esforço.

Critérios de aceitação (cada um verificável por comando):
- AC1.1 `openlitepdf render testdata/basic.pdf --page 1 --dpi 144 --out /tmp/p1.png` termina com exit 0 e gera PNG com largura e altura iguais às do golden.
- AC1.2 O PNG difere do golden `testdata/golden/basic-p1.png` em menos de 1% dos pixels.
- AC1.3 `go test -tags integration -run Perf` abre `testdata/perf-300p.pdf` e renderiza a página 1 em menos de 1 s, cache de compilação do wazero quente.
- AC1.4 O mesmo teste mede RSS máximo menor que 150 MB.

### US2 — Navegar

Como leitor, quero saber o tamanho do documento e pular para uma página.

Critérios de aceitação (cada um verificável por comando):
- AC2.1 `openlitepdf info testdata/basic.pdf --json` devolve `pages` igual ao número real de páginas.
- AC2.2 `info --json` lista os bookmarks (título e página) de `testdata/outline.pdf`.
- AC2.3 `render --page 0` e `render --page N+1` terminam com exit 2 antes de qualquer render.

### US3 — Buscar texto

Como leitor, quero achar um termo e ir até ele.

Critérios de aceitação (cada um verificável por comando):
- AC3.1 `openlitepdf search testdata/basic.pdf "termo-conhecido" --json` devolve página e QuadPoints de cada ocorrência, iguais ao golden `testdata/golden/search.json`.
- AC3.2 Busca é case-insensitive por padrão.
- AC3.3 Termo ausente: exit 0 e lista vazia.

### US4 — Anotar e salvar

Como leitor, quero marcar trecho e anotar, e a marca fica no PDF.

Critérios de aceitação (cada um verificável por comando):
- AC4.1 `openlitepdf annotate <cópia de basic.pdf> --page 1 --type highlight --quads <q>` termina com exit 0; `info --annots --json` lista o highlight com página, tipo e QuadPoints.
- AC4.2 Idem para `--type underline` e `--type note --text "..."`.
- AC4.3 Gravação incremental: os bytes do original são prefixo exato do arquivo salvo, e o arquivo salvo tem um `%%EOF` a mais.
- AC4.4 Antes do primeiro save, o original existe em `~/Library/Application Support/OpenLitePDF/backups/<sha256-do-caminho>/` (diretório 0700, arquivo 0600). Teste usa HOME temporário.
- AC4.5 PDF com versão menor que 1.4: annotate sem `--rewrite` termina com exit 1 e mensagem que manda usar `--rewrite`; com `--rewrite`, reescreve com backup.
- AC4.6 PDF assinado (`testdata/signed.pdf`): annotate que não pode ser incremental termina com exit 1 sem `--force`, e a mensagem diz que a assinatura será invalidada.
- AC4.7 Symlink: annotate sobre um symlink grava no alvo, e o symlink continua symlink. O modo do arquivo é preservado.
- AC4.8 Anotação gravada pelo OpenLitePDF é lida por PDFium (`info --annots`) e por `pdfcpu annotations list` (interop).

### US5 — Ver anotações existentes

Como leitor, quero ver marcas feitas em outro app.

Critérios de aceitação (cada um verificável por comando):
- AC5.1 `info --annots --json` em `testdata/annots-preview.pdf` (anotado no Preview.app) lista as anotações.
- AC5.2 `render` desenha essas anotações (flag `FPDF_RENDER_FLAG_ANNOT`); diff contra golden menor que 1%.

### US6 — Entrada hostil

Como usuário, quero que PDF malicioso não trave nem comprometa o app.

Critérios de aceitação (cada um verificável por comando):
- AC6.1 Cada fixture hostil termina com exit 1, mensagem de causa e sem crash do processo principal: bomba de compressão, referência circular, página gigante (> 64 MP), arquivo > 500 MB (gerado no teste), PDF com > 10.000 páginas.
- AC6.2 `testdata/js-action.pdf` (com `/JS` e `/OpenAction`): render termina com exit 0 e nenhum efeito observável (teste verifica que nenhum arquivo marcador foi criado e nenhum processo filho além do worker).
- AC6.3 Teste plantado: configurar o motor com FS montado faz o teste de isolamento reprovar.
- AC6.4 Worker do pdfcpu acima de 1 GB de RSS é morto pelo pai; o app devolve exit 1 com mensagem.
- AC6.5 Página que excede 5 s de render é cancelada; exit 1.

### US7 — Diagnóstico

Como agente ou usuário, quero o estado do sistema num comando.

Critérios de aceitação (cada um verificável por comando):
- AC7.1 `openlitepdf doctor --json` devolve versão do app, versão do go-pdfium e do pdfcpu, WASM carregado (bool), caminho e permissão do cache, caminho do backup e os 5 limites.
- AC7.2 Cache sem permissão 0700: `doctor` aponta a camada (config) e o comando de correção; exit 1.

### US8 — UI (checklist manual no verify-report)

Como leitor, quero usar com mouse e teclado.

Critérios de aceitação (verificados por checklist manual no verify-report):
- AC8.1 Abrir por diálogo nativo e por arrastar arquivo para a janela.
- AC8.2 Rolar 300 páginas sem travar; zoom com Cmd+/Cmd-.
- AC8.3 Selecionar texto por arrasto e aplicar highlight, sublinhado ou nota.
- AC8.4 Cmd+S salva; fechar com alteração não salva pergunta antes.
- AC8.5 Link URI pede confirmação mostrando a URL inteira; só https, http e mailto.

## Fora de escopo

- Edição de conteúdo, assinatura, formulário, Export, Módulo IA, OCR, Windows e Linux (v0.1).

## ASSUMPTIONS

| # | Suposição | Como validar (spike) | Estado |
|---|---|---|---|
| 1 | go-pdfium WASM abre por `FileReader io.ReadSeeker` com `FSConfig` vazio (nada montado). | Teste abre basic.pdf com `wazero.NewFSConfig()` vazio. | open |
| 2 | `pdfium.wasm` (5,8 MB) não tem V8/XFA. | AC6.2 + inspecionar exports do wasm. | open |
| 3 | Binário com WASM embutido e UI fica abaixo de 40 MB. | `go build` do hello-world de cada UI + WASM; `ls -l`. | open |
| 4 | Abrir 300 páginas e renderizar a página 1 em menos de 1 s em WASM (≈2,08× mais lento que nativo). | AC1.3 no spike. | open |
| 5 | RSS abaixo de 150 MB com uma instância WASM (instância pode crescer até 4 GB e não devolve memória). | AC1.4; testar `WithMemoryLimitPages` no `RuntimeConfig`. | open |
| 6 | `WithMemoryLimitPages` do wazero impõe teto de memória do motor. | Fixture de página gigante. | open |
| 7 | Kill por RSS do worker pdfcpu funciona no macOS. | AC6.4 com bomba de compressão. | open |
| 8 | Anotação incremental do pdfcpu (`AddAnnotationsAsIncrement`) é exibida pelo Preview.app e pelo PDFium. | AC4.8 + abrir no Preview. | open |
| 9 | UI: Gio ou Fyne. | Critérios do spike: drop de arquivo do Finder, menu nativo, diálogo nativo, Retina, atalhos Cmd, cgo, tamanho do binário, overlay de highlight sobre imagem. Validar: hello-world de cada um. | open |
| 10 | Preview.app reescreve o PDF inteiro ao salvar (não incremental). | Contar `%%EOF` num PDF salvo pelo Preview. Usado só como referência de comportamento. | open |

## Clarificações

- Gate de "verificável por comando" com UI → modo headless + checklist manual para US8 → Nexus, 2026-11-16 (reversível).
- Escolha de UI adiada para o spike F3 → humano, 2026-11-16.

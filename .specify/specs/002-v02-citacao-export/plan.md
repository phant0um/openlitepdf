---
id: 002
feature: v02-citacao-export
type: plan
status: tasks
created: 2026-12-09
updated: 2026-12-09
---

# Plano 002 — Citação Markdown, export de Anotações e render progressivo

## Contexto técnico

- Base: v0.1 em `main` (spec 001). Mesmo Go, mesmo motor, mesmas regras de build.
- Nenhuma dependência nova. Markdown e YAML são gerados à mão por funções puras, porque
  o formato de saída é pequeno e fixo e o escape é a fronteira de segurança: uma lib de
  Markdown traria parser e superfície que a v0.2 não usa.

## Constitution check

| Regra | Como o plano atende | Tasks |
|---|---|---|
| §2 stdlib primeiro | Sem dependência nova | todas |
| §2 domínio sem I/O | Formatação de citação, export e escape em `internal/domain`, puros; `stat` do vault fica fora do domínio | T101, T102, T103, T104 |
| §3 texto extraído não confiável | Escape único (`EscapaMarkdown`) com tabela de casos e negativo plantado; a citação e o export passam por ele | T101, T103 |
| §3 limites | Texto da citação ≤ 4.096 runas; export ≤ 10.000 Anotações; vizinhas sob 64 MP, 5 s e teto de memória | T101, T103, T112 |
| §4 offline com fakes | Núcleo testado com `engine/fake`; motor real só sob `integration` | T105, T106, T111 |
| §5 escrita | CLI só escreve em stdout; a UI grava o `.md` só no caminho do NSSavePanel, temporário no mesmo diretório e rename | T106, T109 |
| §6 UI fina sobre o núcleo | Linhas do painel e montagem do export saem da UI para um pacote sem Gio, usado por UI e CLI | T104 |
| §7 performance | Vizinhas medidas no `Perf`; RSS de pico continua < 600 MB | T113 |

## Arquitetura

- `internal/domain/citacao.go` — `Citacao` (texto, nota, nome do arquivo, Página, caminho
  relativo ao vault opcional) e `FormataCitacao(c) string`. Formato simples ou Obsidian,
  escolhido pela presença do caminho relativo. Corta em 4.096 runas.
- `internal/domain/markdown.go` — `EscapaMarkdown(s) string` (passa antes por
  `Sanitize`), `EscapaAlvoWikilink(s)` para o nome de arquivo dentro de `[[...]]` e
  `AspasYAML(s)`. Uma tabela de casos hostis serve aos três usos.
- `internal/domain/exportmd.go` — `ExportaAnotacoes(meta, linhas []PanelRow) string`:
  frontmatter, título, seções na ordem de `SortPanel`, "Sem anotações." quando vazio.
- `internal/anotacoes` (novo, sem Gio) — `Linhas(eng, paginas)` com o teto de 10.000 e o
  aviso. Hoje isso mora em `internal/ui/painel.go` (`montaPainel`, `leLinhasDoMotor`,
  `textoSob`). A UI passa a chamar este pacote; o painel continua igual.
- `internal/vault` (novo; a CLI importa só `Relativo`, `Acha` fica só na UI) — `Acha(pdfCanonico) (raiz string, ok bool)`:
  sobe diretórios com `os.Stat`, aceita só `.obsidian` que é diretório, compara caminhos
  já resolvidos com `filepath.EvalSymlinks`. `Relativo(raiz, pdf)` devolve o caminho em
  `/` ou falso quando o PDF fica fora.
- CLI: `cmd_cite.go` (`cite FILE --page P --quads Q | --annot KEY [--format
  simple|obsidian --vault DIR]`) e `cmd_export.go` (`export-annots FILE [--format ...
  --vault DIR]`). Mesmos padrões de abertura, erro e exit code da v0.1.
- UI:
  - `domain.ActCopyCitation` no keymap (Cmd+Shift+C) e item de menu; usa a Seleção atual.
  - painel: item "Copiar como citação" por linha.
  - Arquivo > Exportar Anotações…: ponte ObjC com `NSSavePanel` (novo export
    `gioPonteSalvarComo`), gravação em Go com temporário e rename, fora de `e.mu`
    (regra de trava da v0.1, `trava_test.go`).
- Render progressivo em `internal/ui/render`: fila com prioridade. Pedido da Página
  visível entra na frente e cancela a vizinha em andamento. Quando a fila de visíveis
  esvazia, o renderer agenda k−1 e k+1 da última visível. `pagecache.Put` ganha uma
  variante que recusa a inserção se ela despejaria uma chave protegida (as visíveis de
  `Mantem`), para a vizinha nunca tirar a visível do cache.

## Riscos

- O texto de `SelectionText` pode trazer quebras de linha no meio de palavras
  (hifenização). A v0.2 preserva o texto como veio; juntar hífen fica fora.
- Página do usuário vs índice: a v0.1 usa índice 0-based no motor e 1-based na CLI. A
  citação usa o número 1-based; teste dedicado.
- NSSavePanel é modal e roda na main thread do AppKit; a gravação não pode bloquear a
  main thread nem segurar `e.mu`.

## Verificação

- Cada AC tem teste automático, exceto AC10.6 e AC11.7 (UI), que entram no checklist
  manual do verify-report da v0.2.
- Cada gate novo tem negativo plantado ou mutante que reprova.

# Tasks — 002 v02-citacao-export

Legenda: `[P]` = paralelizável com as outras `[P]` do mesmo bloco. `→` = depende de. Teste
sempre antes da implementação. Um commit por task, com o ID na mensagem.

## Fase 1 — Núcleo puro

- [x] T101 [P] → none. `EscapaMarkdown`, `EscapaAlvoWikilink`, `AspasYAML` com tabela de
  casos hostis (quebra de linha, C0/C1/bidi, `[[`, `]]`, `|`, `#`, `<`, `>`, `"`, `\`, `:`);
  negativo plantado: função sem escape reprova. internal/domain/markdown.go. AC: AC10.3,
  AC11.2, AC11.6.
- [x] T102 → T101. `Citacao` e `FormataCitacao`: formato simples e Obsidian, prefixo `> `
  em toda linha, corte em 4.096 runas com `…`, linha `> Nota: ...`. Página 1-based.
  internal/domain/citacao.go. AC: AC10.1, AC10.2, AC10.4, AC10.5.
- [x] T103 → T101. `ExportaAnotacoes`: frontmatter (`source`, `pages`, `exported`),
  título, seções na ordem de `SortPanel`, "Sem anotações.", referência Obsidian por seção.
  internal/domain/exportmd.go. AC: AC11.1, AC11.3, AC11.5, AC11.6.
- [x] T104 → none. Extrair a montagem das linhas do painel de `internal/ui/painel.go` para
  `internal/anotacoes` (sem Gio), com o teto de 10.000 e o aviso; a UI chama o pacote
  novo. Testes da v0.1 do painel continuam verdes sem edição. internal/anotacoes/,
  internal/ui/painel.go. AC: AC9.4, AC11.4.

Checkpoint: `go test ./internal/domain/ ./internal/anotacoes/` verde; mutantes do escape
reprovam.

## Fase 2 — CLI

- [x] T105 → T102. `openlitepdf cite` (`--page/--quads` e `--annot`, `--format`,
  `--vault`); goldens `testdata/golden/cite-simples.md` e `cite-obsidian.md` com revisão
  humana; PDF fora do vault avisa e cai no simples; chave inexistente → exit 2.
  internal/cli/cmd_cite.go. AC: AC10.1, AC10.2, AC10.5.
- [x] T106 → T103, T104. `openlitepdf export-annots`; o teste anota uma cópia de
  `basic.pdf` com `annotate` (highlight, sublinhado, nota) e compara com o golden
  `testdata/golden/export-annots.md` (revisão humana); documento sem Anotações; teto de
  10.000 com fixture gerada. internal/cli/cmd_export.go. AC: AC11.1, AC11.3, AC11.4,
  AC11.5.
- [x] T107 → T105, T106. Registro dos comandos no `--help` e no dispatch; erros pelo
  catálogo. internal/cli/registry.go. AC: nota de verificação.
- [ ] T116 → T106, T107. ID curto da Anotação: `domain.IDCurto(chave)` (8 hex do SHA-256),
  linha `ID:` em cada seção do export, `cite --annot` aceita chave canônica ou ID curto
  (ambíguo → exit 2). Golden do export regenerado para revisão humana. AC: AC10.5, AC11.8.

## Fase 3 — UI

- [x] T108 [P] → T102. `internal/vault`: `Acha` e `Relativo` com testes em diretório
  temporário (dentro, fora, `.obsidian` arquivo, link simbólico para fora). AC: AC10.7.
- [ ] T109 → T102, T108. `ActCopyCitation` (Cmd+Shift+C) no keymap e no menu; item
  "Copiar como citação" no painel; clipboard só texto puro. internal/domain/keymap.go,
  internal/ui/copia.go, internal/ui/painel.go. AC: AC10.6, AC10.7.
- [ ] T110 → T103, T104. Arquivo > Exportar Anotações…: `NSSavePanel` na ponte ObjC, nome
  padrão `<Documento> - anotações.md`, gravação atômica fora de `e.mu`, cancelar não grava.
  internal/ui/macbridge/, internal/ui/exporta.go. AC: AC11.7.

## Fase 4 — Render progressivo

- [x] T111 → none. Fila com prioridade no `Renderer`: visível na frente, cancela vizinha
  em andamento sem marcar falha; teste com motor fake lento. internal/ui/render/. AC:
  AC12.2.
- [x] T112 → T111. Agendar k−1 e k+1 quando a fila de visíveis esvazia; `pagecache` com
  inserção que não despeja chave protegida; limites da v0.1 valem. internal/ui/render/,
  internal/pagecache/. AC: AC12.1, AC12.3, AC12.4.
- [ ] T113 → T112. Perf sob `integration`: rolar `perf-300p.pdf` com pausa de 300 ms,
  ≥ 90% dos passos com a Página do cache; RSS de pico < 600 MB. AC: AC12.5.

## Fase 5 — Fechamento

- [ ] T114 → T101–T113. Shield sobre o escape Markdown/YAML, `internal/vault` e a ponte do
  NSSavePanel.
- [ ] T115 → T114. `docs/verify-report-v02.md` por AC, com checklist manual de AC10.6 e
  AC11.7.

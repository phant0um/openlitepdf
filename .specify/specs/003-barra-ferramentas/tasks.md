# Tasks — 003 barra-ferramentas

Legenda: `[P]` = paralelizável com as outras `[P]` do mesmo bloco. `→` = depende de. Teste
sempre antes da implementação. Um commit por task, com o ID na mensagem.

## Fase 1 — Núcleo puro

- [x] T201 [P] → none. `ToolbarItems`, `FormataIndicadorPagina`, `FormataZoom` e os textos
  em `UITexts`. Teste da ordem dos grupos; teste de que toda ação está no `DefaultKeymap`
  ou em `acoesSoMenu` (no pacote `ui`, que vê os dois); dica contém `Key.String()`.
  Negativo plantado: item com ação fora dos dois reprova. internal/domain/toolbar.go.
  AC: AC13.1, AC13.2, AC13.4, AC13.5.
- [ ] T202 [P] → none. `estadoAcoes`, `acaoHabilitadaEm` e os atômicos de Seleção e pilha;
  o menu passa a usar a regra nova. `menu_habilitado_test.go` verde sem edição. Negativo
  plantado: regra sempre ativa reprova. internal/ui/imprime.go, internal/ui/window.go.
  AC: AC13.3.

Checkpoint: `go test ./internal/domain/ ./internal/ui/` verde.

## Fase 2 — Tela

- [ ] T203 → T201, T202. Barra no Gio: Flex vertical, barra também sem Documento, Tooltip,
  `itensQueCabem`, `pontoNaPagina`, viewport pela altura da coluna, ponteiro da página com
  clip. Testes das duas funções puras com negativo plantado. `trava_test.go` verde sem
  edição. internal/ui/barra.go, internal/ui/window.go. AC: AC13.6, AC13.8.

## Fase 3 — Verificação

- [ ] T204 → T203. Revisão de segurança (shield) do diff da 003.
- [ ] T205 → T204. `docs/verify-report-v03-barra.md` com o checklist manual (AC13.7) e
  entrada em `docs/progress.md`.

# Tasks — 005 painel-busca

Legenda: `→` = depende de. Teste sempre antes da implementação. Um commit por task, com o
ID na mensagem.

- [x] T501 → none. US20: `Antes`, `Termo` e `Depois` em `SearchHit`; `janelaTrecho` pura;
  saneamento no adapter; fake preenche. AC20.1–AC20.4.
- [x] T502 → T501. US22: `busca.MontaLista` pura, com grupos, marca da atual e teto.
  AC22.1, AC22.5, AC22.6.
- [x] T503 → T502. US21 e US22 na tela: painel à esquerda, campo e botões no topo, lista
  clicável, rolagem até a linha atual, largura com dois painéis. AC21.1–AC21.7,
  AC22.2–AC22.4.
- [x] T504 → T503. US23: `ActToggleSearchPanel`, Cmd+Shift+F, item de menu. AC23.1–AC23.2.
- [x] T505 → T504. Teste manual no app e registro em `docs/progress.md`.

# Tasks — 006 busca-tolerante

Legenda: `→` = depende de. Teste sempre antes da implementação. Um commit por task, com o
ID na mensagem.

- [x] T601 → none. US24: `domain.Normaliza` e `domain.Ocorrencias` puras, com o mapa de
  índices. AC24.1–AC24.4.
- [x] T602 → T601. US26: o trecho troca U+FFFE por "-". AC26.1–AC26.2.
- [ ] T603 → T602. US25: `searchPage` lê o texto da Página e usa `Ocorrencias`; fixture
  `acentos.pdf`; fake usa `Ocorrencias`; medida no `perf-300p.pdf`. AC25.1–AC25.6.
- [ ] T604 → T603. Teste manual no app e registro em `docs/progress.md`.

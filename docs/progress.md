# Progress — OpenLitePDF

Atualizar no fim de toda sessão (File-as-Bus). A próxima sessão começa lendo este arquivo.

## 2026-11-16 — sessão 1

- **Fase / checkpoint:** F0 fechada. F1 aberta (aguarda revisão do shield).
- **Feito:** repo local criado em `~/Dev/projetos/openlitepdf`. Arquivos: `CONTEXT.md`, `.specify/memory/constitution.md`, `docs/progress.md`, `LICENSE` (Apache-2.0). Um commit local. Sem remoto, sem push.
- **Evidência:** `git ls-files` lista os 4 arquivos. Sem código, sem gate de código nesta sessão (só documentação).
- **Bloqueio:** nenhum. Pontos `[ABERTO]` ficam para as fases indicadas em `CONTEXT.md`.
- **Próximo passo:** revisão do shield sobre a constituição (F1).
- **Lição:** nenhuma.

## 2026-11-16 — sessão 2

- **Fase / checkpoint:** F1 em revisão. Shield 1 = BLOQUEANTE (3 altas, todas de texto). Achados aplicados em `constitution.md` e `CONTEXT.md`. Aguarda shield 2.
- **Feito:** commit `docs(F1): apply shield review 1 findings`. Escopo, segurança, limites, backup, licença e verificabilidade reescritos. Isolamento do motor marcado como ADR pendente.
- **Evidência:** `git log --oneline` mostra 2 commits. Sem código.
- **Bloqueio:** ADR pendente de isolamento do motor (confirmação humana + medição no spike F3). Chave de assinatura v0.2 segue `[ABERTO]` com proposta.
- **Pendência F5:** criar `NOTICE` (OpenLitePDF, Copyright 2026 Michel Csasznik, atribuições das dependências Apache-2.0).
- **Próximo passo:** revisão do shield 2 sobre a constituição.
- **Lição:** nenhuma.

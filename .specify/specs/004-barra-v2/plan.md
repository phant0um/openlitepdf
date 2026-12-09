---
spec: 004
status: approved
created: 2026-12-09
updated: 2026-12-09
---

# Plano 004 — Barra v2

## Contexto técnico

- O painel e o export saem de `anotacoes.Monta` (`internal/anotacoes/anotacoes.go`). O
  filtro de subtipo entra ali, num ponto só.
- A busca vive em `internal/ui/window_busca.go` e no pacote `busca`. `ActNextMatch` e
  `ActPrevMatch` já estão no keymap e em `aplicaAcao`.
- A barra é `internal/ui/barra.go`, com a lista em `domain.ToolbarItems`.
- O Gio desenha ícone IconVG com `widget.NewIcon(bytes)`, sem módulo novo.
- A ferramenta de seleção é `edicao.FerramentaSelecao`. A pilha de desfazer é
  `internal/ui/editstack.go` e `edicao`.
- O worker grava Anotação em `internal/worker/annotate.go`, com pdfcpu e cor amarela fixa.

## Constitution check

- §2 Código: sem módulo novo. Os ícones entram como dado copiado, com a licença Apache 2.0.
- §3 Segurança: excluir é pendente até salvar; o salvar continua atômico. A chave da
  Anotação vem de arquivo hostil: chave ambígua não exclui nada.
- §4 Testes: lógica em função pura, offline, com negativo plantado por teste novo.
- Regra da trava (`trava_test.go`): nada bloqueante com `e.mu` preso.

## Arquitetura

- US14: `ehLinhaDoPainel(subtipo)` em `anotacoes`; Popup e Link saem antes do teto.
- US15: `domain` ganha a decisão pura do Enter (`DecideEnterBusca`) e a rolagem pura até
  um retângulo (`RolagemParaRetangulo`). A barra de busca ganha contador e dois botões.
- US16: `internal/ui/icones` com um `[]byte` IconVG por ação e o `LICENSE` do Material.
  `ToolbarItems` não muda; o mapa ação → ícone fica na UI.
- US18: atômico `painelVisivel`, ação nova `ActTogglePanel` no keymap e no menu.
- US17: `domain.CoresDestaque` (quatro RGB) e a cor na Anotação pendente; o worker lê a
  cor em vez do amarelo fixo.
- US19: ação `ActDeleteAnnot`; seleção de Anotação por acerto no retângulo; exclusão
  pendente na pilha de desfazer; o worker remove a Anotação e o Popup filho pela `Key`.

## Riscos

- US19 mexe no worker e no formato do arquivo. Fica por último, com teste de ida e volta
  do PDF.
- O golden do export muda na US14. A revisão humana dele é de Michel.

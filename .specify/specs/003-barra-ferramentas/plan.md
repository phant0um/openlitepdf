---
spec: 003
status: approved
created: 2026-12-09
updated: 2026-12-09
---

# Plano 003 — Barra de ferramentas

## Contexto técnico

- A UI é Gio v0.10.3. O painel de Anotações já é uma coluna desenhada no Gio, com
  `widget.Clickable` por botão (`internal/ui/painel_desenho.go`).
- Toda ação passa por `estado.aplicaAcao` (`internal/ui/window.go`); teclado e menu já usam
  esse ponto.
- O menu pergunta `acaoHabilitada(a, temDocumento)` (`internal/ui/imprime.go`) por um
  atômico, na main thread do AppKit.
- A tag `e.raiz` é registrada com `event.Op` no começo do quadro, sem clip. Ela recebe
  clique, arrasto e rolagem da janela inteira.
- `gioui.org/x/component.Tooltip` existe na versão já usada; `gioui.org/x` é dependência
  direta (explorer).

## Constitution check

- §2 Código: sem módulo novo. A lista da barra é dado no domínio, sem Gio.
- §3 Segurança: a barra não lê nem grava nada; só dispara ações que já existem.
- §4 Testes: lógica em função pura, offline; desenho no checklist manual.
- Regra da trava (`trava_test.go`): o clique chama `aplicaAcao` fora de `e.mu`.

## Arquitetura

1. Domínio (`internal/domain/toolbar.go`):
   - `ToolbarGroup` e `ToolbarItem{Group, Action, TextID}`;
   - `ToolbarItems()` devolve a lista do AC13.1, um slice novo por chamada;
   - `FormataIndicadorPagina(p, n int) string` e `FormataZoom(z float64) string`.
   Os textos entram em `domain.UITexts`; onde o menu já tem o texto, o item reusa o ID.
2. Regra de habilitação (`internal/ui`):
   - struct `estadoAcoes{temDocumento, temSelecao, podeDesfazer, podeRefazer bool}`;
   - `acaoHabilitadaEm(a, estadoAcoes) bool` estende a regra atual. `acaoHabilitada(a,
     bool)` continua com a mesma assinatura e o mesmo resultado, porque o teste commitado a
     chama;
   - os campos novos são `atomic.Bool` no `estado`, gravados onde a Seleção e a pilha de
     desfazer já mudam. O menu passa a usar `acaoHabilitadaEm`.
3. Desenho (`internal/ui/barra.go`):
   - a coluna da página vira `layout.Flex` vertical: `Rigid(barra)` e `Flexed(página)`;
   - a barra aparece também na tela sem Documento;
   - um `widget.Clickable` por item, `material.Button` desabilitado pela regra, Tooltip com
     `texto (atalho)`;
   - itens que não cabem na largura somem do fim: função pura `itensQueCabem(larguras,
     max)`.
4. Coordenadas (AC13.6): o viewport do modelo usa a altura da coluna da página, não a da
   janela. Clique, arrasto e rolagem só valem na área da página, e a posição desconta a
   altura da barra. A conversão vira função pura `pontoNaPagina(p, alturaBarra)`.

## Riscos

- `e.raiz` cobre a janela toda. Sem clip, um clique num botão também começa uma Seleção
  na página, com y negativo. Mitigação: registrar a tag de ponteiro da página dentro da
  área da página (clip), e manter a de teclado na janela.
- Viewport errado: se `DefineViewport` continuar com a altura da janela, a última Página
  fica escondida sob a barra. O teste do AC13.6 e a checagem manual de End cobrem isso.
- Atômicos de Seleção e pilha desatualizados deixam um botão ativo sem efeito. O clique
  só chama `aplicaAcao`, que já ignora ação sem efeito; o pior caso é cosmético.

## Verificação

- `go test ./internal/domain/ ./internal/ui/...`, `make lint`, `make ci`, `-race`.
- Mutantes por task, além do negativo plantado de cada AC.
- Checklist manual no verify-report: cada botão, desabilitado, dica, janela estreita, End
  com a barra.

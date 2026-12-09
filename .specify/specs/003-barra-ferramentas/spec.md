---
id: 003
feature: barra-ferramentas
status: approved
created: 2026-12-09
updated: 2026-12-09
---

# Spec 003 — Barra de ferramentas

## Por quê

Michel abriu o app da v0.2 e procurou a barra de ferramentas para testar a citação. Hoje
cada ação está só no menu do macOS e no atalho de teclado. O painel de Anotações tem um
botão por linha, e só isso. Quem ainda não decorou os atalhos (H, U, N, Cmd+Shift+C) não
descobre que a ação existe.

## O quê

- Uma faixa fixa no topo da janela, acima da Página, com botões para as ações mais usadas.
- Cada botão dispara a mesma ação do atalho e do menu. Não há caminho novo de ação.
- A barra mostra a Página atual e o zoom.

Fonte do escopo: pedido de Michel em 2026-12-09, durante o teste manual da v0.2.

## Nota de verificação

A barra é só UI; a CLI não muda. A regra da v0.1 continua: a lógica mora numa função pura
testável sem janela, e a tela é camada fina. O desenho (posição, aparência, clique real)
entra no checklist manual do verify-report.

## User stories

### US13 — Achar a ação sem decorar o atalho

Como estudante que ainda não sabe os atalhos, quero ver os comandos na janela, para
anotar e citar sem abrir o menu.

Critérios de aceitação:
- AC13.1 A barra tem estes grupos, nesta ordem, separados por espaço:
  1. Arquivo: Abrir, Salvar.
  2. Navegação: Página anterior, indicador `P / N`, Página seguinte.
  3. Zoom: Diminuir, indicador `Z%`, Aumentar.
  4. Anotação: Destacar, Sublinhar, Nota.
  5. Edição: Desfazer, Refazer.
  6. Saída: Buscar, Copiar como citação, Exportar Anotações.
  A lista é um dado (`domain.ToolbarItems`), e não código de desenho. O teste compara a
  lista com esta ordem.
- AC13.2 Cada botão leva a uma `domain.Action` que já existe no keymap ou no menu. A barra
  chama `aplicaAcao`, o mesmo ponto do teclado e do menu. Teste: toda ação da barra está no
  `DefaultKeymap` ou em `acoesSoMenu`. Negativo plantado: um item com ação fora dos dois
  reprova.
- AC13.3 Botão sem efeito possível aparece desabilitado e não dispara nada. A regra é a
  mesma do menu (`acaoHabilitada`). Hoje ela só sabe se há Documento aberto. A v0.3 a
  estende com a Seleção e a pilha de desfazer, e o menu ganha o mesmo comportamento:
  - sem Documento, ficam desabilitadas as ações de Navegação, Zoom, Anotação, Edição e
    Saída. Abrir, Salvar e Fechar continuam ativos, como no menu de hoje: o teste
    commitado `TestAcaoHabilitadaImprimirPedeDocumento` exige isso;
  - Desfazer sem pilha e Refazer sem pilha ficam desabilitados;
  - Copiar como citação sem Seleção fica desabilitado. Destacar e Sublinhar só pedem
    Documento: H e U trocam a ferramenta de arrasto, e a marca sai do gesto, não da
    Seleção.
  O estado novo é lido de atômicos, como o `temDocumento` de hoje: o AppKit pergunta na
  main thread e não pode esperar a trava. Teste da função pura sobre os estados: sem
  Documento, com Documento sem Seleção, com Seleção, com e sem pilha. Negativo plantado:
  uma regra que devolve sempre ativo reprova.
- AC13.4 Cada botão tem rótulo de texto e dica (tooltip) com o atalho, por exemplo
  "Destacar (H)". Rótulo e dica vêm de `domain.UITexts`, o mesmo catálogo do menu (AC9.5),
  e o atalho vem de `Key.String()`. Teste: todo item tem texto no catálogo, e a dica de um
  item com atalho contém o atalho do keymap.
- AC13.5 O indicador `P / N` mostra a Página do usuário (1-based) e o total. O indicador
  `Z%` mostra o zoom arredondado. Os dois só leem o modelo; clicar neles não faz nada na
  v0.3. Teste da função de formato: Página 1 de 1, Página 300 de 300, zoom 100% e 33,3%.
- AC13.6 Barra e Página não se sobrepõem: a área da Página começa abaixo da barra, e a
  rolagem, o clique na Página e as coordenadas da Seleção descontam a altura da barra.
  Teste: com a barra presente, um clique no ponto (x, y) da janela vira o mesmo ponto da
  Página que antes da barra virava (x, y menos a altura da barra). Negativo plantado: sem o
  desconto, o teste reprova.
- AC13.7 UI (manual): clicar em cada botão faz o mesmo que o atalho. Botão desabilitado
  fica cinza e o clique não faz nada. A dica aparece ao passar o mouse. Janela estreita:
  ver a pergunta aberta 4.
- AC13.8 Nenhuma ação com e.mu presa: o clique só chama `aplicaAcao`, fora da trava. A
  regra de `trava_test.go` continua verde sem edição.

## Fora de escopo

- Personalizar a barra (escolher, reordenar ou esconder botões).
- Editar o número da Página ou o zoom no indicador.
- Ícones desenhados à mão ou de pacote externo, salvo decisão diferente na pergunta 1.
- `NSToolbar` nativo do macOS, salvo decisão diferente na pergunta 2.
- Barra flutuante sobre a Seleção.

## Segurança

- A barra não lê nem grava nada. Ela só dispara ações que já existem, com as proteções
  que essas ações já têm.
- Nenhuma dependência nova sem a justificativa escrita que a constituição §2 exige.

## Perguntas abertas (clarify)

Respondidas por Michel em 2026-12-09: aceitas as suposições do rascunho, item a item.

1. Rótulo do botão: só texto, ou ícone mais texto? Texto não precisa de dependência. Ícone
   precisa de um pacote de ícones (por exemplo `golang.org/x/exp/shiny/materialdesign/icons`)
   ou de desenho à mão. Suposição do rascunho: só texto.
2. Barra desenhada no Gio, dentro da janela, ou `NSToolbar` nativo pela ponte ObjC? O Gio
   segue o painel, sem cgo novo, e a barra é testável no Go. O `NSToolbar` tem a aparência
   do macOS, mas pede ponte nova e roda na main thread. Suposição do rascunho: Gio.
3. A barra pode ser escondida (item de menu Visualizar > Barra de ferramentas)? Suposição
   do rascunho: não, sempre visível, como o painel.
4. Janela estreita: os botões que não cabem somem do fim da barra, ou a barra quebra em
   duas linhas? Suposição do rascunho: somem do fim; o menu e o atalho continuam.
5. Os grupos e a ordem do AC13.1 servem?

## Decisões

- Rascunho do Nexus, 2026-12-09, a pedido de Michel.
- Spec aprovada por Michel em 2026-12-09, com as suposições do rascunho: só texto, Gio,
  sempre visível, botões que não cabem somem do fim, grupos do AC13.1.
- Dica com o atalho usa `gioui.org/x/component` (Tooltip). O módulo `gioui.org/x` já é
  dependência direta (explorer); não entra módulo novo.
- AC13.3 mantém Salvar e Fechar ativos sem Documento, porque um teste commitado exige isso.
  A barra mostra o mesmo estado do menu → Nexus, ajuste ao código existente.
- AC13.3 corrigido na T202: o rascunho exigia Seleção para Destacar e Sublinhar, mas no
  código essas ações escolhem a ferramenta de arrasto. A regra antiga apagaria o botão
  antes do gesto → Nexus, erro do rascunho, achado pelo forge.
- A barra reaproveita `aplicaAcao` e a regra `Habilitada` do menu. Uma ação nunca tem
  dois caminhos de código; por isso a barra não ganha despacho próprio.

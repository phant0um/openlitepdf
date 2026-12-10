---
id: 005
feature: painel-busca
status: approved
created: 2026-12-10
updated: 2026-12-10
---

# Spec 005 — Painel de busca à esquerda

## Por quê

Michel pediu em 2026-12-10 que a busca vire um painel lateral à esquerda, como o painel de
Anotações à direita, no estilo do Obsidian. Hoje a busca mostra só onde a ocorrência atual
está. A pessoa não vê a lista de resultados, nem o texto em volta de cada um, antes de
pular.

## Diagnóstico (Nexus, 2026-12-10)

- **Busca hoje.** Um campo na faixa de cima (`window_busca.go`, `barraBusca`), com contador
  `i / n` e os botões Anterior e Próxima (US15). Cmd+F abre o campo, Esc fecha, e Cmd+G e
  Cmd+Shift+G caminham pelas ocorrências.
- **Motor.** `engine.SearchHit` traz só `Page` e `Rects`, sem texto. O adapter já tem o
  índice do primeiro caractere e o tamanho de cada ocorrência (`readHit`, em
  `pdfium/search.go`). `FPDFText_GetText` lê o texto em volta pelo mesmo índice, então o
  trecho sai na mesma passada da busca, sem uma segunda leitura da Página.
- **Teto.** O adapter corta a busca em `maxSearchHits = 10000`. Uma lista desse tamanho
  pesa no desenho. O painel de Anotações já resolve o mesmo problema com
  `domain.MaxAnnotsListed`.
- **Saneamento.** O texto do PDF é entrada hostil. `domain.Sanitize(s, SingleLine)` já tira
  controle C0, C1 e bidi do trecho do painel de Anotações.

## O quê

- A busca sai da faixa de cima e vira um painel à esquerda, recolhível como o de Anotações.
- O painel mostra o campo, o contador, Anterior e Próxima, e a lista de resultados.
- A lista agrupa os resultados por Página. Cada linha mostra o texto em volta do termo.
- Clicar numa linha vai até a ocorrência. A linha da ocorrência atual fica marcada.

## User stories

### US20 — Trecho de cada ocorrência no motor

- AC20.1 `engine.SearchHit` ganha `Antes`, `Termo` e `Depois` (string). `Termo` é o texto
  da ocorrência como está no PDF, com a caixa original. `Antes` e `Depois` têm até
  `domain.ContextoBusca` caracteres (40) de cada lado, cortados na Página: o trecho não
  atravessa para outra Página.
- AC20.2 Os três textos passam por `domain.Sanitize(s, SingleLine)` dentro do adapter. Teste
  com um PDF de fixture: a ocorrência de um termo conhecido traz o `Antes` e o `Depois`
  esperados. Negativo plantado: um `Antes` sem o corte de 40 caracteres reprova.
- AC20.3 Ocorrência no começo da Página tem `Antes` vazio, e ocorrência no fim tem `Depois`
  vazio. Teste dos dois casos.
- AC20.4 O fake do motor (`engine/fake`) preenche os três campos, para os testes da UI.

### US21 — Painel de busca

- AC21.1 Cmd+F mostra o painel à esquerda e põe o foco no campo. Com o painel aberto e o
  foco fora do campo, Cmd+F só devolve o foco ao campo. O item Visualizar > "Painel de
  busca" e um botão na barra mostram e escondem o painel.
- AC21.2 Esc no campo tira o foco do campo e limpa o destaque das ocorrências na Página. O
  painel continua aberto, com a lista. Esconder o painel limpa a busca, como `fechaBusca`
  faz hoje.
- AC21.3 O topo do painel tem o campo, o contador `i / n` e os botões Anterior e Próxima. As
  regras da US15 continuam: Enter, Shift+Enter, Cmd+G, Cmd+Shift+G, volta circular e `0 / 0`
  sem resultado.
- AC21.4 A faixa de cima perde o campo de busca. O botão de busca da barra passa a mostrar e
  esconder o painel.
- AC21.5 O painel tem largura fixa, a mesma do painel de Anotações. Com os dois painéis
  abertos, a Página fica no meio e o viewport usa a largura que sobra. Teste: com os dois
  abertos, a largura da Página é a janela menos as duas larguras. Negativo plantado: não
  descontar o painel de busca reprova.
- AC21.6 O texto do campo fica ao esconder e mostrar o painel de novo, como hoje.
- AC21.7 O estado do painel vale até a pessoa trocar, dentro da sessão. Ao abrir o app, o
  painel de busca está escondido.

### US22 — Lista de resultados

- AC22.1 A lista agrupa as ocorrências por Página, na ordem do documento. Cada grupo tem um
  cabeçalho "Página N" com o número de ocorrências dela.
- AC22.2 Cada linha mostra `Antes`, `Termo` e `Depois`, com o `Termo` em negrito. Linha
  longa corta com reticências no fim, numa linha só.
- AC22.3 Clicar numa linha torna essa ocorrência a atual e salta até ela pela mesma regra da
  AC15.4. O contador mostra o novo `i`.
- AC22.4 A linha da ocorrência atual fica marcada. Cmd+G, Cmd+Shift+G e Enter movem a marca,
  e a lista rola para manter a linha atual visível.
- AC22.5 A lista mostra no máximo `domain.MaxSearchListed` linhas (500). Acima disso, o
  final da lista diz quantas ficaram de fora, e o contador continua contando todas. Teste:
  com 501 ocorrências, a lista tem 500 linhas e o aviso. Negativo plantado: lista sem teto
  reprova.
- AC22.6 A montagem da lista é uma função pura (ocorrências, atual, teto), que devolve
  grupos e linhas. Testes: agrupamento, marca da atual, teto.

### US23 — Atalho e menu

- AC23.1 Item Visualizar > "Painel de busca", com Cmd+Shift+F, alterna o painel. Ver a
  pergunta aberta 2.
- AC23.2 O item usa o mesmo caminho do botão (`dispara`), como o painel de Anotações (AC18.1).

## Fora de escopo

- Busca com regex, palavra inteira ou diferença de maiúsculas e minúsculas.
- Buscar em vários PDFs.
- Histórico de termos buscados.
- Substituir texto.
- Lembrar o estado do painel entre sessões.
- Arrastar para mudar a largura dos painéis.

## Segurança

- O trecho vem do PDF, que é entrada hostil. `Antes`, `Termo` e `Depois` passam por
  `domain.Sanitize` no adapter, antes de chegar à UI. Um controle bidi no texto não pode
  inverter a linha da lista.
- O teto `MaxSearchListed` limita o custo de desenho. Um PDF com 10.000 ocorrências não
  trava o quadro.
- A leitura do trecho usa o índice da própria ocorrência, dentro dos limites da Página
  (`FPDFText_CountChars`). Um índice fora da faixa vira trecho vazio, nunca uma leitura
  fora do buffer.

## Perguntas abertas (clarify)

1. O painel de busca abre com o app, como o de Anotações? Suposição: não, abre só com Cmd+F
   ou pelo botão.
2. Atalho para alternar o painel: Cmd+Shift+F? Suposição: sim. Cmd+F continua abrindo o
   painel e focando o campo.
3. Tamanho do trecho: 40 caracteres de cada lado? Suposição: sim, e a linha corta com
   reticências se não couber.
4. Esc no campo: só tira o foco (o painel fica) ou fecha o painel? Suposição: só tira o foco
   e o destaque, como no Obsidian.
5. Ordem de entrega: US20 (motor) primeiro, depois US22 (lista pura), US21 (painel e
   layout) e US23 (menu). Suposição: essa ordem, um commit por US.

## Decisões

- Rascunho do Nexus, 2026-12-10, a pedido de Michel, depois do teste manual da spec 004.
- Spec aprovada por Michel em 2026-12-10, com as suposições do rascunho: painel começa
  escondido, Cmd+Shift+F alterna, trecho de 40 caracteres, Esc só tira o foco, ordem US20,
  US22, US21, US23.

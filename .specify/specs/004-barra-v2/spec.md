---
id: 004
feature: barra-v2
status: approved
created: 2026-12-09
updated: 2026-12-09
---

# Spec 004 — Barra v2: ícones, cores, busca navegável, painel recolhível e seleção

## Por quê

Michel testou a barra da spec 003 em 2026-12-09 com `CONTENT-startup.pdf` e listou seis
problemas:

1. Várias marcações aparecem no painel como "Trecho indisponível".
2. Os botões com texto ocupam espaço; Michel quer ícones.
3. A busca mostra só o primeiro resultado e não deixa ir ao próximo.
4. O painel de Anotações não pode ser escondido.
5. Destacar usa só amarelo; Michel quer amarelo, verde, laranja e rosa.
6. Não há botão para a ferramenta de seleção: selecionar texto para copiar, ou selecionar
   uma marcação para excluir.

## Diagnóstico (Nexus, 2026-12-09)

- **Trecho indisponível.** O motor lê o texto dos realces certo (sonda direta no
  `SelectionText`: "A trilha em um parágrafo"). As linhas vazias são `Link` (17 na Página 1)
  e `Popup` (34). Link não cobre texto. Popup é a janela de comentário filha do realce
  (`/Parent`): cada realce com comentário aparece duas vezes, e a cópia sai sem trecho. O
  export de Anotações tem o mesmo defeito.
- **Busca.** A navegação existe (`ActNextMatch`, Cmd+G; `ActPrevMatch`, Cmd+Shift+G), mas
  não tem botão nem item de menu. Enter no campo refaz a busca e volta à primeira
  ocorrência. O salto põe o topo da Página na vista; ocorrências na mesma Página não mexem
  a vista, e parece que nada aconteceu.
- **Seleção.** A ferramenta existe (`FerramentaSelecao`, tecla Escape) e copiar já funciona
  (`copia.go`). Falta o botão. Excluir Anotação não existe em nenhuma camada.
- **Cor.** O worker grava amarelo fixo (`worker/annotate.go`, `yellow`).

## O quê

- O painel e o export listam só Anotações com conteúdo para a pessoa: sem Popup e sem Link.
- Os botões da barra viram ícones, com a dica de texto e atalho que já existe.
- A busca ganha contador e botões de anterior e próxima. Enter avança.
- O painel pode ser recolhido e reaberto.
- Destacar ganha quatro cores.
- A barra ganha a ferramenta Selecionar, e uma Anotação selecionada pode ser excluída.

## User stories

### US14 — Painel sem linhas vazias (correção)

- AC14.1 `anotacoes.Monta` descarta `Popup` e `Link`. O comentário do Popup já chega pela
  Anotação pai (`Contents`). Teste: um realce com Popup filho vira uma linha só, com
  trecho. Um Link não vira linha. Negativo plantado: sem o filtro, o teste reprova.
- AC14.2 O export de Anotações usa a mesma lista e perde as mesmas linhas. O golden do
  export muda; a revisão humana dele é de Michel.
- AC14.3 O teto `MaxAnnotsListed` conta as linhas que ficam, depois do filtro.

### US15 — Caminhar pelos resultados da busca

- AC15.1 Ao lado do campo de busca: contador `i / n`, botão Anterior e botão Próxima. Sem
  resultado, o contador mostra `0 / 0` e os botões ficam desabilitados.
- AC15.2 Enter com o mesmo termo vai à próxima ocorrência, e Shift+Enter vai à anterior.
  Enter com termo novo refaz a busca. A regra é uma função pura (termo atual, termo do
  campo, Shift) que devolve buscar, próxima ou anterior. Teste dos três casos.
- AC15.3 Menu Visualizar ganha "Próxima ocorrência" (Cmd+G) e "Ocorrência anterior"
  (Cmd+Shift+G). As ações já existem no keymap.
- AC15.4 O salto põe o retângulo da ocorrência na vista, e não o topo da Página. Se o
  retângulo já está visível, a vista não mexe. Teste da função de rolagem: ocorrência
  abaixo da vista, acima da vista e dentro da vista.
- AC15.5 A ocorrência atual tem cor diferente das outras.
- AC15.6 Depois da última ocorrência, Próxima volta para a primeira. Depois da primeira,
  Anterior vai para a última.

### US16 — Ícones na barra

- AC16.1 Cada botão mostra um ícone no lugar do texto. A dica continua com o nome e o
  atalho (AC13.4).
- AC16.2 Os ícones são Material Symbols, em IconVG, copiados como dado para
  `internal/ui/icones`, com o aviso da licença Apache 2.0. Não entra módulo novo no
  `go.mod`. Ver a pergunta aberta 1.
- AC16.3 Teste: todo item de `domain.ToolbarItems` tem ícone, e todo ícone decodifica sem
  erro. Negativo plantado: um item sem ícone reprova.
- AC16.4 Os indicadores `P / N` e `Z%` continuam texto.

### US17 — Cores do destaque

- AC17.1 Cores: amarelo, verde, laranja e rosa. Os valores RGB moram em `domain` como
  dado, e o teste confere as quatro.
- AC17.2 Ao lado do botão Destacar, quatro amostras de cor. Clicar numa amostra escolhe a
  cor e a ferramenta Destacar. A amostra escolhida fica marcada.
- AC17.3 A cor escolhida vale até a pessoa trocar, dentro da sessão. O padrão é amarelo.
- AC17.4 O worker grava `/C` com a cor da Anotação pendente, e não amarelo fixo. Teste do
  worker: um realce verde grava `/C [0 ...]` com o valor verde. Negativo plantado: cor fixa
  reprova.
- AC17.5 Sublinhar continua com uma cor só. Ver a pergunta aberta 3.

### US18 — Painel recolhível

- AC18.1 Um botão na barra e o item Visualizar > "Painel de Anotações" mostram e escondem
  o painel. Atalho: Cmd+Option+A (ver a pergunta aberta 4).
- AC18.2 Painel escondido: a Página ocupa a largura toda, e o viewport usa a largura nova.
- AC18.3 O estado vale até a pessoa trocar, dentro da sessão. Ao abrir, o painel aparece.
- AC18.4 Teste: com o painel escondido, a largura da área da Página é a largura da janela.
  Negativo plantado: largura do painel descontada com o painel escondido reprova.

### US19 — Ferramenta Selecionar e excluir Anotação

- AC19.1 Um botão na barra escolhe a ferramenta Selecionar, a mesma da tecla Escape. Com
  ela, arrastar seleciona texto, e Cmd+C copia, como hoje.
- AC19.2 Com Selecionar, clicar sobre uma marcação seleciona a Anotação: ela ganha um
  contorno, e a linha do painel fica marcada. Clique fora tira a seleção.
- AC19.3 Delete ou Backspace exclui a Anotação selecionada. O item Editar > "Excluir
  Anotação" faz o mesmo.
- AC19.4 A exclusão é pendente, como a criação: entra na pilha de desfazer, e Cmd+Z a
  desfaz. O arquivo só muda ao salvar.
- AC19.5 Ao salvar, o worker remove a Anotação de `/Annots` e remove o Popup filho dela.
  Teste do worker: depois de salvar, a Anotação e o Popup somem, e as outras Anotações
  ficam iguais. Negativo plantado: remover só a Anotação, sem o Popup, reprova.
- AC19.6 A Anotação é achada pela chave canônica (`Key`), e não pelo índice em `/Annots`:
  o índice muda quando outra Anotação sai antes.
- AC19.7 Excluir a Anotação pendente, que ainda não foi salva, tira ela da lista de
  pendentes.

## Fora de escopo

- Cor da Nota e do Sublinhado.
- Trocar a cor de uma Anotação que já existe.
- Editar o comentário de uma Anotação.
- Excluir várias Anotações de uma vez.
- Lembrar a cor e o estado do painel entre sessões.

## Segurança

- Excluir é efeito destrutivo no arquivo. Fica pendente até salvar, e o desfazer cobre a
  sessão. O salvar continua atômico (`gravaAtomico`), então uma falha no meio não corrompe
  o PDF.
- A chave da Anotação vem do arquivo, que é entrada hostil. Uma chave que casa com mais de
  uma Anotação não exclui nada e registra o caso no log.
- Os ícones são dado copiado, sem código executável. O aviso da licença Apache 2.0 vai
  junto.

## Perguntas abertas (clarify)

1. Ícones: copiar o IconVG do Material Symbols como dado (sem módulo novo), usar o pacote
   `golang.org/x/exp/shiny/materialdesign/icons` (módulo novo, precisa da justificativa
   §2) ou desenhar à mão com `clip.Path`? Suposição: copiar como dado.
2. Botão só com ícone, ou ícone mais texto curto? Suposição: só ícone, e a dica mostra o
   nome.
3. Sublinhar também ganha as quatro cores? Suposição: não, só Destacar.
4. Atalho do painel: Cmd+Option+A? Suposição: sim.
5. Excluir pede confirmação? Suposição: não, porque o desfazer cobre e nada muda no
   arquivo antes de salvar.
6. Ordem de entrega: US14 (correção) primeiro, depois US15, US16, US18, US17 e US19.
   US19 é a maior, porque mexe no worker. Suposição: essa ordem, um commit por US.

## Decisões

- Rascunho do Nexus, 2026-12-09, a pedido de Michel, depois do teste manual da spec 003.
- Spec aprovada por Michel em 2026-12-09, com as suposições do rascunho: ícones copiados
  como dado, botão só com ícone, Sublinhar com uma cor, excluir sem confirmação, atalho
  Cmd+Option+A, ordem US14, US15, US16, US18, US17, US19.

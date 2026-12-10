---
spec: 005
status: approved
created: 2026-12-10
updated: 2026-12-10
---

# Plano 005 — Painel de busca

## Contexto técnico

- O adapter lê cada ocorrência em `readHit` (`internal/engine/pdfium/search.go`), com o
  índice do primeiro caractere (`FPDFText_GetSchResultIndex`) e o tamanho
  (`FPDFText_GetSchCount`). O trecho sai de `FPDFText_GetText` nesse mesmo ponto, limitado
  por `FPDFText_CountChars`.
- O fake do motor fica em `internal/engine/fake`.
- O estado da busca é `busca.Estado` (`internal/ui/busca`). O desenho atual é `barraBusca`
  em `internal/ui/window_busca.go`.
- O painel de Anotações é `colunaPainel` e `desenhaPainel`, com o atômico `painelVisivel` e
  a ação `ActTogglePanel`. O painel de busca copia esse desenho.

## Constitution check

- §2 Código: sem módulo novo.
- §3 Segurança: o trecho vem de arquivo hostil e passa por `domain.Sanitize` no adapter. O
  teto `MaxSearchListed` limita o desenho. O índice do trecho é limitado pelo número de
  caracteres da Página.
- §4 Testes: lógica em função pura, offline, com negativo plantado por teste novo.
- Regra da trava (`trava_test.go`): nada bloqueante com `e.mu` preso.

## Arquitetura

- US20: `engine.SearchHit` ganha `Antes`, `Termo` e `Depois`. Função pura no adapter,
  `janelaTrecho(inicio, tamanho, total, contexto)`, devolve os índices do trecho; o teste
  dela cobre começo, fim e meio da Página sem o motor.
- US22: `busca.MontaLista(ocorrencias, atual, teto)` devolve grupos por Página, a marca da
  atual e quantas linhas ficaram de fora.
- US21: atômico `painelBuscaVisivel`; `colunaBusca` à esquerda no Flex de
  `desenhaAreaPagina`; o campo e os botões saem da faixa de cima e entram no topo do
  painel. `ActFind` mostra o painel e foca o campo.
- US23: ação nova `ActToggleSearchPanel`, Cmd+Shift+F, no keymap e no menu Visualizar.

## Riscos

- Mudar `SearchHit` toca o adapter, o fake e quem lê a busca. Os testes de busca existentes
  continuam valendo e não podem ser editados.
- O layout com dois painéis estreita a Página. Em janela pequena a Página pode ficar
  estreita demais; fica para o teste manual.

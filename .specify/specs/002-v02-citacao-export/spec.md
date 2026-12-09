---
id: 002
feature: v02-citacao-export
status: approved
created: 2026-12-09
updated: 2026-12-09
---

# Spec 002 — Citação Markdown, export de Anotações e render progressivo (v0.2)

## Por quê

Michel lê apostila e edital no OpenLitePDF e estuda no Obsidian. Hoje o trecho marcado
sai do PDF só como texto puro (Cmd+C, AC9.8), sem a Página de onde veio. Para citar, ele
copia, volta ao PDF, confere a Página e digita a referência à mão. As Anotações ficam
presas no PDF; para revisar fora dele, não há lista.

Rolar o Documento mostra "carregando" a cada Página nova, porque a Página só é
renderizada quando entra na tela.

## O quê

- Copiar a Seleção ou uma Anotação como citação Markdown com a Página.
- Exportar todas as Anotações do Documento para um arquivo `.md`.
- Renderizar as Páginas vizinhas antes de o usuário chegar nelas.

Fonte do escopo: roadmap do `CONTEXT.md`, revisto por Michel em 2026-11-18.

## Nota de verificação

A regra da v0.1 continua: os AC rodam contra o modo headless, com o mesmo núcleo da UI
(ADR 0002). Comandos novos: `openlitepdf cite` e `openlitepdf export-annots`. Os dois
escrevem só em stdout; a CLI nunca grava arquivo de export. A UI é camada fina; o que só
existe na UI (atalho, menu, diálogo de salvar) entra no checklist manual do verify-report.

Exit codes, stdout e stderr: iguais aos da v0.1.

## User stories

### US10 — Citar com a Página

Como estudante, quero copiar um trecho já com a referência, para colar no Obsidian sem
voltar ao PDF.

Critérios de aceitação:
- AC10.1 `openlitepdf cite testdata/basic.pdf --page P --quads Q` devolve em stdout a
  citação no formato simples: cada linha do texto sob os quads prefixada por `> `, uma
  linha `>` vazia e a referência `> — basic.pdf, p. P`. Golden
  `testdata/golden/cite-simples.md`. Página é a Página do usuário (1-based), não o índice.
- AC10.2 `--format obsidian --vault DIR`: quando o PDF está dentro de `DIR`, a referência
  vira `> — [[REL#page=P|basic, p. P]]`, com `REL` o caminho relativo a `DIR` em barras
  `/`. PDF fora de `DIR` → cai no formato simples e avisa em stderr; exit 0.
- AC10.3 Texto hostil não escapa da citação (texto extraído é entrada não confiável,
  constituição §3). Tabela de casos no teste da função pura:
  - quebra de linha no texto nunca gera linha sem o prefixo `> `;
  - C0, C1 e bidi saem (mesma regra de `domain.Sanitize` da v0.1);
  - `[[`, `]]`, `|` e `#` do texto não viram link nem cabeçalho do Obsidian;
  - `<` e `>` não viram HTML;
  - nome de arquivo com `]]`, `|` ou `#` não quebra o wikilink da referência.
  Negativo plantado: a função sem escape reprova a tabela.
- AC10.4 Texto acima de 4.096 runas é cortado com `…` e a referência continua presente.
- AC10.5 `cite` de Anotação: `openlitepdf cite FILE --annot KEY` usa o texto sob os quads
  da Anotação e, se houver, acrescenta o comentário como linha `> Nota: ...`, com o mesmo
  escape. Chave inexistente → exit 2. `KEY` aceita a chave canônica ou o ID curto que o
  `export-annots` mostra (AC11.8); ID curto que casa com mais de uma Anotação → exit 2.
- AC10.6 UI (manual): Cmd+Shift+C copia a Seleção como citação; o painel de Anotações tem
  "Copiar como citação". O clipboard recebe só texto puro, como no AC9.8.
- AC10.7 A UI escolhe o formato sozinha: sobe do diretório do PDF (caminho canônico, links
  resolvidos) até achar uma pasta `.obsidian/`; achou → formato Obsidian com esse
  diretório como vault; chegou à raiz sem achar → formato simples. Teste da função pura
  sobre diretório temporário: PDF dentro, PDF fora, `.obsidian` como arquivo (não conta),
  e link simbólico para fora do vault (não conta como dentro). A busca só faz `stat`;
  nada dentro do vault é lido.

### US11 — Exportar as Anotações

Como estudante, quero levar todas as marcas de um PDF para uma nota, para revisar fora
do PDF.

Critérios de aceitação:
- AC11.1 `openlitepdf export-annots FILE` devolve em stdout um `.md` com título (nome do
  Documento), e uma seção por Anotação na ordem do painel (AC9.4): Página, tipo, trecho e
  comentário. `FILE` é uma cópia de `basic.pdf` anotada pelo próprio teste com
  `openlitepdf annotate` (highlight, sublinhado e nota em Páginas diferentes), sem fixture
  nova feita à mão. Golden `testdata/golden/export-annots.md`. Quando a T008 existir,
  `annots-preview.pdf` entra como segundo caso.
- AC11.2 Mesmo escape do AC10.3 em trecho e comentário; tabela de casos reaproveitada.
- AC11.3 Documento sem Anotações → `.md` só com o título e a linha "Sem anotações." e
  exit 0.
- AC11.4 Acima de 10.000 Anotações: export para em 10.000 com aviso em stderr, como o
  painel (AC6.12).
- AC11.5 `--format obsidian --vault DIR` usa a referência do AC10.2 em cada seção.
- AC11.6 Frontmatter YAML mínimo no topo: `source` (nome do arquivo do PDF), `pages`
  (total de Páginas) e `exported` (data ISO 8601). Valores sempre entre aspas duplas com
  escape de `"` e `\`, para nome de arquivo hostil não quebrar o YAML. Teste com nome
  contendo `"`, `:` e quebra de linha.
- AC11.7 UI (manual): Arquivo > Exportar Anotações… abre o diálogo de salvar do sistema
  (NSSavePanel), com nome padrão `<Documento> - anotações.md`. Grava só no caminho
  escolhido, com escrita atômica (temporário no mesmo diretório e rename). Nada é gravado
  se o usuário cancela.
- AC11.8 Cada seção do export mostra o ID curto da Anotação (linha `ID: xxxxxxxx`, 8
  dígitos hex do SHA-256 da chave canônica do painel), para o usuário achar o `KEY` do
  `cite --annot` (AC10.5). Decisão: Michel, 2026-12-09 (export, não `info --annots`).

### US12 — Rolar sem esperar

Como leitor, quero que a próxima Página já esteja pronta quando eu chegar nela.

Critérios de aceitação:
- AC12.1 Depois que a Página visível termina de renderizar e o render fica ocioso, as
  vizinhas (k−1 e k+1, na escala atual) são renderizadas em segundo plano e entram no
  cache. Teste de integração do agendador: após o render de k, o cache contém k−1 e k+1.
- AC12.2 Render de vizinha nunca atrasa a Página visível. Pedido da visível cancela a
  vizinha em andamento (contexto cancelado, sem marcar falha, como o AC de render
  cancelado da v0.1). Teste com motor fake lento.
- AC12.3 Vizinhas respeitam o orçamento do cache (AC1.6). Com orçamento menor que três
  Páginas, a visível nunca é despejada por uma vizinha.
- AC12.4 Os limites da v0.1 valem para vizinhas: 64 MP, 5 s por Página e teto de memória.
- AC12.5 Perf: rolar `perf-300p.pdf` Página a Página com pausa de 300 ms entre passos
  mostra a Página seguinte do cache em pelo menos 90% dos passos. RSS de pico continua
  abaixo de 600 MB.

## Fora de escopo

- Formulário, salvar intervalo de páginas, Módulo IA, OCR, assinatura: fora da v0.2
  (roadmap).
- Export em outros formatos (TXT, DOCX etc.): cortado no roadmap.
- Abrir a nota exportada no Obsidian ou escrever direto no vault.
- Render progressivo além de uma Página para cada lado (decidido por Michel).

## Segurança

- Texto extraído e comentário de Anotação são entrada não confiável. O escape do AC10.3
  é a fronteira; o Markdown gerado nunca carrega link, HTML ou wikilink vindo do PDF.
- Export grava só no caminho do diálogo de salvar (CONTEXT, "Escrita por versão").
- `--vault` só é lido para calcular o caminho relativo; nada é lido nem gravado dentro
  dele.

## Decisões

- Escopo da v0.2 = roadmap do CONTEXT (2026-11-18). Rascunho do Nexus, 2026-12-09.
- Clarify respondido por Michel em 2026-12-09:
  - vault descoberto pela pasta `.obsidian/` subindo do diretório do PDF (AC10.7);
  - atalho da citação: Cmd+Shift+C;
  - render progressivo: uma Página para cada lado;
  - export com frontmatter YAML mínimo (AC11.6).
- Spec aprovada por Michel em 2026-12-09.
- Comentário da nota fica dentro do bloco de citação, como `> Nota: ...` (AC10.5) →
  Nexus, suposição declarada, reversível.

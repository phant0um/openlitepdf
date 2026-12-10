---
id: 006
feature: busca-tolerante
status: approved
created: 2026-12-10
updated: 2026-12-10
---

# Spec 006 — Busca tolerante a acento, hífen e aspas

## Por quê

Michel pediu em 2026-12-10 para ver se o pdf.js ajuda o projeto. O que mais ajuda é a busca do
pdf.js (`web/pdf_find_controller.js`, Apache 2.0, a mesma licença do openlitepdf). Antes de
procurar, ela normaliza o texto da Página e o termo. Um leitor de textos em português precisa
achar "acao" em "ação" e "prototipo" em "proto-" no fim da linha e "tipo" na seguinte.

## Diagnóstico (Nexus, 2026-12-10)

Sonda com o motor real, num PDF de uma Página com quatro linhas: "a ação comeca aqui",
"proto-", "tipo de papel" e "“aspas” e fim". O PDF não ficou no repositório.

| Termo | Hoje | Esperado |
|---|---|---|
| `ação`, `AÇÃO` | 1 | 1 |
| `acao` | 0 | 1 |
| `prototipo` | 0 | 1 |
| `proto-tipo`, `proto tipo` | 0 | 0 (ver a pergunta aberta 3) |
| `"aspas"` (aspas retas) | 0 | 1 |
| `comeca aqui proto` (atravessa a linha) | 1 | 1 |

- **Busca hoje.** `pdfium/search.go` chama `FPDFText_FindStart` com `Flags: 0`. O PDFium ignora a
  caixa e troca a quebra de linha por espaço, mas não tira acento, não junta a palavra partida
  e não iguala as aspas.
- **Hífen de fim de linha.** O PDFium devolve o hífen de fim de linha como U+FFFE, sem o "\n".
  A sonda leu "proto" + U+FFFE + "tipo".
- **Defeito de passagem.** U+FFFE chega ao trecho da lista (US20) porque `domain.Sanitize` não o
  remove. A lista mostra um caractere inválido no meio da palavra.
- **Dependência.** `golang.org/x/text` já está no `go.mod` como dependência direta. O pacote
  `unicode/norm` (NFD) não pede dependência nova.
- **Posições.** `FPDFText_CountRects(início, tamanho)` e `FPDFText_GetRect` já dão os
  retângulos de uma faixa de caracteres (`readHit`). Uma ocorrência achada no texto
  normalizado só precisa voltar ao índice de caractere original.

## O quê

- A busca casa o termo e o texto da Página depois de normalizar os dois. Acento, caixa, aspas
  tipográficas, hífen de fim de linha e espaços repetidos deixam de separar o termo do texto.
- O realce, o trecho da lista e o salto continuam no lugar certo: a ocorrência volta aos
  índices do texto original.
- O trecho da lista não mostra U+FFFE.

## User stories

### US24 — Normalização pura

- AC24.1 Uma função pura `Normaliza(s string) (string, []int)` devolve o texto normalizado e,
  para cada rune dele, o índice da rune de origem. Ela fica fora do adapter, para ser testada
  sem o PDFium.
- AC24.2 Regras, na ordem:
  1. NFD, depois remove as marcas combinantes (categoria Mn): "ação" vira "acao".
  2. Caixa: tudo em minúscula, com `unicode.ToLower` rune a rune, para não mudar o tamanho.
  3. Aspas e traços: ‘ ’ ‚ ‛ viram `'`, “ ” „ ‟ viram `"`, e U+2010 e U+2011 viram `-`.
  4. Hífen de fim de linha: U+FFFE some, e as duas metades se juntam.
  5. Espaço: qualquer espaço Unicode, "\r" e "\n" viram um espaço só, e espaços seguidos
     viram um.
- AC24.3 O termo passa pela mesma função. Termo que fica vazio depois de normalizar dá lista
  vazia, sem erro.
- AC24.4 Testes de tabela para cada regra, e um teste do mapa: o índice de cada rune
  normalizada aponta para a rune certa da origem, inclusive depois de uma rune decomposta e de
  um U+FFFE removido. Negativo plantado: um mapa sem o ajuste do U+FFFE desloca o índice e
  reprova.

### US25 — Motor usa a normalização

- AC25.1 `searchPage` lê o texto da Página inteira uma vez (`FPDFText_GetText`, de 0 a
  `CountChars`), normaliza o texto e procura o termo normalizado com `strings.Index`. Cada
  ocorrência volta pelo mapa a `(início, tamanho)` em caracteres da Página.
- AC25.2 Os retângulos saem de `FPDFText_CountRects` e `FPDFText_GetRect` com o início e o
  tamanho originais, como hoje. O trecho (US20) usa os mesmos índices.
- AC25.3 A tabela do Diagnóstico vira teste de integração com uma fixture nova gerada por
  `testdata/gen`, com fonte WinAnsi para ter "ç" e "ã". Negativo plantado: voltar a
  `FPDFText_FindStart` reprova as linhas `acao`, `prototipo` e `"aspas"`.
- AC25.4 Continuam valendo os tetos de hoje: `maxQueryRunes`, `maxSearchHits` com
  `ErrSearchTruncated`, o prazo por Página e o cancelamento entre Páginas.
- AC25.5 Desempenho: buscar um termo em `perf-300p.pdf` não pode levar mais que o dobro do
  tempo de hoje. Medir antes e depois, com a mesma máquina, e registrar os dois números.
- AC25.6 O fake do motor (`engine/fake`) usa a mesma `Normaliza`, para os testes da UI verem
  a mesma regra.

### US26 — Trecho sem U+FFFE

- AC26.1 O trecho da lista mostra o hífen de fim de linha como "-": "proto-tipo". Ver a
  pergunta aberta 2.
- AC26.2 Teste com a fixture da US25: o `Depois` de "papel" não contém U+FFFE. Negativo
  plantado: o trecho sem a troca reprova.

## Fora de escopo

- Opções na tela: diferenciar acento, diferenciar caixa, palavra inteira.
- Regex e busca de várias palavras em qualquer ordem.
- Ligaduras (ﬁ, ﬂ) e frações (½), que o pdf.js também trata (pergunta aberta 4).
- Línguas CJK e silabários Hangul, que o pdf.js trata com regras próprias.
- Espera de 250 ms enquanto a pessoa digita.

## Segurança

- O texto da Página é entrada hostil. A normalização só lê e devolve runes. O mapa de índices
  nunca aponta para fora do texto de origem. Teste: todo índice do mapa fica entre 0 e o
  tamanho da origem.
- O texto inteiro da Página vem num buffer só. `CountChars` limita o tamanho, e o prazo por
  Página continua valendo. Uma Página gigante (`hostile-giant-page.pdf`) não pode estourar o
  prazo nem a memória. Teste com essa fixture.
- O termo continua passando por `validQuery` antes de normalizar. Controle e bidi continuam
  sendo recusados.
- Licença: a implementação é nossa, em Go, e usa o pdf.js só como referência de regras. Nenhum
  código do pdf.js é copiado. O comentário da função cita o arquivo de origem das regras.

## Perguntas abertas (clarify)

1. Ignorar acento sempre, sem opção na tela? Suposição: sim. Quem busca "ação" acha também
   "acao", e isso não atrapalha a leitura.
2. O trecho mostra o hífen de fim de linha como "-" ("proto-tipo") ou junta a palavra
   ("prototipo")? Suposição: "-", porque é o que está impresso na Página.
3. `proto-tipo` (com hífen) acha "proto-" + "tipo" na linha seguinte? Suposição: não. O
   hífen de fim de linha some na normalização, como no pdf.js. Quem busca com hífen procura
   um hífen de verdade.
4. Ligaduras (ﬁ vira "fi") entram agora? Suposição: não, ficam para depois. A sonda não testou
   ligaduras, e o PDFium pode já expandi-las.
5. Ordem de entrega: US24 (função pura), US26 (trecho) e US25 (motor). Suposição: essa
   ordem, um commit por US.

## Decisões

- Rascunho do Nexus, 2026-12-10, a pedido de Michel, depois de analisar o pdf.js e o SumatraPDF.
  O SumatraPDF (GPLv3, C++, Win32 e MuPDF) não entra: a licença não combina com Apache 2.0 e o
  motor é outro.
- Spec aprovada por Michel em 2026-12-10, com as suposições do rascunho: acento ignorado
  sempre, hífen de fim de linha como "-" no trecho, `proto-tipo` não acha a palavra partida,
  ligaduras depois, ordem US24, US26, US25.
- Medida da AC25.5 (T603, 2026-12-10), `perf-300p.pdf`, mediana de 7 buscas na mesma máquina:
  "pagina" (300 ocorrências) caiu de 38 ms para 26 ms; "ausente" (0 ocorrências) caiu de 23 ms
  para 20 ms. Ler o texto da Página uma vez custa menos que as chamadas de busca do PDFium.

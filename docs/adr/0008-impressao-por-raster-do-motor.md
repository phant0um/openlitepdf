# ADR 0008 — Impressão por raster do motor WASM

- **Status:** Aprovado (2026-12-09)
- **Data:** 2026-11-29
- **Decisor:** Michel (aprovado em 2026-12-09)

## Contexto

Michel incluiu imprimir (Cmd+P) na v0.1 em 2026-11-29. O caminho mais curto no macOS é o PDFKit (`PDFDocument.printOperation`). Mas o PDFKit faz parse do PDF dentro do processo do app, em código nativo. O ADR 0001 proíbe exatamente isso: PDF não confiável só é lido pelo motor em WASM. Entregar o arquivo ao CUPS (`lpr`) ou ao Preview.app também põe outro parser sobre o PDF hostil, fora do nosso controle de limites.

## Decisão

- A impressão rasteriza cada Página com o mesmo motor PDFium em WASM, com as flags `FPDF_ANNOT | FPDF_PRINTING`.
- Resolução de 300 dpi, reduzida para caber no limite de 64 MP por Página. Timeout de 5 s por Página e teto de memória do motor valem como no render de tela.
- A ponte Objective-C (ADR 0003) cria um `NSPrintOperation` com uma `NSView` que pede cada Página rasterizada ao Go sob demanda (`knowsPageRange:`, `rectForPage:`, `drawRect:`). O painel de impressão é o nativo do sistema, com intervalo de páginas, cópias e "Salvar como PDF".
- Documento com alteração não salva: o app pergunta "Salvar e imprimir" ou "Cancelar". Imprime-se só o que está gravado, para o papel nunca divergir do arquivo.

## Alternativas

- (a) PDFKit `printOperation`: impressão vetorial e menos código. Rejeitada porque faz parse nativo in-process, contra o ADR 0001.
- (b) `lpr` ou Preview.app: zero código de impressão. Rejeitada porque passa o PDF hostil a outro parser, sem os limites de 64 MP, 5 s e memória.
- (c) Exportar páginas como PDF raster e imprimir esse PDF: dois passos e arquivo temporário extra. Sem ganho sobre a decisão.

## Consequências

- (+) Um único parser de PDF no app, com os mesmos limites do render de tela.
- (−) Texto impresso em raster de 300 dpi é menos nítido que vetorial, e o job de impressão fica maior. Aceito para uso pessoal.
- (−) A ponte Objective-C cresce: além de drop, menu e `setDocumentEdited:`, passa a ter a `NSView` de impressão.
- (−) "Salvar como PDF" no painel gera um PDF raster, sem texto selecionável.

## Critério de revisão

- Impressão a 300 dpi ilegível em uso real, ou job lento demais (mais de 2 s por Página): avaliar 600 dpi ou vetorial com parser isolado.

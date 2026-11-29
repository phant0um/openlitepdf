# CONTEXT — OpenLitePDF

Glossário e decisões da F0. Frases curtas. Fonte de verdade para termos.

## Produto

- **OpenLitePDF** é um leitor e editor/anotador de PDF para desktop, escrito em Go.
- É uma alternativa leve a Foxit e Adobe Reader.
- Uso pessoal. Repo público. Licença Apache-2.0.
- Binário: `openlitepdf`.
- Plataforma v0.1: só macOS arm64.

## Glossário

- **Documento**: arquivo PDF aberto no app.
- **Página**: uma unidade de renderização de um Documento. Numerada a partir de 1.
- **Anotação**: marca gravada no próprio PDF. Tipos:
  - **highlight**: marca-texto sobre trecho.
  - **nota**: comentário ancorado em um ponto ou área.
  - **sublinhado**: linha sob trecho.
- **Seleção**: trecho de texto escolhido pelo usuário numa Página.
- **Citação**: par de Página e trecho. Usada pelo módulo IA. Clicável só após validada contra Página existente no Documento.
- **Motor de render**: biblioteca que desenha Páginas e extrai texto. É o PDFium compilado para WASM, rodando no wazero via `go-pdfium` (ADR 0001).
- **Trecho**: texto da Página sob a geometria de uma Anotação (QuadPoints ou Rect). Pode faltar (PDF escaneado, marca de outro leitor). Nunca é preenchido com o comentário.
- **Comentário**: texto que o usuário escreveu na Anotação (`/Contents`). Campo separado do Trecho.
- **Export**: gravação de dados do Documento em outro arquivo. Na v0.2, só as Anotações em Markdown.
- **Posição de leitura**: Página, rolagem e zoom do Documento. Estado da UI, nunca gravado no PDF.
- **Módulo IA**: recurso opcional da v0.3. Fala com Ollama local. Sem ele, o app funciona igual.

## Decisões da F0

- **Motor de PDF**: PDFium via `github.com/klippa-app/go-pdfium` (MIT), em WASM (ADR 0001). Serve para render e extração de texto.
- **Gravação de Anotação**: `github.com/pdfcpu/pdfcpu` (Apache-2.0). Roda num subprocesso worker do próprio binário, com GOMEMLIMIT (limite mole), kill no timeout e kill pelo pai acima de 1 GB de RSS.
- **UI**: Gio, com ponte Objective-C só para drop, menu nativo e `setDocumentEdited:` (ADR 0003).
- **Linguagens**: Go no produto; Objective-C só na ponte; `sh` POSIX nos gates (Go quando o gate precisar de parser). Sem TS/Bun nem WebView: furam o gate de 40 MB e põem JS perto de PDF hostil. Swift só como plano B da UI inteira (SwiftUI/AppKit sobre o núcleo headless do ADR 0002), se um requisito concreto que o Gio não atende virar obrigatório, como VoiceOver. Nesse caso, Swift substitui a ponte Objective-C; as duas não convivem. Decidido por Michel em 2026-11-18.
- **Licenças**: permissivas (MIT, BSD, Apache-2.0). AGPL e GPL proibidas. MuPDF e go-fitz foram rejeitados por licença. Projetos GPL (Sioyek, PDF Arranger) servem só como referência de experiência, nunca como código.
- **Roadmap** (revisto por Michel em 2026-11-18):
  - v0.1: ler, navegar, buscar texto, highlight, nota, sublinhado, salvar Anotação no próprio PDF, painel de Anotações, retomar Posição de leitura e voltar após salto, copiar Seleção (Cmd+C) e imprimir (Cmd+P, raster do motor, ADR 0008).
  - v0.2: copiar Seleção ou Anotação como citação Markdown com Página; exportar as Anotações para `.md`; render progressivo de páginas vizinhas. Formato simples (`Edital.pdf, p. 12`) ou Obsidian (`[[caminho.pdf#page=12|Edital, p. 12]]`), este só quando o caminho relativo ao vault for conhecido.
  - Condicional, só se for motivo recorrente para voltar ao Foxit: preencher formulário; salvar intervalo de páginas como novo PDF.
  - Depois, sem promessa: Módulo IA opcional (resumo e Q&A com Citação clicável, sem chat livre); OCR; assinatura (definir antes se é visual ou digital, são entregas diferentes).
  - Cortado: editar texto do PDF; Export para TXT, DOCX, XLSX e PPTX. Motivo: não há lib Go madura com fidelidade de layout, e nenhum desses substitui um uso real hoje.
- **Critério "leve"** (medido na seção Performance da constituição; metas do ADR 0004):
  - binário menor que 40 MB;
  - abrir PDF de 300 páginas em menos de 1 s (cache quente) e 1,5 s (frio);
  - RSS menor que 250 MB na página 1 e pico menor que 600 MB percorrendo o Documento;
  - comparação com o Foxit nos mesmos PDFs e operações, registrada no verify-report;
  - máquina de referência: MacBook arm64 com 24 GB.
  - Módulo IA é medido à parte. Processo Ollama não conta.
- **Modelo de ameaça**: ver seção 3 da constituição.
  - Entradas não confiáveis: o PDF, o texto extraído e a resposta do LLM.
  - Texto do PDF enviado ao LLM é dado, nunca instrução.
  - A IA não tem tools nem efeitos. Só devolve texto exibido.
  - Ollama só em 127.0.0.1. Host remoto só com opt-in explícito.
  - Motor roda em WASM (wazero), nunca cgo in-process. Nenhum diretório montado; o Documento entra por `io.ReadSeeker`. Cache de compilação em `~/Library/Caches/OpenLitePDF/wazero` (0700). Ver docs/adr/0001-isolamento-motor-wasm.md (aceito, revisão no spike F3).
  - Limites: arquivo 500 MB; 10.000 páginas; 64 MP por render; 5 s por Página; 1 GB de memória do motor. Calibrados no spike F3.
  - JavaScript, XFA e ações de formulário nunca rodam. Launch, GoToR e ImportData são ignorados. Link URI só abre com clique e confirmação.
  - Referências externas nunca são resolvidas.
- **Escrita de Anotação**: atômica, por temp + rename. Antes do primeiro save da sessão, o original vai para backup em `~/Library/Application Support/OpenLitePDF/backups/`, em subdiretório pelo hash do caminho canônico (últimos 5 por subdiretório).
- **Escrita por versão**: v0.1 grava só no arquivo aberto, nos temporários, no backup, no cache de compilação do motor e, só pela UI, no estado de leitura em `~/Library/Application Support/OpenLitePDF/state.json` (0600). O estado guarda Posição de leitura por hash do caminho canônico, nunca o caminho em claro nem conteúdo do Documento. A CLI headless não lê nem grava esse arquivo, então o AC7.5 não muda. Export (v0.2) grava só no caminho escolhido no diálogo de salvar.

## Decisões vigentes

ADRs não são editados depois de aceitos. Quando um posterior muda um anterior, vale o posterior:

- ADR 0001 manda abrir "ADR 0003" para o plano B do motor. O número 0003 foi usado pela UI. Plano B do motor, se vier, ganha o próximo número livre.
- ADR 0002 diz "Exit 3 reservado, sem caso na v0.1". Vale o ADR 0006: exit 3 = `sandbox-exec` ausente.
- RSS < 150 MB (F0) foi substituído pelas metas do ADR 0004 (250/600 MB).
- "Gio ou Fyne" (F0) foi fechado pelo ADR 0003: Gio.
- ADR 0008 (impressão por raster) é proposta.
- ADR 0007 é proposta. Não entra nos critérios de entrega do leitor.

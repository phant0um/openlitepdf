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
- **Motor de render**: biblioteca que desenha Páginas e extrai texto. É o PDFium, via `go-pdfium`.
- **Export**: gravação do conteúdo de um Documento em outro formato (MD, TXT, DOCX, XLSX, PPTX). Entra na v0.2.
- **Módulo IA**: recurso opcional da v0.3. Fala com Ollama local. Sem ele, o app funciona igual.

## Decisões da F0

- **Motor de PDF**: PDFium via `github.com/klippa-app/go-pdfium` (MIT). Serve para render e extração de texto.
- **Gravação de Anotação**: `github.com/pdfcpu/pdfcpu` (Apache-2.0). Roda num subprocesso worker do próprio binário, com GOMEMLIMIT (limite mole), kill no timeout e kill pelo pai acima de 1 GB de RSS.
- **UI**: Gio ou Fyne. [ABERTO: decidir em F3 com spike].
- **Licenças**: permissivas (MIT, BSD, Apache-2.0). AGPL e GPL proibidas. MuPDF e go-fitz foram rejeitados por licença.
- **Roadmap**:
  - v0.1: ler, navegar, buscar texto, highlight, nota, sublinhado, salvar Anotação no próprio PDF.
  - v0.2: editar texto do PDF, assinar, preencher formulário, exportar para MD, TXT, DOCX, XLSX, PPTX.
  - v0.3: Módulo IA opcional. Resumo de Documento ou Seleção e Q&A com Citação clicável. Sem chat livre. OCR de PDF escaneado [ABERTO].
- **Riscos registrados (v0.2)**: edição de texto e Export para DOCX/XLSX com fidelidade de layout são difíceis. Não há lib Go madura para PDF→DOCX/XLSX.
  - Spike antes da spec do v0.2 [ABERTO].
  - Alternativa: conversor externo opcional, como LibreOffice headless, chamado só se já estiver instalado.
- **Critério "leve"** (medido na seção Performance da constituição):
  - binário menor que 40 MB;
  - abrir PDF de 300 páginas em menos de 1 s;
  - RSS menor que 150 MB;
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
- **Escrita por versão**: v0.1 grava só no arquivo aberto, nos temporários, no backup e no cache de compilação do motor. Export (v0.2) grava só no caminho escolhido no diálogo de salvar.

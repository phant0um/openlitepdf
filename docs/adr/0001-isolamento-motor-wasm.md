# ADR 0001 — Isolamento do motor PDF via WebAssembly

- **Status:** Aceito (condicionado à medição no spike F3)
- **Data:** 2026-11-16
- **Decisor:** Michel (confirmação humana na sessão de 2026-11-16)

## Contexto

O motor de render usa PDFium, via `github.com/klippa-app/go-pdfium` (MIT).
PDFium lê PDF não confiável. Um parser C++ que falha na memória, rodando
dentro do processo do app, derruba o app ou o compromete.

## Decisão

PDFium roda em WebAssembly, no runtime wazero (pure Go), pelo modo
`webassembly` do go-pdfium. Nunca cgo in-process.

## Regras obrigatórias

- Montar só o arquivo aberto, ou nenhum diretório. Fato do README do
  go-pdfium: o modo WASM expõe o disco inteiro por padrão.
- Teto de memória para o motor.
- `WithCloseOnContextDone` para que o timeout pare o motor.
- Uma instância por Documento, ou reciclagem. WASM não devolve memória ao
  sistema.

## Alternativas

- **(a) cgo single-thread in-process.** Rejeitada: crash do parser derruba o app.
- **(b) cgo multi-threaded em subprocesso (go-plugin/gRPC).** Plano B.
- **(c) MuPDF / go-fitz.** Rejeitada: AGPL.

## Consequências

- (+) Crash isolado vira erro Go.
- (+) Sem dylib nativa. Binário único, com WASM embutido via `go:embed`.
- (−) Cerca de 2x mais lento que cgo nativo, segundo o README do go-pdfium.
- (−) Memória não é devolvida até fechar a instância.
- (−) Quirks específicos de macOS do PDFium podem não funcionar.

## Critério de revisão

O spike F3 mede:

- abrir PDF de 300 páginas: meta < 1 s, com cache de compilação do wazero;
- RSS: meta < 150 MB.

Se a meta furar, abrir ADR 0002 avaliando o plano B.

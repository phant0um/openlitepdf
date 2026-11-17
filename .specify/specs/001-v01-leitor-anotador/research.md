# Research 001 — UI, pdfcpu e go-pdfium

Data: 2026-11-16.
Fonte: pesquisa do scout via GitHub e pkg.go.dev. Itens marcados "verificado pelo Nexus" foram reconferidos via `gh api`.
Legenda: null = não verificado.

API reconferida pelo Nexus nas tags v0.16.4 (pdfcpu) e v1.21.4 (go-pdfium) via `gh api ?ref=`: `AddAnnotationsAsIncrement`, `Annotations`, `OpenDocument.FileReader`, `Config.FSConfig`, `Config.RuntimeConfig` existem. `FSConfig` nil → monta `/`.

## 1. UI — Gio vs Fyne

| Item | Gio | Fyne |
|---|---|---|
| Licença | UNLICENSE/MIT | BSD-3-Clause |
| Versão | v0.10.3 (2026-09-28) | v2.8.2 (2026-10-12) |
| Imagem | `widget.Image` com `paint.ImageOp` | `canvas.NewImageFromImage` |
| Overlay e seleção | Canvas por pixel (clip, paint, pointer) facilita overlay e seleção | Zoom e seleção de texto sobre imagem seriam widget próprio |
| Diálogo nativo | Via `gioui.org/x/explorer` | Null no macOS |
| Drop do Finder | Não confirmado em release (PRs gioui/gio#198 e #111) | `Window.SetOnDropped` existe |
| Menu nativo | Não encontrado (null) | `SetMainMenu` existe |
| HiDPI | Via `FrameEvent.Metric` | — |

Ambos:
- cgo no macOS [hyp].
- Tamanho de binário: null.

Recomendação do scout (confiança baixa): Gio se o v0.1 aceitar abrir só por diálogo. Decidir no spike F3.

## 2. pdfcpu v0.16.4 (Apache-2.0, 2026-10-27)

- Funções: `AddAnnotations`, `AddAnnotationsAsIncrement(c, rws io.ReadWriteSeeker, …)`, `AddAnnotationsMap*`, `Annotations(c, rs, …)`, `RemoveAnnotations*` (verificado pelo Nexus).
- Todas as funções recebem `context.Context` (assinatura verificada); efeito durante o parse [hyp, suposição 12]. O worker em subprocesso continua necessário para memória e crash (constitution §3).
- Incremental exige PDF ≥ 1.4 (erro "incremental writing not supported for PDF version < V1.4").
- Tipos: `NewHighlightAnnotation`, `NewUnderlineAnnotation`, `NewTextAnnotation`. Tipo `types.QuadPoints`: null.

## 3. go-pdfium v1.21.4 (MIT)

- Abertura: `requests.OpenDocument{File, FilePath, FileReader io.ReadSeeker, FileReaderSize, Password}` (verificado pelo Nexus).
- FS: `webassembly.Config.FSConfig`. O padrão monta `/` inteiro.
- Texto: `FPDFText_GetCharBox`, `FPDFText_GetCharIndexAtPos`, `FPDFText_FindStart`, `GetPageTextStructured`.
- Render: `RenderPageInDPI`, `RenderPageInPixels` → `*image.RGBA`.
- Anotações: `FPDFPage_GetAnnotCount`, `FPDFAnnot_GetAttachmentPoints`, flag `FPDF_RENDER_FLAG_ANNOT`.
- Memória: sem campo de teto no Config. Instância até 4 GB. Não devolve memória. go-pdfium expõe `Config.RuntimeConfig wazero.RuntimeConfig` (verificado); efeito de `WithMemoryLimitPages` [hyp, suposição 6].
- Timeout: `GetInstanceWithContext` + `WithCloseOnContextDone`.
- Desempenho: WASM ≈ 2,08× mais lento que nativo.
- `pdfium.wasm`: 5.828.543 bytes. Sem XFA/V8 nos pré-compilados segundo o README.

## 4. Preview.app

- Sem fonte sobre incremental vs reescrita.
- [hyp] reescreve.

## 5. Não verificado (null)

- Licenças transitivas de Gio e Fyne.
- Tamanho de hello-world e cgo.
- Virtualização de lista.
- Menu nativo Gio.
- Diálogo nativo Fyne.
- Tipo `types.QuadPoints`.
- Preview.

## 6. Fontes

| Fonte | Versão / uso |
|---|---|
| raw.githubusercontent.com/pdfcpu/pdfcpu/master/pkg/api/annotation.go | pdfcpu, master |
| raw.githubusercontent.com/pdfcpu/pdfcpu/master/pkg/pdfcpu/model/annotation.go | pdfcpu, master |
| api.github.com/repos/pdfcpu/pdfcpu | metadados pdfcpu |
| api.github.com/repos/klippa-app/go-pdfium | metadados go-pdfium |
| raw.githubusercontent.com/klippa-app/go-pdfium/main/README.md | go-pdfium, main |
| github.com/gioui/gio/pull/111 | Gio, PR de drop |
| raw.githubusercontent.com/klippa-app/go-pdfium/main/webassembly/webassembly.go | go-pdfium, main |
| raw.githubusercontent.com/klippa-app/go-pdfium/main/requests/requests.go | go-pdfium, main |
| raw.githubusercontent.com/klippa-app/go-pdfium/main/NATIVE_VS_WEBASSEMBLY.md | go-pdfium, main |
| api.github.com/repos/fyne-io/fyne/releases/latest | Fyne, última release |
| raw.githubusercontent.com/fyne-io/fyne/master/go.mod | Fyne, master |
| raw.githubusercontent.com/fyne-io/fyne/master/LICENSE | Fyne, master |
| raw.githubusercontent.com/fyne-io/fyne/master/window.go | Fyne, master |
| github.com/gioui/gio/pull/198 | Gio, PR de drop |
| pkg.go.dev/gioui.org/widget | Gio, pacote widget |
| pkg.go.dev/gioui.org/x/explorer | Gio, diálogo |
| eclecticlight.co/2025/08/14/inside-pdf-annotations/ | anotações PDF (referência) |

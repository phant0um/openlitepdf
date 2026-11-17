# F3 — Spike de UI (onda 3a: Gio)

Escopo: código descartável em `spike/ui-gio/`. Build verificado, janela **não aberta**
(o humano testa). Validação visual pendente — ver checklist abaixo.

## Gio

**Versões:** `gioui.org v0.10.3`, `gioui.org/x v0.10.3` (última tag disponível no proxy na data), Go 1.26.4 darwin/arm64.

**Tamanho do binário:** 6.0 MB (`go build -ldflags="-s -w"`), 755 pacotes em `go list -deps`.

**cgo:** **sim, obrigatório.** `CGO_ENABLED=0 go build` falha com `undefined: Functions` em `gioui.org/internal/gl/util.go`.
Pacotes com cgo: `gioui.org/app`, `gioui.org/internal/gl`, `gioui.org/gpu/internal/metal`, `gioui.org/internal/cocoainit`, `gioui.org/x/explorer`.

**Frameworks linkados (otool -L):** QuartzCore, Metal, AppKit, libobjc, libresolv, CoreFoundation, Foundation, CoreGraphics, libSystem.

**APIs usadas (v0.10.3):** `app.Window.Option`, `FrameEvent.Source` (`input.Source`), `Source.Event(pointer.Filter | key.Filter)`,
`Source.Execute(key.FocusCmd)`, `event.Op`, `paint.NewImageOp`, `layout.List`, `clip.Rect`, `explorer.NewExplorer` / `ChooseFile`.

| Recurso | Suportado (sim/não/parcial) | Evidência (API usada ou comentário) |
|---|---|---|
| Imagem grande + rolagem | sim (compilado, não executado) | `layout.List` vertical com 50 itens; `paint.NewImageOp` + `clip.Rect` (1224×1584 px desenhados em dp) |
| Zoom (0.5x–3x) | sim (compilado, não executado) | `setZoom` clampa `scale` e chama `Invalidate`; tamanho da página = `gtx.Dp(612*scale)` |
| Overlay / seleção | sim (compilado, não executado) | `pointer.Press/Drag/Release` por página via `event.Op(tag)`; retângulo `paint.ColorOp{NRGBA 255,220,0,110}` por cima; soltar mantém |
| Diálogo nativo (Cmd+O) | parcial | `explorer.ChooseFile("pdf")`; a API devolve `io.ReadCloser`, não caminho. Se for `*os.File`, sai `Name()`; senão imprime só o tipo. Caminho não verificado em execução |
| Drop do Finder | não | `// DROP: não suportado nesta versão` em `main.go`. `io/transfer` é DnD interno do Gio, não arquivo do Finder; sem registro de tipos arrastáveis no `app/` macOS |
| Menu nativo | não | `// MENU: não suportado` em `main.go`; nenhuma API de menu no `app` v0.10.3 |
| Atalhos Cmd | parcial | `key.Filter{Focus, Name, Required: key.ModCommand}` com nomes `"="`, `"-"`, `"O"`. Nomes de tecla e foco no tag raiz não verificados em execução |
| HiDPI | pendente (verificar em Retina) | Desenho em dp (Gio escala pelo fator da tela); nitidez não medida sem rodar |

## Fyne

pendente (onda 3b)

## Como rodar (humano)

```
cd ~/Dev/projetos/openlitepdf/spike/ui-gio && go run .
```

## Checklist manual do humano

- [ ] Abrir: janela 1000×800, título "OpenLitePDF spike (Gio)"
- [ ] Rolar 50 páginas até o fim sem travar
- [ ] Zoom: Cmd+= e Cmd+- mudam a escala, limitada entre 0.5x e 3x
- [ ] Arrastar seleção: retângulo amarelo aparece sobre a página e fica após soltar
- [ ] Cmd+O: abre diálogo nativo; caminho aparece no stderr
- [ ] Arrastar PDF do Finder para a janela: esperado não funcionar (DROP não suportado)
- [ ] Nitidez Retina: texto sintético nítido em 2x

## Notas

- `testdata/page.png` não existe; a página é gerada em memória (faixas cinza sobre branco).
- Nada foi executado: só build. Os resultados "sim" são de compilação, não de comportamento.

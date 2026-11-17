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

**Versões:** `fyne.io/fyne/v2 v2.8.2`, Go 1.26.4 darwin/arm64.

**Tamanho do binário:** 22.1 MB (`go build -ldflags="-s -w"`), 326 pacotes em `go list -deps .`.

**cgo:** **sim, obrigatório.** `CGO_ENABLED=0 go build` falha (exit 1) com `build constraints exclude all Go files` em `github.com/go-gl/gl/v2.1/gl`.
Pacotes com cgo: `runtime/cgo`, `fyne.io/fyne/v2/internal/app`, `fyne.io/fyne/v2/internal/widget`, `github.com/jeandeaual/go-locale`, `github.com/go-gl/gl/v2.1/gl`, `fyne.io/systray`, `github.com/go-gl/glfw/v3.4/glfw`, `fyne.io/fyne/v2/internal/driver/glfw`, `fyne.io/fyne/v2/app`.

**Frameworks linkados (otool -L, primeiras 15 linhas):** Foundation, UserNotifications, libobjc, libresolv, AppKit, CoreFoundation, Cocoa, IOKit, CoreVideo, OpenGL, Security, libSystem, CoreGraphics, CoreServices.
Observação: o backend é GLFW + OpenGL (`OpenGL.framework`); Metal não aparece na lista, diferente do Gio.

**APIs usadas (v2.8.2):** `app.New`, `a.NewWindow`, `canvas.NewImageFromImage` (`FillMode = ImageFillContain`), `canvas.NewRectangle`,
`container.NewVScroll` / `NewVBox`, `widget.BaseWidget` + `ExtendBaseWidget`, `desktop.Mouseable` (`MouseDown`), `fyne.Draggable` (`Dragged`, `DragEnd`),
`canvas.AddShortcut` com `desktop.CustomShortcut{KeyName, Modifier: fyne.KeyModifierSuper}`, `w.SetOnDropped`, `w.SetMainMenu`, `dialog.NewFileOpen` + `SetFilter(storage.NewExtensionFileFilter)`.

| Recurso | Suportado (sim/não/parcial) | Evidência (API usada ou comentário) |
|---|---|---|
| Imagem grande + rolagem | sim (compilado, não executado) | `container.NewVScroll(NewVBox)` com 50 `pageWidget`; cada um com `canvas.Image` Contain, 612×792 dp (1224×1584 proporcional) |
| Zoom (0.5x–3x) | sim (compilado, não executado) | `setZoom` clampa com `max/min`, atualiza `scale` das páginas e chama `box.Refresh()` para o scroll recalcular |
| Overlay / seleção | sim (compilado, não executado) | `pageWidget` implementa `MouseDown` (botão primário), `Dragged`, `DragEnd` (não limpa); `canvas.Rectangle` NRGBA 255,220,0,110, `Show` após o início. Não verificado se o arrasto chega ao widget ou é capturado pelo scroll |
| Diálogo nativo (Cmd+O) | não (diálogo desenhado pelo Fyne) | `dialog/file_xdg_notflatpak.go:5`: `fileOpenOSOverride` retorna `false` (build tag inclui darwin); `dialog/file_darwin.go` não define override. Logo `ShowFileOpen` mostra o diálogo do Fyne. Callback entrega `fyne.URIReadCloser` com `URI()`; imprime o URI no stderr. Filtro `.pdf` aplicado via `SetFilter`. Execução não verificada |
| Drop do Finder | sim (compilado, não executado) | `w.SetOnDropped(func(fyne.Position, []fyne.URI))` imprime `u.String()` no stderr. Não verificado se URIs de arquivo do Finder chegam |
| Menu nativo | sim (compilado, não executado) | `w.SetMainMenu(fyne.NewMainMenu(fyne.NewMenu("Arquivo", fyne.NewMenuItem("Abrir…", ...))))`. Não verificado se aparece na barra do macOS (Fyne pode prepender menu do app) |
| Atalhos Cmd | parcial | `desktop.CustomShortcut` com `KeyEqual "="`, `KeyMinus "-"`, `KeyO "O"` + `KeyModifierSuper`. Cmd+Shift+= (Cmd+"+") não tratado. Atalho não ligado ao item de menu (evita disparo duplo). Não executado |
| HiDPI | pendente (verificar em Retina) | Tamanhos em dp; Fyne escala pelo fator da tela. Nitidez não medida sem rodar |

**Tabela comparativa Gio × Fyne (só fatos medidos ou compilados):**

| Item | Gio (onda 3a) | Fyne (onda 3b) |
|---|---|---|
| Versão | `gioui.org v0.10.3` | `fyne.io/fyne/v2 v2.8.2` |
| Binário (`-s -w`) | 6.0 MB | 22.1 MB |
| Pacotes (`go list -deps`) | 755 | 326 |
| cgo | obrigatório (`CGO_ENABLED=0` falha) | obrigatório (`CGO_ENABLED=0` falha) |
| Backend gráfico linkado | Metal, QuartzCore | OpenGL (via GLFW) |
| Diálogo de arquivo | `explorer.ChooseFile`, devolve `io.ReadCloser` sem caminho garantido; nativo não verificado | diálogo desenhado pelo Fyne (não nativo em darwin, verificado no código-fonte) |
| Drop do Finder | não (`// DROP: não suportado`) | API existe (`SetOnDropped`), compilado |
| Menu nativo | não (`// MENU: não suportado`) | API existe (`SetMainMenu`), compilado |
| Seleção por arrasto | compilado | compilado |
| Zoom por Cmd+= / Cmd+- | compilado | compilado |

Nota de método: o número de pacotes do Gio (755) veio da onda 3a; não há garantia de que o comando seja idêntico ao usado aqui (`go list -deps .`).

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
- [ ] Fyne (`cd ~/Dev/projetos/openlitepdf/spike/ui-fyne && go run .`): mesmos itens acima; Cmd+O abre diálogo desenhado pelo Fyne (não nativo); drop e menu "Arquivo" a verificar

## Notas

- `testdata/page.png` não existe; a página é gerada em memória (faixas cinza sobre branco).
- Nada foi executado: só build. Os resultados "sim" são de compilação, não de comportamento.

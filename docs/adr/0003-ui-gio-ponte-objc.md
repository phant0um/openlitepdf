# ADR 0003 — UI em Gio com ponte Objective-C

- **Status:** Aceito
- **Data:** 2026-11-17
- **Decisor:** Michel

## Contexto

O spike F3 (`docs/spike/f3-ui.md`) comparou Gio e Fyne para a UI do app.
A constituição §6 deixou a escolha em aberto até a F3.

## Decisão

A UI é feita em Gio (gioui.org v0.10.3).
Uma ponte Objective-C via cgo cobre dois pontos que o Gio não cobre:

1. drop de arquivo do Finder (NSView `registerForDraggedTypes`);
2. menu nativo (NSMenu).

## Motivos

- Binário de 6,3 MB, contra 23,2 MB do Fyne.
- Backend Metal, contra OpenGL, que está descontinuado no macOS.
- Controle por pixel para o overlay de Anotação e para a seleção de texto.
- Diálogo de abrir nativo via `gioui.org/x/explorer`.
  O Fyne v2.8.2 não tem diálogo nativo no macOS: `fileOpenOSOverride` retorna false.

## Custos

- Gio não suporta drop externo nem menu nativo. O código da ponte é nosso e precisa de teste.
- cgo é obrigatório. Já era, pelo motor de plano B; não é custo novo.

## Alternativa rejeitada

- Fyne. Binário maior, sem diálogo nativo no macOS e OpenGL.

## Pendências

- Teste manual dos protótipos de UI pelo humano. Não bloqueia.

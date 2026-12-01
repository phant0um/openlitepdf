//go:build !darwin

package macbridge

import "gioui.org/app"

// Fora do macOS não há AppKit: a ponte vira no-op para o pacote compilar e o app rodar.
// O menu e o drop são só do macOS; em Linux e Windows o Gio segue com o próprio caminho.

// Attach não faz nada fora do macOS.
func Attach(view uintptr, cb Callbacks) {}

// SetEdited não faz nada fora do macOS.
func SetEdited(view uintptr, editado bool) {}

// TrataViewEvent devolve zero: não há NSView para guardar.
func TrataViewEvent(ev app.ViewEvent, cb Callbacks) uintptr { return 0 }

//go:build !darwin

package macbridge

// Fora do macOS não há preferência de aparência para ler: segue sempre claro e sem reduzir
// movimento, que é o padrão do Gio.

// Escuro devolve falso: sem AppKit não há modo escuro do sistema para consultar.
func Escuro() bool { return false }

// ReduzMovimento devolve falso: sem AppKit não há a preferência para consultar.
func ReduzMovimento() bool { return false }

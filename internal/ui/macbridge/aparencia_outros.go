//go:build !darwin

package macbridge

// Fora do macOS não há preferência de aparência para ler: segue sempre claro e sem reduzir
// movimento, que é o padrão do Gio.

// Escuro devolve falso: sem AppKit não há modo escuro do sistema para consultar.
func Escuro() bool { return false }

// ReduzMovimento devolve falso: sem AppKit não há a preferência para consultar.
func ReduzMovimento() bool { return false }

// RegistraAparencia não faz nada: sem AppKit não há notificação para registrar.
func RegistraAparencia() {}

// MudancasAparencia devolve canal nil. WHY nil: ler de canal nil bloqueia para sempre dentro de um
// select, então o laço nunca acorda por este caso e o polling lento de segurança continua sendo o
// único gatilho fora do macOS.
func MudancasAparencia() <-chan struct{} { return nil }

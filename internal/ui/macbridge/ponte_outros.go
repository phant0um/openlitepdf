//go:build !darwin

package macbridge

import "gioui.org/app"

// Fora do macOS não há AppKit: a ponte vira no-op para o pacote compilar e o app rodar.
// O menu e o drop são só do macOS; em Linux e Windows o Gio segue com o próprio caminho.

// Attach não faz nada fora do macOS.
func Attach(view uintptr, cb Callbacks) {}

// SetEdited não faz nada fora do macOS.
func SetEdited(view uintptr, editado bool) {}

// Pergunta não tem alerta fora do macOS. Devolve -1 (sem resposta), e quem chama trata isso como
// cancelamento: nada é gravado ou descartado sem o usuário escolher.
func Pergunta(texto string, botoes ...string) int { return -1 }

// PedeTexto não tem campo de texto fora do macOS. Devolve falso (cancelado): nenhuma nota é criada
// sem o usuário digitar algo, o mesmo princípio de Pergunta.
func PedeTexto(titulo, ok, cancelar string) (string, bool) { return "", false }

// SalvaComo não tem diálogo de salvar fora do macOS. Devolve falso (cancelado): nada é gravado sem a
// pessoa escolher o caminho, o mesmo princípio de Pergunta.
func SalvaComo(nome string) (string, bool) { return "", false }

// Fecha não tem janela nativa para fechar fora do macOS; o Gio segue com o próprio caminho.
func Fecha(view uintptr) {}

// Sai não tem o que fazer fora do macOS: lá o item Sair não é da ponte.
func Sai() {}

// AbreURL não abre nada fora do macOS: sem NSWorkspace, o link fica sem efeito, como a pergunta
// de Pergunta, que também devolve sem resposta fora do macOS.
func AbreURL(url string) {}

// TrataViewEvent devolve zero: não há NSView para guardar.
func TrataViewEvent(ev app.ViewEvent, cb Callbacks) uintptr { return 0 }

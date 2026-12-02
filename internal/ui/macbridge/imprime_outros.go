//go:build !darwin

package macbridge

// Imprime não tem painel fora do macOS: a impressão por raster é do AppKit (ADR 0008). Devolve
// erro, e quem chama mostra o aviso de falha, então nada sai no papel sem a pessoa saber.
func Imprime(titulo string, paginas []Tamanho, desenha Desenho) error {
	return ErrSemImpressao
}

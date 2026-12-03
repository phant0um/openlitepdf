package macbridge

import "testing"

// TestRasterValidoRecusaAreaAcimaDoTeto cobre o teto de área (MaxRenderPixels, 64 MP) de rasterValido.
// WHY o buffer tem o tamanho exato w*h*4: a checagem de comprimento vem depois da de área e, com
// buffer nil, a recusa viria do comprimento. Assim o único motivo para recusar é a área, e um mutante
// que remova ou afrouxe a checagem de área passa a aceitar este raster.
// WHY cada lado sozinho dentro do limite: 16000 e 4001 são menores que 64 MP por lado, então só o
// produto passa do teto. Um teste que estourasse um lado também passaria sem a checagem de área.
// WHY o make de ~256 MB: o Go entrega páginas zeradas sob demanda, então o custo real de memória é baixo.
func TestRasterValidoRecusaAreaAcimaDoTeto(t *testing.T) {
	const w, h = 16000, 4001 // 64_016_000 px: 16_000 px de área acima de 64_000_000
	r := Raster{W: w, H: h, RGBA: make([]byte, w*h*4)}
	if rasterValido(r) {
		t.Fatalf("raster %dx%d (%d px) aceito; o teto de área é 64 MP", w, h, w*h)
	}
}

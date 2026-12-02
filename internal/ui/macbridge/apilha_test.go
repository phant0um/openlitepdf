package macbridge

import "testing"

// TestApilhaPaginas fixa a geometria que a view de impressão recebe: a folha cobre todas as páginas
// (largura da mais larga, altura da soma) e cada página ocupa um retângulo próprio, sem sobrepor a
// vizinha. WHY teste em Go: a conta é pura, e o erro de geometria (todas em 0,0 com frame zero) era
// exatamente o que deixava as páginas em branco e não tinha teste.
func TestApilhaPaginas(t *testing.T) {
	paginas := []Tamanho{{W: 100, H: 200}, {W: 300, H: 50}, {W: 120, H: 80}}
	rets, folha := apilhaPaginas(paginas)

	if len(rets) != len(paginas) {
		t.Fatalf("retângulos = %d, quer %d", len(rets), len(paginas))
	}
	if folha.W != 300 || folha.H != 330 {
		t.Fatalf("folha = %+v, quer W=300 H=330 (maior largura, soma das alturas)", folha)
	}
	y := 0.0
	for i, r := range rets {
		if r.W != paginas[i].W || r.H != paginas[i].H {
			t.Errorf("página %d: tamanho %vx%v, quer %vx%v", i+1, r.W, r.H, paginas[i].W, paginas[i].H)
		}
		if r.Y != y {
			t.Errorf("página %d: Y = %v, quer %v (sem sobreposição com a anterior)", i+1, r.Y, y)
		}
		if r.Y+r.H > folha.H {
			t.Errorf("página %d sai da folha: fundo %v > altura %v", i+1, r.Y+r.H, folha.H)
		}
		y += r.H
	}
}

// TestApilhaPaginasUmaPagina cobre o caso mais comum: uma página só, origem em zero e folha igual ao
// tamanho dela.
func TestApilhaPaginasUmaPagina(t *testing.T) {
	rets, folha := apilhaPaginas([]Tamanho{{W: 612, H: 792}})
	if rets[0] != (Retangulo{X: 0, Y: 0, W: 612, H: 792}) {
		t.Fatalf("retângulo = %+v", rets[0])
	}
	if folha != (Tamanho{W: 612, H: 792}) {
		t.Fatalf("folha = %+v", folha)
	}
}

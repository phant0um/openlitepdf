package busca

import "testing"

func oc(pagina int, termo string) Ocorrencia {
	return Ocorrencia{Pagina: pagina, Antes: "a ", Termo: termo, Depois: " d"}
}

// TestMontaListaAgrupaPorPagina prova o agrupamento, o total por Página e a marca da atual
// (AC22.1, AC22.6). Negativo plantado: abrir grupo novo a cada linha dá quatro grupos e reprova.
func TestMontaListaAgrupaPorPagina(t *testing.T) {
	hits := []Ocorrencia{oc(1, "x"), oc(1, "y"), oc(3, "z"), oc(4, "w")}
	l := MontaLista(hits, 2, 500)
	if len(l.Grupos) != 3 || l.Fora != 0 {
		t.Fatalf("lista = %+v, quer 3 grupos e nada fora", l)
	}
	if g := l.Grupos[0]; g.Pagina != 1 || g.Total != 2 || len(g.Linhas) != 2 {
		t.Fatalf("grupo 1 = %+v", g)
	}
	if g := l.Grupos[1]; g.Pagina != 3 || len(g.Linhas) != 1 || !g.Linhas[0].Atual || g.Linhas[0].Indice != 2 || g.Linhas[0].Termo != "z" {
		t.Fatalf("grupo 3 = %+v, quer a ocorrência 2 marcada como atual", g)
	}
	atuais := 0
	for _, g := range l.Grupos {
		for _, ln := range g.Linhas {
			if ln.Atual {
				atuais++
			}
		}
	}
	if atuais != 1 {
		t.Fatalf("%d linhas atuais, quer 1", atuais)
	}
}

// TestMontaListaTeto prova o corte: 501 ocorrências dão 500 linhas e 1 fora, e o total da Página
// cortada conta todas (AC22.5). Negativo plantado: sem o teto, a lista tem 501 linhas e reprova.
func TestMontaListaTeto(t *testing.T) {
	hits := make([]Ocorrencia, 501)
	for i := range hits {
		hits[i] = oc(1+i/100, "t")
	}
	l := MontaLista(hits, 0, 500)
	linhas := 0
	for _, g := range l.Grupos {
		linhas += len(g.Linhas)
	}
	if linhas != 500 || l.Fora != 1 {
		t.Fatalf("linhas = %d, fora = %d; quer 500 e 1", linhas, l.Fora)
	}
	ult := l.Grupos[len(l.Grupos)-1]
	if ult.Pagina != 5 || ult.Total != 100 {
		t.Fatalf("último grupo = página %d total %d; quer 5 e 100", ult.Pagina, ult.Total)
	}
	// WHY a Página 6 não aparece: a única ocorrência dela é a 501ª, que ficou fora.
	if vazia := MontaLista(hits, 0, 0); len(vazia.Grupos) != 0 || vazia.Fora != 501 {
		t.Fatalf("teto zero = %+v, quer tudo fora", vazia)
	}
}

// TestMontaListaVazia: sem ocorrências não há grupo nem aviso.
func TestMontaListaVazia(t *testing.T) {
	if l := MontaLista(nil, -1, 500); len(l.Grupos) != 0 || l.Fora != 0 {
		t.Fatalf("lista = %+v, quer vazia", l)
	}
}

// TestEscolhe prova que o clique numa linha troca a atual, e que índice fora da lista não muda
// nada (AC22.3). Negativo plantado: sem a checagem de limite, Escolhe(9) aceita e reprova.
func TestEscolhe(t *testing.T) {
	var e Estado
	e.Define("t", []Ocorrencia{oc(1, "a"), oc(2, "b"), oc(3, "c")})
	if !e.Escolhe(2) || e.Posicao() != 3 {
		t.Fatalf("Escolhe(2): posição %d, quer 3", e.Posicao())
	}
	for _, i := range []int{-1, 3, 9} {
		if e.Escolhe(i) || e.Posicao() != 3 {
			t.Fatalf("Escolhe(%d) aceito ou mudou a posição para %d", i, e.Posicao())
		}
	}
	var vazio Estado
	if vazio.Escolhe(0) {
		t.Fatal("Escolhe(0) aceito sem ocorrências")
	}
}

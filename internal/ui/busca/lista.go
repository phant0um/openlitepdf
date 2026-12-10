package busca

// Linha é uma ocorrência na lista do painel de busca. Indice é a posição dela na busca inteira
// (base 0), para o clique escolher a ocorrência certa com Escolhe.
type Linha struct {
	Indice               int
	Antes, Termo, Depois string
	Atual                bool
}

// Grupo junta as linhas de uma Página. Total conta todas as ocorrências da Página, mesmo as que o
// teto cortou, para o cabeçalho "Página N (k)" não mentir (AC22.1).
type Grupo struct {
	Pagina int
	Total  int
	Linhas []Linha
}

// Lista é o que o painel desenha. Fora conta as ocorrências que ficaram fora pelo teto (AC22.5).
type Lista struct {
	Grupos []Grupo
	Fora   int
}

// MontaLista agrupa as ocorrências por Página, na ordem em que chegam, marca a atual e corta no
// teto. HOW: uma passada conta o total de cada Página; a segunda monta as linhas até o teto.
// WHY ordem de chegada e não ordenação: o motor já devolve em ordem de Página e de posição na
// Página, e reordenar aqui mudaria o índice que o clique usa.
// WHY um grupo novo sempre que a Página muda: com a ordem do motor, cada Página aparece uma vez só.
// teto <= 0 vira lista vazia com tudo em Fora: um teto inválido não pode virar "sem teto".
func MontaLista(hits []Ocorrencia, atual, teto int) Lista {
	totais := make(map[int]int)
	for _, h := range hits {
		totais[h.Pagina]++
	}
	var l Lista
	for i, h := range hits {
		if i >= teto {
			l.Fora = len(hits) - max(teto, 0)
			break
		}
		if n := len(l.Grupos); n == 0 || l.Grupos[n-1].Pagina != h.Pagina {
			l.Grupos = append(l.Grupos, Grupo{Pagina: h.Pagina, Total: totais[h.Pagina]})
		}
		g := &l.Grupos[len(l.Grupos)-1]
		g.Linhas = append(g.Linhas, Linha{Indice: i, Antes: h.Antes, Termo: h.Termo, Depois: h.Depois, Atual: i == atual})
	}
	return l
}

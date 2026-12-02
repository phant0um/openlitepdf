package viewer

import "openlitepdf/internal/domain"

// Posicao lê onde a leitura está, na forma que a pilha e o estado de leitura guardam. A página é a
// que ocupa o topo (Atual). A rolagem sai em pt do PDF: a distância em dp é dividida pelo zoom, então
// a mesma Posição aponta para o mesmo ponto do documento com qualquer zoom.
// WHY pt e não dp: o estado de leitura sobrevive a um zoom diferente na próxima abertura; guardar dp
// faria a página "pular" quando o zoom mudasse.
// Sem documento devolve Position{} (página zero), que Valid recusa: a pilha nunca recebe lixo.
func (m *Modelo) Posicao() domain.Position {
	if len(m.topos) == 0 {
		return domain.Position{}
	}
	pagina := m.Atual()
	deslocamento := m.rolagem - m.topos[pagina-1]
	if deslocamento < 0 {
		// Atual escolhe o último topo <= rolagem, então a diferença não é negativa; o piso só
		// protege contra arredondamento de ponto flutuante, que não pode virar rolagem negativa.
		deslocamento = 0
	}
	return domain.Position{Page: pagina, ScrollY: deslocamento / m.zoom, Zoom: m.zoom}
}

// AplicaPosicao leva a tela para a posição dada. Zoom vem primeiro: a rolagem em dp depende dele.
// Página fora do intervalo cai na faixa do documento, e a rolagem passa pelo mesmo limite de sempre,
// então nenhuma posição (mesmo vinda de outro arquivo) deixa a vista fora do documento.
// WHY o zoom por DefineZoom e não atribuição direta: ele já limita ao intervalo da tela, e a
// posição guardada nunca consegue um zoom que o usuário não alcança com as teclas.
func (m *Modelo) AplicaPosicao(p domain.Position) {
	if len(m.topos) == 0 {
		return
	}
	m.DefineZoom(p.Zoom)
	pagina := p.Page
	if pagina < 1 {
		pagina = 1
	}
	if pagina > len(m.topos) {
		pagina = len(m.topos)
	}
	m.rolagem = m.limitaRolagem(m.topos[pagina-1] + p.ScrollY*m.zoom)
}

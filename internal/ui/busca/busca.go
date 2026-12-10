// Package busca guarda o estado da busca na tela (termo, ocorrências e qual está em foco)
// sem nenhuma dependência de Gio. WHY separado: a navegação com volta ao início e ao fim
// e a regra de foco são decisões puras; testá-las sem janela deixa o gate determinístico.
package busca

import "openlitepdf/internal/domain"

// Ocorrencia é uma aparição do termo numa página. Rects são os retângulos em pt da página,
// o mesmo formato do motor; a janela converte para tela na hora de desenhar.
type Ocorrencia struct {
	Pagina int
	Rects  []domain.Rect
	// Antes, Termo e Depois são o texto em volta da ocorrência, já saneado pelo motor (AC20.1).
	// Só a lista do painel usa; o salto e o realce usam Pagina e Rects.
	Antes, Termo, Depois string
}

// Estado é a busca corrente. Zero value é "sem busca": termo vazio e nenhuma ocorrência.
// indice aponta para a ocorrência atual; vale -1 quando a lista está vazia, para que
// Atual nunca devolva um item que não existe.
type Estado struct {
	termo  string
	hits   []Ocorrencia
	indice int
}

// Define troca a busca. Começa na primeira ocorrência: é o que o usuário espera ao dar Enter.
// WHY indice -1 sem hits: um zero aqui apontaria para hits[0] inexistente e quebraria Atual.
func (e *Estado) Define(termo string, hits []Ocorrencia) {
	e.termo = termo
	e.hits = hits
	e.indice = -1
	if len(hits) > 0 {
		e.indice = 0
	}
}

// Termo devolve o texto procurado, para a janela mostrar no campo.
func (e *Estado) Termo() string { return e.termo }

// Total é o número de ocorrências; o "de m" do cabeçalho da busca.
func (e *Estado) Total() int { return len(e.hits) }

// Posicao é a ocorrência atual em base 1 ("n de m"). Zero quando não há nenhuma, para a
// janela decidir entre mostrar "nenhuma ocorrência" e a contagem.
func (e *Estado) Posicao() int {
	if e.indice < 0 {
		return 0
	}
	return e.indice + 1
}

// Todas devolve a lista inteira para o desenho pintar o realce de cada uma. Valor e não ponteiro:
// a janela copia o estado sob a trava e desenha fora dela, sem segurar a trava no quadro.
func (e Estado) Todas() []Ocorrencia { return e.hits }

// Indice é a posição da atual em base 0, para o desenho distinguir a atual das demais. Vale -1
// quando a lista está vazia.
func (e Estado) Indice() int { return e.indice }

// Atual devolve a ocorrência em foco. false quando a lista está vazia.
func (e *Estado) Atual() (Ocorrencia, bool) {
	if e.indice < 0 {
		return Ocorrencia{}, false
	}
	return e.hits[e.indice], true
}

// Escolhe torna atual a ocorrência i (base 0), para o clique numa linha da lista (AC22.3). Devolve
// falso, sem mudar nada, para i fora da lista: um clique atrasado numa lista que já mudou não pode
// apontar para uma ocorrência que não existe mais.
func (e *Estado) Escolhe(i int) bool {
	if i < 0 || i >= len(e.hits) {
		return false
	}
	e.indice = i
	return true
}

// Proxima avança uma ocorrência e, no fim, volta à primeira. A volta é o comportamento
// esperado de leitor de PDF: a busca não termina em um beco sem saída.
func (e *Estado) Proxima() {
	if e.indice < 0 {
		return
	}
	e.indice = (e.indice + 1) % len(e.hits)
}

// Anterior recua uma ocorrência e, no início, vai para a última. O módulo com soma de
// len evita índice negativo em Go, onde % preserva o sinal do dividendo.
func (e *Estado) Anterior() {
	if e.indice < 0 {
		return
	}
	e.indice = (e.indice - 1 + len(e.hits)) % len(e.hits)
}

// Foco diz onde está o foco do teclado: no campo de busca ou no documento. É a ponte entre
// o estado da janela e o Keymap, que decide quais teclas viram ação e quais viram texto.
func Foco(campoFocado bool) domain.Focus {
	if campoFocado {
		return domain.FocusTextField
	}
	return domain.FocusDocument
}

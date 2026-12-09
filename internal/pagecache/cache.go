// Package pagecache guarda páginas já renderizadas para a UI não pagar a rasterização
// de novo a cada rolagem. Não faz I/O: quem renderiza e quem exibe ficam fora daqui.
package pagecache

import (
	"container/list"
	"sync"
)

// DefaultBudget é o orçamento padrão: 256 MiB. Binário pelo mesmo motivo de
// internal/domain/limits.go: o que o sistema aloca é medido em potências de 2.
const DefaultBudget int64 = 256 << 20

// Key identifica uma página renderizada. ScaleMilli é o zoom vezes 1000 como inteiro:
// float como chave de map trataria 1.0 e 0.9999999 como entradas diferentes.
type Key struct {
	Page       int
	ScaleMilli int
}

// entrada é o que a lista guarda. O tamanho fica aqui, e não recalculado, para que
// remover ou substituir subtraia exatamente o que foi somado.
type entrada[V any] struct {
	chave   Key
	valor   V
	tamanho int64
}

// Cache é um LRU com teto em bytes. Seguro para uso concorrente: a UI lê enquanto
// goroutines de render escrevem.
type Cache[V any] struct {
	mu        sync.Mutex
	orcamento int64
	bytes     int64
	// Lista para ordem de uso e map para achar a entrada em O(1). Só um dos dois não basta:
	// sem a lista não há a menos recente; sem o map, achar uma chave seria varredura.
	ordem   *list.List // frente = mais recente, fim = candidata a despejo
	itens   map[Key]*list.Element
	onEvict func(Key, V)
}

// New cria um cache sem callback de despejo.
func New[V any](budget int64) *Cache[V] {
	return NewWithEvict[V](budget, nil)
}

// NewWithEvict cria um cache que avisa cada despejo por capacidade. O callback serve para
// devolver o buffer da página a um pool depois que ela sai.
func NewWithEvict[V any](budget int64, onEvict func(Key, V)) *Cache[V] {
	if budget <= 0 {
		// Panic e não erro: orçamento zero ou negativo é bug de quem chama, não entrada do
		// usuário. Um erro devolvido aqui seria ignorado e todo Put cairia no silêncio.
		panic("pagecache: orçamento deve ser maior que zero")
	}
	return &Cache[V]{
		orcamento: budget,
		ordem:     list.New(),
		itens:     map[Key]*list.Element{},
		onEvict:   onEvict,
	}
}

// Get devolve o valor e promove a entrada a mais recente.
func (c *Cache[V]) Get(k Key) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.itens[k]
	if !ok {
		var zero V
		return zero, false
	}
	c.ordem.MoveToFront(el)
	return el.Value.(*entrada[V]).valor, true
}

// Put guarda a página e despeja as menos recentes até a conta caber no orçamento.
// Devolve false sem mexer no cache se o tamanho é inválido: página maior que o orçamento
// inteiro esvaziaria tudo por uma entrada que nunca caberia.
func (c *Cache[V]) Put(k Key, v V, size int64) bool {
	if size <= 0 || size > c.orcamento {
		return false
	}
	c.mu.Lock()
	despejadas := c.insereLocked(k, v, size)
	c.mu.Unlock()
	c.avisaDespejo(despejadas)
	return true
}

// PutProtegido guarda como Put, mas recusa (false, cache intacto) se o despejo necessário tocaria
// uma chave de protegidas. WHY recusar e não pular a protegida: a vizinha não tem direito de tirar
// a página visível, e a visível é a única coisa que o usuário está vendo agora. Recusar a vizinha
// só custa um render refeito depois; despejar a visível custaria um piscar na tela.
func (c *Cache[V]) PutProtegido(k Key, v V, size int64, protegidas map[Key]bool) bool {
	if size <= 0 || size > c.orcamento {
		return false
	}
	c.mu.Lock()
	if !c.cabeSemTocar(k, size, protegidas) {
		c.mu.Unlock()
		return false
	}
	despejadas := c.insereLocked(k, v, size)
	c.mu.Unlock()
	c.avisaDespejo(despejadas)
	return true
}

// cabeSemTocar percorre do menos recente para o mais recente, o mesmo caminho que insereLocked
// usa para despejar, e devolve false se encontra chave protegida antes de liberar o espaço
// necessário. WHY a mesma ordem: a conta tem de prever exatamente o que insereLocked tiraria,
// senão a recusa e o despejo real discordariam. Chamada com o lock preso.
func (c *Cache[V]) cabeSemTocar(k Key, size int64, protegidas map[Key]bool) bool {
	// Substituir a própria chave libera o tamanho antigo dela antes de contar o novo.
	var liberado int64
	if el, ok := c.itens[k]; ok {
		liberado = el.Value.(*entrada[V]).tamanho
	}
	falta := c.bytes - liberado + size - c.orcamento
	for el := c.ordem.Back(); falta > 0 && el != nil; el = el.Prev() {
		e := el.Value.(*entrada[V])
		if e.chave == k {
			continue
		}
		if protegidas[e.chave] {
			return false
		}
		falta -= e.tamanho
	}
	return true
}

// insereLocked põe a entrada na frente e despeja do fim até caber. Assume o lock preso e devolve
// o que saiu, para o callback rodar depois que o lock for solto. Put e PutProtegido usam o mesmo
// caminho, para a regra de despejo existir em um lugar só.
func (c *Cache[V]) insereLocked(k Key, v V, size int64) []entrada[V] {
	if el, ok := c.itens[k]; ok {
		e := el.Value.(*entrada[V])
		c.bytes += size - e.tamanho
		e.valor = v
		e.tamanho = size
		c.ordem.MoveToFront(el)
	} else {
		c.itens[k] = c.ordem.PushFront(&entrada[V]{chave: k, valor: v, tamanho: size})
		c.bytes += size
	}

	// Laço termina sem nunca despejar a entrada nova: ela está na frente, e quando ela é a
	// única restante os bytes são o próprio size, que já passou da checagem <= orçamento.
	var despejadas []entrada[V]
	for c.bytes > c.orcamento {
		fim := c.ordem.Back()
		despejadas = append(despejadas, *fim.Value.(*entrada[V]))
		c.removeElemento(fim)
	}
	return despejadas
}

// avisaDespejo chama o callback fora do lock. WHY fora: um callback que chamasse Len ou Get com o
// mutex preso travaria o próprio cache. Só despejo por capacidade dispara o callback; Remove e
// Clear são pedidos explícitos de quem já tem o valor.
func (c *Cache[V]) avisaDespejo(despejadas []entrada[V]) {
	if c.onEvict == nil {
		return
	}
	for _, e := range despejadas {
		c.onEvict(e.chave, e.valor)
	}
}

// Remove tira a chave se existir. Chave ausente é no-op, não erro: quem remove não precisa
// saber se a página chegou a ser guardada.
func (c *Cache[V]) Remove(k Key) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.itens[k]; ok {
		c.removeElemento(el)
	}
}

// Clear esvazia o cache. Recria o map em vez de apagar chave a chave para liberar a
// memória do map inteiro, não só zerar as entradas.
func (c *Cache[V]) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ordem.Init()
	c.itens = map[Key]*list.Element{}
	c.bytes = 0
}

// Len devolve quantas páginas estão guardadas.
func (c *Cache[V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.itens)
}

// Bytes devolve o total ocupado. Sempre <= orçamento depois de cada operação.
func (c *Cache[V]) Bytes() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bytes
}

// removeElemento assume que o lock já está preso: é o ponto único que mantém lista, map
// e conta de bytes em sincronia. Espalhar esses três ajustes em vários lugares faria
// um caminho esquecer um deles.
func (c *Cache[V]) removeElemento(el *list.Element) {
	e := c.ordem.Remove(el).(*entrada[V])
	delete(c.itens, e.chave)
	c.bytes -= e.tamanho
}

package pagecache

import (
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
	"time"
)

// Os testes cobrem AC1.6: orçamento em bytes e despejo LRU. O nome de cada teste diz o
// invariante que ele protege, porque um teste que só repete a implementação não pega regressão.

func pagina(n int) Key {
	return Key{Page: n, ScaleMilli: 1000}
}

// Inserir além do orçamento despeja a menos recente. O Get antes do Put promove A,
// então B é a que sai: LRU de verdade, não FIFO.
func TestDespejaAMenosRecenteAoEstourarOrcamento(t *testing.T) {
	c := New[string](100)
	a, b, cc := pagina(1), pagina(2), pagina(3)
	c.Put(a, "A", 40)
	c.Put(b, "B", 40)
	if _, ok := c.Get(a); !ok {
		t.Fatal("A deveria estar no cache antes do despejo")
	}
	c.Put(cc, "C", 40)

	if _, ok := c.Get(b); ok {
		t.Error("B é a menos recente e deveria ter sido despejada")
	}
	if _, ok := c.Get(a); !ok {
		t.Error("A foi promovida pelo Get e não deveria sair")
	}
	if _, ok := c.Get(cc); !ok {
		t.Error("C acabou de entrar e não pode ser despejada")
	}
	if got := c.Bytes(); got != 80 {
		t.Errorf("Bytes() = %d, want 80", got)
	}
	if got := c.Len(); got != 2 {
		t.Errorf("Len() = %d, want 2", got)
	}
}

// Substituir uma chave troca valor e tamanho. A conta precisa subtrair o tamanho antigo,
// senão os bytes ficam inflados e o cache despeja cedo demais.
func TestSubstituirChaveRecalculaTamanhoEDespeja(t *testing.T) {
	c := New[string](100)
	a, b := pagina(1), pagina(2)
	c.Put(a, "A", 40)
	c.Put(b, "B", 40)
	if !c.Put(a, "A2", 90) {
		t.Fatal("Put de 90 bytes com orçamento 100 deveria ser aceito")
	}

	if _, ok := c.Get(b); ok {
		t.Error("B era a menos recente e deveria ter saído para caber A2")
	}
	if v, ok := c.Get(a); !ok || v != "A2" {
		t.Errorf("Get(A) = %q, %v; want \"A2\", true", v, ok)
	}
	if got := c.Bytes(); got != 90 {
		t.Errorf("Bytes() = %d, want 90", got)
	}
}

// Valor que não cabe no orçamento é recusado sem mexer no que já está guardado.
// Aceitar e esvaziar o cache por uma entrada inútil seria pior que recusar.
func TestPutRecusaTamanhoInvalidoSemTocarNoCache(t *testing.T) {
	c := New[string](100)
	a := pagina(1)
	c.Put(a, "A", 40)

	if c.Put(pagina(2), "B", 101) {
		t.Error("Put de 101 bytes com orçamento 100 deveria devolver false")
	}
	if c.Put(pagina(3), "C", 0) {
		t.Error("Put com size 0 deveria devolver false")
	}
	if c.Put(pagina(4), "D", -1) {
		t.Error("Put com size negativo deveria devolver false")
	}
	if _, ok := c.Get(a); !ok {
		t.Error("A deveria continuar no cache depois de Puts recusados")
	}
	if c.Len() != 1 || c.Bytes() != 40 {
		t.Errorf("Len=%d Bytes=%d; want 1 e 40", c.Len(), c.Bytes())
	}
}

// A ordem dos despejos é a ordem LRU, e o callback só dispara para despejo por capacidade.
// Cada passo foi calculado à mão: se a conta mudar, o teste deve falhar.
func TestOnEvictRecebeChavesNaOrdemDeDespejo(t *testing.T) {
	var despejadas []Key
	c := NewWithEvict[string](100, func(k Key, _ string) {
		despejadas = append(despejadas, k)
	})
	a, b, cc, d, e := pagina(1), pagina(2), pagina(3), pagina(4), pagina(5)
	c.Put(a, "A", 40)
	c.Put(b, "B", 40)
	c.Get(a)
	c.Put(cc, "C", 40) // ordem c,a,b = 120 -> despeja b
	c.Put(d, "D", 60)  // ordem d,c,a = 140 -> despeja a
	c.Put(e, "E", 60)  // ordem e,d,c = 160 -> despeja c, depois d

	want := []Key{b, a, cc, d}
	if !slices.Equal(despejadas, want) {
		t.Errorf("ordem de despejo = %v, want %v", despejadas, want)
	}
}

// Um callback que chama o próprio cache trava se rodar com o mutex preso. O teste roda
// o Put numa goroutine e espera com timeout: travamento vira falha em vez de suíte pendurada.
func TestOnEvictPodeChamarCacheSemTravar(t *testing.T) {
	seen := make(chan int, 16)
	var c *Cache[string]
	c = NewWithEvict[string](100, func(_ Key, _ string) {
		seen <- c.Len()
	})

	done := make(chan struct{})
	go func() {
		c.Put(pagina(1), "A", 40)
		c.Put(pagina(2), "B", 40)
		c.Put(pagina(3), "C", 40) // despeja A
		c.Put(pagina(4), "D", 40) // despeja B
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Put travou: OnEvict chamou o cache com o mutex preso")
	}
	if n := len(seen); n != 2 {
		t.Errorf("OnEvict chamado %d vezes, want 2 (o teste precisa exercer o callback)", n)
	}
}

// Remove e Clear zeram exatamente o que saiu. Remove de chave ausente não pode mexer na conta.
func TestRemoveEClearAtualizamContagemEBytes(t *testing.T) {
	c := New[string](100)
	a, b, cc := pagina(1), pagina(2), pagina(3)
	c.Put(a, "A", 30)
	c.Put(b, "B", 30)
	c.Put(cc, "C", 30)

	c.Remove(b)
	if c.Len() != 2 || c.Bytes() != 60 {
		t.Errorf("após Remove(B): Len=%d Bytes=%d; want 2 e 60", c.Len(), c.Bytes())
	}
	c.Remove(pagina(99))
	if c.Len() != 2 || c.Bytes() != 60 {
		t.Errorf("Remove de chave ausente mudou a conta: Len=%d Bytes=%d", c.Len(), c.Bytes())
	}

	c.Clear()
	if c.Len() != 0 || c.Bytes() != 0 {
		t.Errorf("após Clear: Len=%d Bytes=%d; want 0 e 0", c.Len(), c.Bytes())
	}
	if _, ok := c.Get(a); ok {
		t.Error("Clear deixou A no cache")
	}
}

// Propriedade: uma sequência pseudoaleatória com seed fixa, comparada a um modelo escrito
// à mão (map + slice de ordem). Seed fixa torna a falha reproduzível; o modelo é a
// especificação executável, não a implementação copiada.
type modelo struct {
	orcamento int64
	ordem     []Key // índice 0 = mais recente
	tamanho   map[Key]int64
	valor     map[Key]int
}

func novoModelo(orcamento int64) *modelo {
	return &modelo{orcamento: orcamento, tamanho: map[Key]int64{}, valor: map[Key]int{}}
}

func (m *modelo) total() int64 {
	var soma int64
	for _, s := range m.tamanho {
		soma += s
	}
	return soma
}

func (m *modelo) put(k Key, v int, size int64) []Key {
	if _, ok := m.tamanho[k]; ok {
		m.ordem = slices.Delete(m.ordem, slices.Index(m.ordem, k), slices.Index(m.ordem, k)+1)
	}
	m.ordem = append([]Key{k}, m.ordem...)
	m.tamanho[k] = size
	m.valor[k] = v

	var despejadas []Key
	for m.total() > m.orcamento {
		ultima := m.ordem[len(m.ordem)-1]
		m.ordem = m.ordem[:len(m.ordem)-1]
		delete(m.tamanho, ultima)
		delete(m.valor, ultima)
		despejadas = append(despejadas, ultima)
	}
	return despejadas
}

func (m *modelo) get(k Key) (int, bool) {
	v, ok := m.valor[k]
	if ok {
		i := slices.Index(m.ordem, k)
		m.ordem = slices.Delete(m.ordem, i, i+1)
		m.ordem = append([]Key{k}, m.ordem...)
	}
	return v, ok
}

func (m *modelo) remove(k Key) {
	if _, ok := m.tamanho[k]; !ok {
		return
	}
	i := slices.Index(m.ordem, k)
	m.ordem = slices.Delete(m.ordem, i, i+1)
	delete(m.tamanho, k)
	delete(m.valor, k)
}

func TestPropriedadeOrcamentoEModeloPorOperacao(t *testing.T) {
	const orcamento = 100
	const operacoes = 10000

	rng := rand.New(rand.NewPCG(42, 7))
	var despejadas []Key
	c := NewWithEvict[int](orcamento, func(k Key, _ int) {
		despejadas = append(despejadas, k)
	})
	m := novoModelo(orcamento)
	totalDespejos := 0

	for i := 0; i < operacoes; i++ {
		k := pagina(rng.IntN(12))
		despejadas = despejadas[:0]
		var esperadas []Key

		switch rng.IntN(3) {
		case 0:
			size := int64(1 + rng.IntN(60))
			if !c.Put(k, i, size) {
				t.Fatalf("op %d: Put de %d bytes recusado com orçamento %d", i, size, orcamento)
			}
			esperadas = m.put(k, i, size)
		case 1:
			gotV, gotOK := c.Get(k)
			wantV, wantOK := m.get(k)
			if gotOK != wantOK || gotV != wantV {
				t.Fatalf("op %d: Get(%v) = %d, %v; modelo = %d, %v", i, k, gotV, gotOK, wantV, wantOK)
			}
		case 2:
			c.Remove(k)
			m.remove(k)
		}

		totalDespejos += len(esperadas)
		if !slices.Equal(despejadas, esperadas) {
			t.Fatalf("op %d: despejos = %v, modelo = %v", i, despejadas, esperadas)
		}
		if c.Bytes() > orcamento {
			t.Fatalf("op %d: Bytes() = %d passou do orçamento %d", i, c.Bytes(), orcamento)
		}
		if c.Bytes() != m.total() {
			t.Fatalf("op %d: Bytes() = %d, soma do modelo = %d", i, c.Bytes(), m.total())
		}
		if c.Len() != len(m.tamanho) {
			t.Fatalf("op %d: Len() = %d, modelo = %d", i, c.Len(), len(m.tamanho))
		}
		// Len igual e cada chave do modelo presente implica conjuntos iguais. Lê o map
		// direto para não promover entradas e mudar a ordem no meio da comparação.
		for chave := range m.tamanho {
			if _, ok := c.itens[chave]; !ok {
				t.Fatalf("op %d: chave %v está no modelo e falta no cache", i, chave)
			}
		}
	}

	// Sem despejo a propriedade não exercitou o caminho mais importante.
	if totalDespejos == 0 {
		t.Fatal("a sequência não provocou nenhum despejo; o teste não prova nada")
	}
}

// Oito goroutines misturando Put e Get: o teste não verifica ordem, só que o mutex protege
// a conta de bytes. Com -race, um acesso sem lock aparece como falha.
func TestConcorrenciaMantemOrcamento(t *testing.T) {
	const orcamento = 100
	c := New[int](orcamento)

	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rng := rand.New(rand.NewPCG(uint64(g), 1))
			for i := range 1000 {
				k := pagina(rng.IntN(16))
				if rng.IntN(2) == 0 {
					c.Put(k, i, int64(1+rng.IntN(60)))
				} else {
					c.Get(k)
				}
			}
		}()
	}
	wg.Wait()

	if got := c.Bytes(); got > orcamento {
		t.Errorf("Bytes() = %d passou do orçamento %d após concorrência", got, orcamento)
	}
}

// O orçamento padrão é 256 MiB. Fixar o valor aqui pega troca acidental por 256 MB decimal.
func TestDefaultBudgetEh256MiB(t *testing.T) {
	if DefaultBudget != 256<<20 {
		t.Errorf("DefaultBudget = %d, want %d", DefaultBudget, int64(256<<20))
	}
}

// Orçamento zero ou negativo é erro de programação. Deve parar na construção, porque
// um cache que recusa todo Put em silêncio faria a UI renderizar sempre, sem sinal.
func TestNewComOrcamentoInvalidoPanica(t *testing.T) {
	for _, budget := range []int64{0, -1} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("New(%d) deveria dar panic", budget)
				}
			}()
			New[int](budget)
		}()
	}
}

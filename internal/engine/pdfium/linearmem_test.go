package pdfium

import (
	"testing"
	"unsafe"
)

// O alocador cresce sem mover a memória: o endereço do primeiro byte é o mesmo antes e
// depois do grow. É isso que elimina a cópia (e o lixo no heap) que a bomba explorava.
func TestMmapCresceNoMesmoLugar(t *testing.T) {
	m := mmapAllocator{teto: 4 << 20}.Allocate(0, 1<<30)
	defer m.Free()

	a := m.Reallocate(64 << 10)
	if len(a) != 64<<10 {
		t.Fatalf("len = %d", len(a))
	}
	a[0] = 7
	b := m.Reallocate(2 << 20)
	if len(b) != 2<<20 || unsafe.SliceData(a) != unsafe.SliceData(b) {
		t.Fatal("grow mudou o endereço: houve cópia")
	}
	if b[0] != 7 {
		t.Fatal("grow perdeu o conteúdo")
	}
}

// Negativo plantado do teto: pedir acima dele devolve nil (o grow falha).
// Sem o teto, o alocador aceitaria e a bomba voltaria a crescer até o max do módulo (2 GiB).
func TestMmapRecusaAcimaDoTeto(t *testing.T) {
	m := mmapAllocator{teto: 1 << 20}.Allocate(0, 1<<30)
	defer m.Free()
	if m.Reallocate(64<<10) == nil {
		t.Fatal("pedido dentro do teto recusado")
	}
	if m.Reallocate(2<<20) != nil {
		t.Fatal("pedido acima do teto aceito")
	}
}

// O max do módulo vence quando é menor que o teto, e teto 0 significa "só o max".
func TestMmapReservaEhOMenorEntreTetoEMax(t *testing.T) {
	for _, c := range []struct{ teto, max, quer uint64 }{{1 << 30, 32 << 20, 32 << 20}, {16 << 20, 1 << 30, 16 << 20}, {0, 8 << 20, 8 << 20}} {
		m := mmapAllocator{teto: c.teto}.Allocate(0, c.max).(*mmapMemory)
		if m.reserva != c.quer {
			t.Fatalf("teto %d max %d: reserva %d, quero %d", c.teto, c.max, m.reserva, c.quer)
		}
	}
}

package pdfium

import (
	"syscall"

	"github.com/tetratelabs/wazero/experimental"
)

// Alocador da memória linear do WASM (AC6.1 bomba, AC6.10 e AC1.4).
//
// O problema que isto resolve: sem alocador próprio, cada memory.grow do PDFium faz o wazero
// criar um []byte maior no heap Go e copiar o antigo para ele. O antigo vira lixo, mas o GC
// só o recolhe depois. Uma bomba de compressão de 4 KB, que faz o PDFium pedir memória até o
// teto de 1 GiB, deixava assim ~4 GiB de buffers mortos no heap: RSS de 3,7 a 4,1 GB medidos
// no T043, muito acima do teto que o motor promete.
//
// HOW: na criação da memória reservamos, com mmap anônimo, o espaço de endereços do teto
// inteiro de uma vez. Reservar não gasta RAM: o kernel só entrega página física quando o
// PDFium escreve nela. Crescer passa a ser só aumentar o tamanho do slice sobre a mesma
// reserva: sem cópia e sem lixo. Ao fechar a instância, munmap devolve tudo ao sistema na
// hora, sem esperar o GC.
//
// O teto vem do mesmo memoryPages() que alimenta WithMemoryLimitPages, para os dois nunca
// divergirem. Na prática o wazero recusa sozinho o grow acima do limite, antes de chamar o
// alocador; o min abaixo é defesa extra. Com o grow recusado o PDFium recebe NULL do malloc e
// aborta com trap ("wasm error: unreachable"), que o Engine traduz para ErrMalformed.

// mmapAllocator implementa experimental.MemoryAllocator.
type mmapAllocator struct {
	// teto em bytes da reserva; 0 = sem teto além do max do módulo. Campo, e não a constante
	// direto, para o teste unitário poder usar um teto pequeno sem reservar 1 GiB.
	teto uint64
}

// Allocate é chamado pelo wazero uma vez por instância de módulo.
func (a mmapAllocator) Allocate(_, max uint64) experimental.LinearMemory {
	reserva := max
	if a.teto > 0 && a.teto < reserva {
		reserva = a.teto
	}
	return &mmapMemory{reserva: reserva}
}

// mmapMemory é a memória de uma instância. buf é nil até o primeiro Reallocate: reservar só
// quando o wazero pede tamanho evita mmap para memória que nunca vai ser usada.
type mmapMemory struct {
	reserva uint64
	buf     []byte
}

// Reallocate devolve a memória com o tamanho pedido, sempre sobre a mesma reserva.
// Devolver nil é o contrato do wazero para "não cresce": o grow falha e o guest trata.
func (m *mmapMemory) Reallocate(size uint64) []byte {
	if size > m.reserva {
		return nil
	}
	if m.buf == nil {
		if m.reserva == 0 {
			return []byte{}
		}
		// PROT_READ|PROT_WRITE e MAP_ANON|MAP_PRIVATE: memória zerada, só deste processo,
		// sem arquivo por trás. As páginas só viram RAM quando o PDFium escreve nelas.
		b, err := syscall.Mmap(-1, 0, int(m.reserva), syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
		if err != nil {
			return nil
		}
		m.buf = b
	}
	return m.buf[:size]
}

// Free devolve a reserva ao sistema. Chamar duas vezes é inofensivo.
func (m *mmapMemory) Free() {
	if m.buf != nil {
		_ = syscall.Munmap(m.buf)
		m.buf = nil
	}
}

// alocadorDoMotor é o alocador de produção: teto igual ao WithMemoryLimitPages.
func alocadorDoMotor() experimental.MemoryAllocator {
	return mmapAllocator{teto: uint64(memoryPages()) * 65536}
}

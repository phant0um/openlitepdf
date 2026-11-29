//go:build !integration

// Configuração de produção. Este arquivo é o único que decide teto de memória, FS e prazo
// de página para o binário normal, e não tem nenhuma forma de mudar isso em tempo de execução.
// WHY o arquivo separado com build tag: o binário de produção não pode ter o teto
// afrouxável nem o FS montável. Um hook que existisse no binário seria um caminho
// para desligar AC6.1, AC6.3 e AC6.5 sem o usuário perceber.
package pdfium

import (
	"time"

	"github.com/tetratelabs/wazero"

	"openlitepdf/internal/domain"
)

// memoryPages é o teto de memória do WASM em páginas de 64 KiB (domain.EngineMemoryPages).
func memoryPages() uint32 {
	return uint32(domain.EngineMemoryPages)
}

// fsConfig devolve um FS vazio e não-nil. WHY vazio: nada do host fica visível para o
// PDFium (AC6.3, spike A1). WHY não-nil: nil faz o go-pdfium montar "/" e abre a porta.
func fsConfig() wazero.FSConfig {
	return wazero.NewFSConfig()
}

// pageTimeout é o prazo de um render de página (domain.PageTimeout, AC6.5).
func pageTimeout() time.Duration {
	return domain.PageTimeout
}

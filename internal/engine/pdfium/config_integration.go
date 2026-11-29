//go:build integration

// Seam de teste: só existe sob a tag integration. WHY: os testes de isolamento (AC6.3),
// de teto de memória (AC6.10) e de prazo de página (AC6.5) precisam trocar o FS, o teto
// e o prazo para provar que reprovam quando a config está errada. Sem build tag, essa
// troca existiria no binário de produção.
package pdfium

import (
	"time"

	"github.com/tetratelabs/wazero"

	"openlitepdf/internal/domain"
)

// memoryPagesHook é o teto usado pelo adapter. Zero desliga WithMemoryLimitPages, e é
// o que o negativo plantado do AC6.10 usa para provar que o teto é quem reprova.
var memoryPagesHook = func() uint32 {
	return uint32(domain.EngineMemoryPages)
}

// fsConfigHook é o FS usado pelo adapter. Os testes trocam por um FS montado em "/"
// para provar que o teste de isolamento reprova quando o isolamento é quebrado.
var fsConfigHook = func() wazero.FSConfig {
	return wazero.NewFSConfig()
}

// pageTimeoutHook é o prazo de render usado pelo adapter. O teste de AC6.5 põe 1 ms para
// forçar o estouro num render que levaria mais; o negativo volta ao prazo de produção.
var pageTimeoutHook = func() time.Duration {
	return domain.PageTimeout
}

func memoryPages() uint32 {
	return memoryPagesHook()
}

func fsConfig() wazero.FSConfig {
	return fsConfigHook()
}

func pageTimeout() time.Duration {
	return pageTimeoutHook()
}

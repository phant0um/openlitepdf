//go:build darwin

package macbridge

/*
#include <stdlib.h>

// Protótipo do ponte_impressao.m. Só protótipo: este preâmbulo também vai para _cgo_export.h
// (ver ponte_darwin.go), e uma definição aqui duplicaria o símbolo na ligação.
int ponte_imprime(const char *titulo, const double *retangulos, int n, double larg, double alt);
*/
import "C"

import (
	"sync"
	"sync/atomic"
	"unsafe"
)

// sessao é a impressão em curso. WHY ponteiro atômico: o callback de página roda na main thread
// do AppKit, e Imprime roda na goroutine do app; o ponteiro é trocado sem lock, como em atual.
type sessao struct {
	total   int
	desenha Desenho
	// falhou sobe quando alguma página não virou raster. Lido por Imprime depois do painel.
	falhou atomic.Bool
}

var sessaoAtual atomic.Pointer[sessao]

// imprimeMu impede duas impressões ao mesmo tempo: a ponte tem um único ponteiro de sessão.
var imprimeMu sync.Mutex

// Imprime abre o painel nativo e imprime as páginas. desenha é chamado uma vez por página que o
// painel pede; a página vem do motor pelo render, então esta função bloqueia até o painel fechar.
// WHY não chamar com e.mu preso: o painel é modal na main thread e o desenho espera o render; com a
// trava presa, o laço de quadros esperaria a main thread e a main thread esperaria a trava.
func Imprime(titulo string, paginas []Tamanho, desenha Desenho) error {
	if len(paginas) == 0 {
		return ErrSemPagina
	}
	for _, p := range paginas {
		if !tamanhoValido(p) {
			return ErrPaginaInvalida
		}
	}
	if !imprimeMu.TryLock() {
		return ErrImprimindo
	}
	defer imprimeMu.Unlock()

	s := &sessao{total: len(paginas), desenha: desenha}
	sessaoAtual.Store(s)
	defer sessaoAtual.Store(nil)

	// WHY apilhar aqui e não na ponte: a conta do lugar de cada página é pura e testável em Go; o C
	// só recebe os retângulos prontos e a folha, sem refazer a aritmética.
	rets, folha := apilhaPaginas(paginas)
	// WHY malloc e não &paginas[0]: a ponte copia os retângulos para o NSArray antes de voltar, mas
	// o contrato do cgo proíbe C de guardar ponteiro do Go. Um buffer C liberado logo após a
	// chamada deixa isso explícito, sem depender de como a cópia foi escrita.
	n := len(paginas)
	cbuf := (*C.double)(C.malloc(C.size_t(n) * 4 * C.size_t(unsafe.Sizeof(C.double(0)))))
	if cbuf == nil {
		return ErrSemMemoria
	}
	fatias := unsafe.Slice(cbuf, 4*n)
	for i, r := range rets {
		fatias[4*i] = C.double(r.X)
		fatias[4*i+1] = C.double(r.Y)
		fatias[4*i+2] = C.double(r.W)
		fatias[4*i+3] = C.double(r.H)
	}
	ctitulo := C.CString(titulo)
	defer C.free(unsafe.Pointer(ctitulo))
	defer C.free(unsafe.Pointer(cbuf))

	C.ponte_imprime(ctitulo, cbuf, C.int(n), C.double(folha.W), C.double(folha.H))
	if s.falhou.Load() {
		return ErrPaginaFalhou
	}
	return nil
}

// gioPrintaPagina é chamado pela ponte, na main thread, para cada página que o painel pede.
// Devolve um buffer RGBA em memória C (dono: a ponte, que o libera) e largura e altura nas saídas.
// Página fora do intervalo devolve NULL sem tocar no motor: o índice vem do lado C e não é confiável.
// WHY copiar: o contrato do cgo proíbe que C guarde ponteiro do Go depois do retorno, e o raster
// do motor é do Go; a cópia para memória C é o que deixa o CGImage dono dos próprios bytes.
//
//export gioPrintaPagina
func gioPrintaPagina(pagina C.int, w, h *C.int) *C.uchar {
	s := sessaoAtual.Load()
	if s == nil {
		return nil
	}
	n := int(pagina)
	if !paginaValida(s.total, n) {
		return nil
	}
	r, ok := s.desenha(n)
	if !ok || !rasterValido(r) {
		s.falhou.Store(true)
		return nil
	}
	buf := C.CBytes(r.RGBA)
	*w = C.int(r.W)
	*h = C.int(r.H)
	return (*C.uchar)(buf)
}

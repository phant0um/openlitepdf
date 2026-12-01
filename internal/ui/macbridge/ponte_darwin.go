//go:build darwin

package macbridge

/*
#cgo LDFLAGS: -framework Cocoa
#include <stdint.h>
#include <stdlib.h>

// Declarações das funções do ponte_darwin.m. Só protótipos aqui: este preâmbulo também vai
// para _cgo_export.h, e definição neste arquivo duplicaria o símbolo na ligação.
void ponte_drop_registra(uintptr_t view);
void ponte_janela_edita(uintptr_t view, int editado);
long ponte_pergunta(const char *texto, const char *b1, const char *b2, const char *b3);
void ponte_menu_comeca(void);
void ponte_menu_titulo(const char *titulo);
void ponte_menu_item(const char *titulo, const char *atalho, int mods, int acao, const char *sel);
void ponte_menu_termina(void);
*/
import "C"

import (
	"sync"
	"sync/atomic"
	"unsafe"

	"gioui.org/app"

	"openlitepdf/internal/domain"
)

// atual guarda os callbacks para os exports. WHY atomic: os exports rodam na main thread
// do AppKit, e o Attach roda na goroutine do laço; o ponteiro trocado sem lock evita corrida.
var atual atomic.Pointer[Callbacks]

// anexaMu e anexada tornam o Attach idempotente: o Gio manda a ViewEvent mais de uma vez,
// e registrar o drop e o menu duas vezes duplicaria os itens da barra.
var (
	anexaMu sync.Mutex
	anexada uintptr
)

// Attach registra o drop de arquivo e instala o menu sobre a NSView que o Gio entregou.
// Chamado na goroutine do laço de eventos; as mutações AppKit vão para a main queue.
func Attach(view uintptr, cb Callbacks) {
	anexaMu.Lock()
	defer anexaMu.Unlock()
	if view == 0 || view == anexada {
		return
	}
	anexada = view
	atual.Store(&cb)
	// WHY depois do Store: o pendente do "Abrir com" só pode sair quando o callback já está
	// guardado; senão a entrega cairia no nil e o arquivo se perderia de novo.
	ProntaArquivo(cb.OnOpenFile)
	C.ponte_drop_registra(C.uintptr_t(view))
	montaMenu(MenusDoApp(domain.DefaultKeymap()))
}

// SetEdited põe ou tira a marca de não salvo na janela da view.
func SetEdited(view uintptr, editado bool) {
	if view == 0 {
		return
	}
	C.ponte_janela_edita(C.uintptr_t(view), boolC(editado))
}

// Pergunta mostra o alerta nativo com a mensagem e até três botões, e devolve o índice do botão
// escolhido (0 é o primeiro), ou -1 se não houve resposta. O cgo recebe os botões como ponteiros
// separados, porque a ponte não aceita slice; botão ausente vai como nil.
// WHY máximo de três: o alerta de duplicata e o de fechar usam no máximo três botões; ampliar o
// limite exigiria mudar a ponte, então o excesso é descartado para não estourar a chamada.
func Pergunta(texto string, botoes ...string) int {
	var b [3]*C.char
	for i := 0; i < len(botoes) && i < len(b); i++ {
		b[i] = C.CString(botoes[i])
	}
	t := C.CString(texto)
	r := int(C.ponte_pergunta(t, b[0], b[1], b[2]))
	C.free(unsafe.Pointer(t))
	for _, p := range b {
		if p != nil {
			C.free(unsafe.Pointer(p))
		}
	}
	return r
}

// TrataViewEvent reconhece a ViewEvent do macOS e anexa a ponte. Devolve o handle da view
// quando há uma válida, ou zero. O cgo fica neste arquivo; a janela só repassa o evento.
func TrataViewEvent(ev app.ViewEvent, cb Callbacks) uintptr {
	a, ok := ev.(app.AppKitViewEvent)
	if !ok || !a.Valid() {
		return 0
	}
	Attach(a.View, cb)
	return a.View
}

// montaMenu converte cada item na chamada ao C. Strings vão como C.CString e são liberadas
// aqui, logo após a chamada: a ponte já copiou para NSString antes de enfileirar, então o
// ponteiro do Go não precisa sobreviver.
func montaMenu(menus []Menu) {
	C.ponte_menu_comeca()
	for _, m := range menus {
		t := C.CString(Rotulo(m.Titulo))
		C.ponte_menu_titulo(t)
		C.free(unsafe.Pointer(t))
		for _, it := range m.Itens {
			titulo := C.CString(Rotulo(it.Titulo))
			atalho := C.CString(it.Atalho)
			sel := C.CString(it.Sel)
			C.ponte_menu_item(titulo, atalho, C.int(it.Mods), C.int(it.Acao), sel)
			C.free(unsafe.Pointer(titulo))
			C.free(unsafe.Pointer(atalho))
			C.free(unsafe.Pointer(sel))
		}
	}
	C.ponte_menu_termina()
}

func boolC(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

// gioPonteAcao recebe o clique de um item de ação. Chamado pelo alvo do menu na main thread.
//
//export gioPonteAcao
func gioPonteAcao(acao C.int) {
	if cb := atual.Load(); cb != nil && cb.OnAction != nil {
		cb.OnAction(domain.Action(acao))
	}
}

// gioPonteArquivos recebe a lista de caminhos do drop. Copia cada string antes de voltar,
// porque o ponteiro só vale durante esta chamada. A escolha do PDF é regra do Go.
//
//export gioPonteArquivos
func gioPonteArquivos(caminhos **C.char, n C.int) {
	cs := unsafe.Slice(caminhos, int(n))
	lista := make([]string, 0, len(cs))
	for _, p := range cs {
		lista = append(lista, C.GoString(p))
	}
	if escolhido, ok := EscolhePDF(lista); ok {
		if cb := atual.Load(); cb != nil && cb.OnOpenFile != nil {
			cb.OnOpenFile(escolhido)
		}
	}
}

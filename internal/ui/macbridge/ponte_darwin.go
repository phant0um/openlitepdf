//go:build darwin

package macbridge

/*
#cgo LDFLAGS: -framework Cocoa -framework UniformTypeIdentifiers
#include <stdint.h>
#include <stdlib.h>

// Declarações das funções do ponte_darwin.m. Só protótipos aqui: este preâmbulo também vai
// para _cgo_export.h, e definição neste arquivo duplicaria o símbolo na ligação.
void ponte_drop_registra(uintptr_t view);
void ponte_pinca_registra(uintptr_t view);
void ponte_janela_edita(uintptr_t view, int editado);
long ponte_pergunta(const char *texto, const char *b1, const char *b2, const char *b3);
void ponte_menu_comeca(void);
void ponte_menu_titulo(const char *titulo);
void ponte_menu_item(const char *titulo, const char *atalho, int mods, int acao, const char *sel);
void ponte_menu_termina(void);
char *ponte_pede_texto(const char *titulo, const char *ok, const char *cancelar);
char *gioPonteSalvarComo(const char *nome);
void ponte_fecha_intercepta(uintptr_t view);
void ponte_fecha_janela(uintptr_t view);
void ponte_sai(void);
int ponte_abre_url(const char *url);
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
	C.ponte_pinca_registra(C.uintptr_t(view))
	C.ponte_fecha_intercepta(C.uintptr_t(view))
	montaMenu(MenusDoApp(domain.DefaultKeymap()))
}

// PedeTexto mostra um NSAlert com campo de texto e devolve o que foi digitado, com ok verdadeiro
// quando o usuário escolheu o botão de confirmar. Cancelar devolve ("", false). Texto vazio com
// ok ainda é ok: a regra de nota vazia mora no Go, para ser testável sem AppKit.
// WHY NSTextField no accessoryView e não um diálogo próprio: é o campo padrão do alerta, então o
// usuário vê o mesmo visual de Pergunta, e a ponte não cresce com uma janela nova.
// WHY a mesma regra de main thread de Pergunta: o NSAlert só roda na main queue.
func PedeTexto(titulo, ok, cancelar string) (string, bool) {
	ct := C.CString(titulo)
	cok := C.CString(ok)
	ccan := C.CString(cancelar)
	r := C.ponte_pede_texto(ct, cok, ccan)
	C.free(unsafe.Pointer(ct))
	C.free(unsafe.Pointer(cok))
	C.free(unsafe.Pointer(ccan))
	if r == nil {
		return "", false
	}
	// WHY strdup no C e free aqui: a string volta do lado C com dono próprio; copiar para o Go e
	// liberar evita que o ponteiro sobreviva ao retorno, igual ao padrão de gioPonteArquivos.
	s := C.GoString(r)
	C.free(unsafe.Pointer(r))
	return s, true
}

// Fecha pede à ponte que feche a janela da view. Usado depois que o Go decidiu fechar (sem
// pendência, ou com a pessoa escolhendo Salvar ou Descartar). Não passa por performClose: o
// botão vermelho foi interceptado, e performClose o acionaria de novo, num laço.
func Fecha(view uintptr) {
	if view == 0 {
		return
	}
	C.ponte_fecha_janela(C.uintptr_t(view))
}

// Sai encerra o app. Só chame depois de resolver as pendências (ver estado.tentaSair).
func Sai() { C.ponte_sai() }

// AbreURL pede ao sistema que abra a URL no app padrão do esquema (navegador, cliente de e-mail).
// WHY a URL é passada crua e não a exibida: quem chama já validou esta string pela allowlist do
// domínio; a versão escapada para leitura não é um endereço que o sistema entenda com segurança.
// WHY C.CString liberado logo após a chamada: a ponte cria o NSString antes de enfileirar o bloco,
// então o ponteiro do Go não precisa sobreviver ao retorno.
func AbreURL(url string) {
	c := C.CString(url)
	C.ponte_abre_url(c)
	C.free(unsafe.Pointer(c))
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

// gioPonteFecha recebe o clique no botão vermelho. Chamado na main thread do AppKit, então só
// repassa: o callback do Go enfileira o trabalho (pergunta e gravação) numa goroutine.
//
//export gioPonteFecha
func gioPonteFecha() {
	if cb := atual.Load(); cb != nil && cb.OnFechar != nil {
		cb.OnFechar()
	}
}

// gioPonteArquivos recebe a lista de caminhos do drop. Copia cada string antes de voltar,
// porque o ponteiro só vale durante esta chamada. A escolha do PDF é regra do Go.
//
// gioPonteSair recebe o Cmd+Q (ou Sair no menu). Mesma regra de gioPonteFecha: só repassa.
//
//export gioPonteSair
func gioPonteSair() {
	if cb := atual.Load(); cb != nil && cb.OnSair != nil {
		cb.OnSair()
	}
}

// gioPonteHabilitada responde ao validateMenuItem: do alvo dos itens de ação. Roda na main
// thread a cada abertura de menu, então só lê o ponteiro atômico e delega à regra pura.
//
//export gioPonteHabilitada
func gioPonteHabilitada(acao C.int) C.int {
	return boolC(AcaoHabilitada(atual.Load(), domain.Action(acao)))
}

// gioPontePinca recebe um passo da pinça do trackpad. Chamado na main thread do AppKit: só repassa,
// e o callback do Go leva o trabalho para uma goroutine, como OnAction.
//
//export gioPontePinca
func gioPontePinca(variacao C.double) {
	if cb := atual.Load(); cb != nil && cb.OnPinca != nil {
		cb.OnPinca(float64(variacao))
	}
}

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

// SalvaComo abre o diálogo de salvar do sistema com o nome sugerido e devolve o caminho escolhido.
// Cancelar devolve ("", false), e quem chama não grava nada (AC11.7). Chamada síncrona, como PedeTexto.
// WHY C.free do retorno: a string sai do lado C com dono próprio; copiar para o Go e liberar evita que o
// ponteiro sobreviva ao retorno, igual ao padrão de PedeTexto.
func SalvaComo(nome string) (string, bool) {
	c := C.CString(nome)
	r := C.gioPonteSalvarComo(c)
	C.free(unsafe.Pointer(c))
	if r == nil {
		return "", false
	}
	s := C.GoString(r)
	C.free(unsafe.Pointer(r))
	return s, true
}

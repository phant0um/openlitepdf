package macbridge

import "sync"

// Fila guarda o PDF pedido pelo "Abrir com" do Finder até a janela estar pronta para recebê-lo.
// WHY existe: no lançamento a frio o macOS entrega o arquivo antes de a view do Gio existir.
// O callback só nasce no Attach (quando a ViewEvent chega), então um evento que chegue antes
// não tem para quem ir. Sem esta fila, o arquivo some em silêncio e o app abre vazio.
type Fila struct {
	mu       sync.Mutex
	entrega  func(caminho string) // nil até a janela se anexar; depois, o OnOpenFile
	pendente string
	tem      bool
}

// Recebe entrega o caminho se a janela já aceita arquivo; senão guarda para o Pronta.
// WHY guardar só um: "Abrir com" entrega um arquivo por vez, e um segundo pedido antes do
// Attach substitui o primeiro. Se dois chegarem juntos, o último vence, como no Preview.
func (f *Fila) Recebe(caminho string) {
	f.mu.Lock()
	if f.entrega == nil {
		f.pendente = caminho
		f.tem = true
		f.mu.Unlock()
		return
	}
	entrega := f.entrega
	f.mu.Unlock()
	// WHY fora do lock: o callback abre o PDF em goroutine, mas mantê-lo fora do lock evita
	// que um callback futuro que volte à fila trave o próprio Recebe.
	entrega(caminho)
}

// Pronta registra o callback da janela e drena o caminho pendente, se houver. Chamado no
// Attach, depois de o callback estar guardado. WHY drenar aqui: é o instante em que a janela
// existe, então o pendente sai no mesmo momento em que o caminho novo teria saído.
func (f *Fila) Pronta(entrega func(caminho string)) {
	f.mu.Lock()
	f.entrega = entrega
	if !f.tem || entrega == nil {
		f.mu.Unlock()
		return
	}
	p := f.pendente
	f.pendente = ""
	f.tem = false
	f.mu.Unlock()
	entrega(p)
}

// abertos é a fila do processo inteiro: uma janela só, então um estado global é o certo.
var abertos = &Fila{}

// RecebeArquivo é a entrada do "Abrir com" vinda do laço do Gio. Aplica a mesma regra do drop
// (EscolhePDF): caminho que não é PDF é descartado aqui, sem chegar à janela.
func RecebeArquivo(caminho string) {
	if escolhido, ok := EscolhePDF([]string{caminho}); ok {
		abertos.Recebe(escolhido)
	}
}

// ProntaArquivo liga a fila à janela. Chamado pela ponte depois do Attach.
func ProntaArquivo(entrega func(caminho string)) {
	abertos.Pronta(entrega)
}

package domain

// MaxEditDepth é o teto de anotações pendentes na sessão. Sem ele, uma sessão longa
// cresceria em memória sem limite. Ao passar do teto, o Push é recusado com erro, e
// não descarta o item mais antigo: perder edição calada é pior que avisar.
const MaxEditDepth = 1000

// EditStack guarda as anotações pendentes da sessão e o ramo de refazer. Como NavStack,
// são duas pilhas: Undo tira de items e empilha em redo; Redo faz o caminho inverso.
// Só o que está em items é gravado no próximo save, então Dirty e Items falam do mesmo estado.
type EditStack struct {
	items []Annotation
	redo  []Annotation
}

// Push adiciona uma anotação pendente. Edição nova apaga o ramo de refazer: a história
// desfeita não sobrevive a uma escolha diferente, como em NavStack.Jump.
// O teto é checado antes de qualquer mudança: se recusa, a pilha continua como estava.
func (s *EditStack) Push(a Annotation) error {
	if len(s.items) >= MaxEditDepth {
		return ErrEditStackFull
	}
	s.items = append(s.items, cloneAnnotation(a))
	s.redo = nil
	return nil
}

// Undo desfaz o último Push ou Redo. Devolve false em pilha vazia, sem mexer em nada.
func (s *EditStack) Undo() bool {
	if len(s.items) == 0 {
		return false
	}
	last := s.items[len(s.items)-1]
	s.items = s.items[:len(s.items)-1]
	s.redo = append(s.redo, last)
	return true
}

// Redo refaz o último Undo. Simétrico ao Undo.
func (s *EditStack) Redo() bool {
	if len(s.redo) == 0 {
		return false
	}
	last := s.redo[len(s.redo)-1]
	s.redo = s.redo[:len(s.redo)-1]
	s.items = append(s.items, last)
	return true
}

// Items devolve as anotações pendentes na ordem de criação, em cópia. Uma cópia
// impede que a UI mude a pilha por um slice que ela recebeu; sem clonar os quads,
// o array de números continuaria compartilhado e a mudança vazaria mesmo assim.
func (s *EditStack) Items() []Annotation {
	out := make([]Annotation, len(s.items))
	for i, a := range s.items {
		out[i] = cloneAnnotation(a)
	}
	return out
}

// Dirty diz se há algo pendente para gravar. Desfazer tudo volta a false, porque nada
// sobra para salvar; a UI usa isso para a marca de não salvo no botão de fechar.
func (s *EditStack) Dirty() bool { return len(s.items) > 0 }

// Saved zera a pilha depois de gravar. WHY: depois do save a anotação já está no arquivo.
// Desfazer além do save exigiria reescrever o PDF, e isso fica fora do escopo da v0.1.
// Por isso o save limpa desfazer e refazer, e Items fica vazio: nada mais é pendente.
func (s *EditStack) Saved() {
	s.items = nil
	s.redo = nil
}

// cloneAnnotation copia os quads. Annotation carrega um slice, e um struct copiado por
// valor ainda aponta para o mesmo array; sem esta cópia a pilha compartilharia memória
// com quem a chamou.
func cloneAnnotation(a Annotation) Annotation {
	if a.Quads != nil {
		a.Quads = append([]Quad(nil), a.Quads...)
	}
	return a
}

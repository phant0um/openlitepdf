package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Este teste protege a regra de trava da janela, que já causou dois deadlocks na T052/T053:
// nenhum trecho com e.mu preso pode chamar algo que espera outra goroutine ou a main thread.
//   - e.rend.Faz / e.rend.Abre esperam a fila do render, e um Abre na fila pede e.mu;
//   - macbridge.Pergunta / PedeTexto fazem dispatch_sync para a main thread, que pode estar num
//     frame do Gio esperando e.mu.
//
// HOW: lê o código-fonte do pacote (go/ast) e, em cada função, percorre os comandos na ordem,
// marcando "travado" entre e.mu.Lock() e e.mu.Unlock() (ou até o fim, com defer Unlock). Dentro
// do trecho travado, procura chamadas bloqueantes, diretas ou por um método do estado que as faça.
// Corpos de func literal e de go não contam: rodam em outro momento ou em outra goroutine.
// WHY análise estática: o deadlock só aparece com a janela real e o tempo certo; um teste de
// comportamento ficaria verde quase sempre. A regra no código é determinística.

// I/O de disco também bloqueia: a gravação do estado de leitura (AC9.7) e a resolução do caminho
// canônico tocam o arquivo, e com e.mu preso travariam o laço de quadros enquanto o disco responde.
var primitivasBloqueantes = map[string]bool{
	"e.rend.Faz":          true,
	"e.rend.Abre":         true,
	"macbridge.Pergunta":  true,
	"macbridge.PedeTexto": true,
	"e.leitura.Put":       true,
	"e.leitura.Get":       true,
	"store.Canonical":     true,
	// Impressão (AC8.7): o painel é modal na main thread e espera o render de cada página. Com e.mu
	// preso, o laço de quadros esperaria a main thread e a main thread esperaria a trava. A porta
	// e.impressora é o campo que chama a ponte; macbridge.Imprime é a chamada direta.
	"macbridge.Imprime": true,
	"e.impressora":      true,
}

func TestNadaBloqueanteComTravaPresa(t *testing.T) {
	fset := token.NewFileSet()
	arquivos, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	metodos := map[string]*ast.FuncDecl{}
	for _, nome := range arquivos {
		if strings.HasSuffix(nome, "_test.go") {
			continue
		}
		src, err := os.ReadFile(nome)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, nome, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				metodos[fd.Name.Name] = fd
			}
		}
	}
	if len(metodos) == 0 {
		t.Fatal("nenhuma função lida: o teste não estaria olhando nada")
	}
	for _, fd := range metodos {
		for _, v := range violacoes(fd, metodos) {
			t.Errorf("%s: %s com e.mu preso", fset.Position(fd.Pos()), v)
		}
	}
}

// violacoes devolve as chamadas bloqueantes feitas com e.mu preso dentro de fd.
func violacoes(fd *ast.FuncDecl, metodos map[string]*ast.FuncDecl) []string {
	return percorre(fd.Body.List, false, metodos, fd.Name.Name)
}

// percorre anda por uma lista de comandos marcando quando e.mu está preso. HOW: Lock e Unlock
// no nível da lista mudam o estado; um comando composto (if, for, switch, bloco) é percorrido por
// dentro com o estado de agora, e o estado de fora não muda depois dele. WHY descer nos blocos:
// a primeira versão só olhava o corpo de cima da função, e um Lock dentro de um if (como em
// aplicaAcao) passava sem checagem. WHY não herdar o estado de dentro: o padrão "Lock; if erro
// { Unlock; return }" sai do if destravado, mas o resto da função continua travado.
func percorre(lista []ast.Stmt, travado bool, metodos map[string]*ast.FuncDecl, dono string) []string {
	var out []string
	for _, st := range lista {
		switch {
		case ehChamada(st, "e.mu.Lock"):
			travado = true
			continue
		case ehChamada(st, "e.mu.Unlock"):
			travado = false
			continue
		}
		if subs, exprs, ok := partes(st); ok {
			if travado {
				for _, x := range exprs {
					out = append(out, bloqueantesEm(x, metodos, map[string]bool{dono: true})...)
				}
			}
			for _, sub := range subs {
				out = append(out, percorre(sub, travado, metodos, dono)...)
			}
			continue
		}
		if travado {
			out = append(out, bloqueantesEm(st, metodos, map[string]bool{dono: true})...)
		}
	}
	return out
}

// partes separa um comando composto nas listas de comandos de dentro e nas expressões do cabeçalho
// (condição, init, valor do switch). ok = false para comando simples.
func partes(st ast.Stmt) (subs [][]ast.Stmt, exprs []ast.Node, ok bool) {
	add := func(n ast.Node) {
		if n != nil {
			exprs = append(exprs, n)
		}
	}
	switch v := st.(type) {
	case *ast.BlockStmt:
		return [][]ast.Stmt{v.List}, nil, true
	case *ast.LabeledStmt:
		return [][]ast.Stmt{{v.Stmt}}, nil, true
	case *ast.IfStmt:
		add(v.Init)
		add(v.Cond)
		subs = append(subs, v.Body.List)
		if v.Else != nil {
			subs = append(subs, []ast.Stmt{v.Else})
		}
		return subs, exprs, true
	case *ast.ForStmt:
		add(v.Init)
		add(v.Cond)
		add(v.Post)
		return [][]ast.Stmt{v.Body.List}, exprs, true
	case *ast.RangeStmt:
		add(v.X)
		return [][]ast.Stmt{v.Body.List}, exprs, true
	case *ast.SwitchStmt:
		add(v.Init)
		add(v.Tag)
		return clausulas(v.Body), exprs, true
	case *ast.TypeSwitchStmt:
		add(v.Init)
		add(v.Assign)
		return clausulas(v.Body), exprs, true
	case *ast.SelectStmt:
		return clausulas(v.Body), nil, true
	}
	return nil, nil, false
}

// clausulas devolve o corpo de cada case/comm de um switch ou select.
func clausulas(b *ast.BlockStmt) [][]ast.Stmt {
	var out [][]ast.Stmt
	for _, c := range b.List {
		switch cc := c.(type) {
		case *ast.CaseClause:
			out = append(out, cc.Body)
		case *ast.CommClause:
			out = append(out, cc.Body)
		}
	}
	return out
}

// bloqueantesEm acha chamadas bloqueantes em n, seguindo métodos do estado (e.x()) de forma
// transitiva. visitados evita laço infinito em recursão.
func bloqueantesEm(n ast.Node, metodos map[string]*ast.FuncDecl, visitados map[string]bool) []string {
	var out []string
	ast.Inspect(n, func(x ast.Node) bool {
		switch c := x.(type) {
		case *ast.FuncLit, *ast.GoStmt:
			return false
		case *ast.CallExpr:
			nome := nomeDe(c.Fun)
			if primitivasBloqueantes[nome] {
				out = append(out, nome)
			}
			if m, ok := strings.CutPrefix(nome, "e."); ok && !strings.Contains(m, ".") && !visitados[m] {
				if fd, ok := metodos[m]; ok {
					visitados[m] = true
					for _, v := range bloqueantesEm(fd.Body, metodos, visitados) {
						out = append(out, nome+" -> "+v)
					}
				}
			}
		}
		return true
	})
	return out
}

func ehChamada(st ast.Stmt, nome string) bool {
	es, ok := st.(*ast.ExprStmt)
	if !ok {
		return false
	}
	c, ok := es.X.(*ast.CallExpr)
	return ok && nomeDe(c.Fun) == nome
}

// nomeDe escreve um seletor como texto ("e.rend.Faz"); outras expressões devolvem "".
func nomeDe(x ast.Expr) string {
	switch v := x.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		if base := nomeDe(v.X); base != "" {
			return base + "." + v.Sel.Name
		}
	}
	return ""
}

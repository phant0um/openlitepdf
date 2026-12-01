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

var primitivasBloqueantes = map[string]bool{
	"e.rend.Faz":          true,
	"e.rend.Abre":         true,
	"macbridge.Pergunta":  true,
	"macbridge.PedeTexto": true,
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
	var out []string
	travado := false
	for _, st := range fd.Body.List {
		switch {
		case ehChamada(st, "e.mu.Lock"):
			travado = true
			continue
		case ehChamada(st, "e.mu.Unlock"):
			travado = false
			continue
		}
		if travado {
			out = append(out, bloqueantesEm(st, metodos, map[string]bool{fd.Name.Name: true})...)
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

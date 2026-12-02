package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// A marca de não salvo acompanha Desfazer e Refazer (AC9.1 e AC9.2). Sem a sincronia, depois de
// desfazer tudo o botão de fechar ainda mostra a alteração e o fechar pergunta por nada.
// HOW: lê window.go com go/parser e, dentro de aplicaAcao, exige que o ramo onde aplicaEdicao
// devolve true chame sincronizaEditadoLocked. WHY análise de código e não comportamento: a marca
// vai para macbridge.SetEdited, que só existe com a janela nativa, e a janela não sobe em teste.
// O padrão segue trava_test.go, que também prova uma regra da janela lendo o AST.
func TestAplicaAcaoSincronizaMarcaDeNaoSalvo(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "window.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var corpo *ast.BlockStmt
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == "aplicaAcao" && fd.Body != nil {
			corpo = fd.Body
		}
	}
	// Sem a função, o teste não estaria olhando nada e passaria por engano.
	if corpo == nil {
		t.Fatal("aplicaAcao não achada em window.go: o teste não estaria olhando nada")
	}

	achou := false
	ast.Inspect(corpo, func(n ast.Node) bool {
		ifs, ok := n.(*ast.IfStmt)
		if !ok || !chamaMetodo(ifs.Cond, "aplicaEdicao") {
			return true
		}
		achou = true
		if !chamaMetodo(ifs.Body, "sincronizaEditadoLocked") {
			t.Errorf("%s: ramo de aplicaEdicao em aplicaAcao não chama sincronizaEditadoLocked", fset.Position(ifs.Pos()))
		}
		return true
	})
	if !achou {
		t.Fatal("nenhum if com aplicaEdicao em aplicaAcao: a regra de sincronia não estaria sendo verificada")
	}
}

// chamaMetodo diz se há uma chamada de método com esse nome dentro de n.
func chamaMetodo(n ast.Node, nome string) bool {
	achou := false
	ast.Inspect(n, func(m ast.Node) bool {
		if c, ok := m.(*ast.CallExpr); ok {
			if s, ok := c.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == nome {
				achou = true
			}
		}
		return !achou
	})
	return achou
}

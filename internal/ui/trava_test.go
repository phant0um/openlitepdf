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
// HOW: lê o código-fonte do pacote (go/ast) e analisa três tipos de raiz:
//   - cada função declarada, do início do corpo, com e.mu solto;
//   - cada func literal, como raiz própria. Dentro dela, Lock e Unlock valem como nas funções.
//     Uma literal passada como argumento de travado(...) roda com a trava presa, porque travado é o
//     que segura e.mu; por isso ela começa travada;
//   - marcando "travado" entre e.mu.Lock() e e.mu.Unlock() (ou até o fim, com defer Unlock). Dentro
//     do trecho travado, procura chamadas bloqueantes, diretas ou por algo que as faça: método do
//     estado (e.x()) ou função livre do pacote (salvaComConfirmacao(...)), de forma transitiva.
//
// Limite conhecido: a análise não segue a chamada de um objeto de outro pacote (ed.Responde, por
// exemplo, que chama Grava dentro de edicao). Por isso o que cruza um pacote entra na lista de
// primitivas pelo nome do seletor, e não pelo corpo do método.
// WHY análise estática: o deadlock só aparece com a janela real e o tempo certo; um teste de
// comportamento ficaria verde quase sempre. A regra no código é determinística.

// I/O de disco ou de worker também bloqueia: a gravação do estado de leitura (AC9.7), a resolução do
// caminho canônico e o save do PDF tocam o arquivo ou o subprocesso, e com e.mu preso travariam o
// laço de quadros enquanto o disco ou o worker respondem (até 30 s por anotação).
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
	// Gravação (ETAPA 2): cada Grava vai ao worker, que é um subprocesso com até 30 s por anotação.
	// g.Grava é a porta do editor; a.grav.Grava é o adaptador do documento; store.Save é o save direto.
	// WHY ed.Salvar e ed.ConfirmaDuplicata entram pelo nome: chamam Grava dentro do pacote edicao,
	// e a análise não entra lá.
	"g.Grava":              true,
	"a.grav.Grava":         true,
	"store.Save":           true,
	"ed.Salvar":            true,
	"ed.ConfirmaDuplicata": true,
	// Seletor de arquivo (AC9.x): o NSOpenPanel é modal na main thread, igual ao NSAlert.
	"e.exp.ChooseFile": true,
	// Exportar Anotações e citação (v0.2, AC10.7, AC11.7). O NSSavePanel é modal na main thread,
	// como o NSOpenPanel. WHY finalizaExport e gravaAtomico pelo nome: o diálogo chega a
	// finalizaExport como valor de função (pede), e a análise não segue valor de função; a gravação
	// faz fsync e rename no disco. vault.Acha e vault.Relativo fazem stat e EvalSymlinks, que num
	// disco de rede podem demorar. Edição liberada por Michel em 2026-12-09.
	"macbridge.SalvaComo": true,
	"finalizaExport":      true,
	"gravaAtomico":        true,
	"gravaAtomicoCom":     true,
	"vault.Acha":          true,
	"vault.Relativo":      true,
}

// raizLiteral é uma func literal do pacote com o estado de trava com que começa. travado = true
// quando ela é argumento de travado(...), o que quer dizer que roda com e.mu presa.
type raizLiteral struct {
	fl      *ast.FuncLit
	travado bool
}

func TestNadaBloqueanteComTravaPresa(t *testing.T) {
	fset := token.NewFileSet()
	arquivos, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	metodos := map[string]*ast.FuncDecl{}
	var literais []raizLiteral
	argTravado := map[*ast.FuncLit]bool{}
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
		// WHY uma passada só para as literais: a travado(func(){...}) só se identifica olhando a
		// chamada que contém a literal, e a literal em si não diz quem a recebe.
		ast.Inspect(f, func(n ast.Node) bool {
			switch c := n.(type) {
			case *ast.CallExpr:
				if nomeDe(c.Fun) == "travado" {
					for _, arg := range c.Args {
						if fl, ok := arg.(*ast.FuncLit); ok {
							argTravado[fl] = true
						}
					}
				}
			case *ast.FuncLit:
				literais = append(literais, raizLiteral{fl: c})
			}
			return true
		})
	}
	if len(metodos) == 0 {
		t.Fatal("nenhuma função lida: o teste não estaria olhando nada")
	}
	for _, fd := range metodos {
		for _, v := range violacoes(fd, metodos) {
			t.Errorf("%s: %s com e.mu preso", fset.Position(fd.Pos()), v)
		}
	}
	for _, r := range literais {
		// WHY ler a literal como raiz: uma goroutine ou um closure que faz e.mu.Lock(); Pergunta(); ...
		// roda sem nenhum outro trecho na frente, e só a análise da própria literal a pega.
		r.travado = argTravado[r.fl]
		dono := "func literal em " + fset.Position(r.fl.Pos()).String()
		for _, v := range percorre(r.fl.Body.List, r.travado, metodos, dono) {
			t.Errorf("%s: %s com e.mu preso", fset.Position(r.fl.Pos()), v)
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

// bloqueantesEm acha chamadas bloqueantes em n, seguindo o que a chamada executa de forma
// transitiva: método do estado (e.x()) e função livre do pacote (x()). visitados evita laço
// infinito em recursão. WHY seguir função livre: salvaComConfirmacao é uma função do pacote, não
// método; a versão antiga só seguia e.<método>, e a função passou por baixo da regra.
// WHY não entrar em func literal nem em go: a literal é raiz própria (ver TestNadaBloqueante...),
// e a goroutine roda em outro momento; o corpo de um go não está sob a trava de quem o criou.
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
			if m, ok := alvoSeguivel(nome); ok && !visitados[m] {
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

// alvoSeguivel diz qual função declarada no pacote uma chamada executa: "e.x" vira "x" (método do
// estado) e "x" vira "x" (função livre). Seletor de outro objeto ("ed.Salvar") não segue: o corpo
// dele está em outro pacote ou em outro tipo, e a regra fica na lista de primitivas.
func alvoSeguivel(nome string) (string, bool) {
	if nome == "" {
		return "", false
	}
	m, ok := strings.CutPrefix(nome, "e.")
	if !ok {
		m = nome
	}
	if strings.Contains(m, ".") {
		return "", false
	}
	return m, true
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

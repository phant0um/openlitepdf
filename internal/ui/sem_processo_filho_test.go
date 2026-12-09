package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// AC6.6, parte "nenhum processo filho": clicar num link (GoTo, URI, OpenAction, AA) nunca cria
// processo. WHY varrer o código e não rodar o link: o efeito de abrir URL cai no NSWorkspace do
// sistema, e um teste que rodasse isso abriria navegador de verdade. Proibir a chamada na fonte
// pega a regressão antes de ela existir em tempo de execução.
// WHY internal/domain também: a política de link (allowlist) mora lá, e um exec novo ali
// estaria no caminho de link mesmo sem passar por internal/ui.
// O save usa os/exec no writer/supervisor, mas esse caminho não é de link, então fica fora.

// Raízes do caminho de link. O teste roda com o diretório do pacote (internal/ui) como cwd.
var raizesDoCaminhoDeLink = []string{".", filepath.Join("..", "domain")}

// Chamadas que criam processo. Nome do pacote + nome da função, pelo texto do seletor: o
// código do repo não aliasa esses pacotes, e um alias novo ainda cai no import os/exec, que
// é proibido direto.
var chamadasDeProcesso = map[string]map[string]bool{
	"syscall": {"ForkExec": true, "Exec": true},
	"os":      {"StartProcess": true},
}

// Padrões de criação de processo no ObjC. WHY \b-like com lookbehind manual: "system(" dentro
// de "ponte_system(" é outra função, e não pode reprovar à toa.
var padroesObjC = []*regexp.Regexp{
	regexp.MustCompile(`\bNSTask\b`),
	regexp.MustCompile(`\bposix_spawnp?\b`),
	regexp.MustCompile(`(?:^|[^A-Za-z0-9_])system\s*\(`),
	regexp.MustCompile(`(?:^|[^A-Za-z0-9_])popen\s*\(`),
}

// violacoesGo devolve as linhas proibidas de um arquivo Go: import de os/exec ou seletor de
// criação de processo. WHY AST e não grep: o grep pega texto em comentário e string; o AST só
// vê uso real.
func violacoesGo(nome string, src []byte) []string {
	fset := token.NewFileSet()
	arq, err := parser.ParseFile(fset, nome, src, parser.ParseComments)
	if err != nil {
		return []string{nome + ": erro de parse: " + err.Error()}
	}
	var achados []string
	for _, imp := range arq.Imports {
		if caminho, _ := strconv.Unquote(imp.Path.Value); caminho == "os/exec" {
			achados = append(achados, fset.Position(imp.Pos()).String()+": importa os/exec")
		}
	}
	ast.Inspect(arq, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pac, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		if chamadasDeProcesso[pac.Name][sel.Sel.Name] {
			achados = append(achados, fset.Position(sel.Pos()).String()+": usa "+pac.Name+"."+sel.Sel.Name)
		}
		return true
	})
	return achados
}

// semComentariosObjC tira comentários // e /* */ antes da busca textual. WHY: ponte_darwin.m
// cita NSTask num comentário que explica a escolha do NSWorkspace; sem tirar comentário, o
// próprio texto da justificativa reprovaria o código correto.
// Limite conhecido: "//" dentro de string literal apaga o resto da linha. Aceito porque não há
// URL literal no caminho de link; se aparecer, o teste de posição positiva acima pega a perda.
var (
	reBlocoC = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reLinhaC = regexp.MustCompile(`//[^\n]*`)
)

func semComentariosObjC(src string) string {
	return reLinhaC.ReplaceAllString(reBlocoC.ReplaceAllString(src, ""), "")
}

// violacoesObjC devolve as linhas de um .m/.h que criam processo em vez de usar NSWorkspace.
func violacoesObjC(nome, src string) []string {
	limpo := semComentariosObjC(src)
	var achados []string
	for _, linha := range strings.Split(limpo, "\n") {
		for _, re := range padroesObjC {
			if re.MatchString(linha) {
				achados = append(achados, nome+": "+strings.TrimSpace(linha))
				break
			}
		}
	}
	return achados
}

// arquivosDoCaminho lista .go não-teste e .m/.h das raízes. WHY devolve a contagem junto: um
// walk que não acha nada passaria verde (falso verde de população vazia), e o teste exige
// população não vazia antes de contar os achados.
func arquivosDoCaminho(t *testing.T) (goFiles, objc []string) {
	t.Helper()
	for _, raiz := range raizesDoCaminhoDeLink {
		err := filepath.WalkDir(raiz, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			switch {
			case strings.HasSuffix(p, "_test.go"):
			case strings.HasSuffix(p, ".go"):
				goFiles = append(goFiles, p)
			case strings.HasSuffix(p, ".m"), strings.HasSuffix(p, ".h"):
				objc = append(objc, p)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("AC6.6: walk de %s: %v", raiz, err)
		}
	}
	return goFiles, objc
}

// AC6.6 "nenhum processo filho" no código do caminho de link.
func TestAC66CaminhoDeLinkNaoCriaProcesso(t *testing.T) {
	goFiles, objc := arquivosDoCaminho(t)
	// População: ui tem dezenas de .go e a ponte macOS tem os .m. Se a conta cair a zero, o
	// caminho está errado e a varredura não viu nada.
	if len(goFiles) < 20 || len(objc) < 3 {
		t.Fatalf("AC6.6: população pequena demais (go=%d, objc=%d); o walk não achou o caminho de link", len(goFiles), len(objc))
	}
	var achados []string
	for _, p := range goFiles {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		achados = append(achados, violacoesGo(p, src)...)
	}
	for _, p := range objc {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		achados = append(achados, violacoesObjC(p, string(src))...)
	}
	if len(achados) > 0 {
		t.Fatalf("AC6.6: caminho de link cria processo:\n%s", strings.Join(achados, "\n"))
	}
	// Posição positiva: a abertura de URL tem de passar pelo NSWorkspace. Sem isso, um
	// refactor que tirasse o openURL e não pusesse nada também ficaria verde.
	dados, err := os.ReadFile(filepath.Join("macbridge", "ponte_darwin.m"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(semComentariosObjC(string(dados)), "[[NSWorkspace sharedWorkspace] openURL:") {
		t.Fatal("AC6.6: ponte_darwin.m não abre URL por NSWorkspace openURL")
	}
}

// Negativo plantado do próprio verificador: fonte sintética com os/exec e um .m com NSTask
// têm de reprovar. Sem isso, o verificador acima poderia ser um no-op verde.
func TestAC66VerificadorReprovaNegativosPlantados(t *testing.T) {
	goSujo := []byte(`package x

import "os/exec"

func f() { _ = exec.Command("open", "x").Run() }
`)
	if len(violacoesGo("sintetico.go", goSujo)) == 0 {
		t.Fatal("negativo: import os/exec não reprovou")
	}
	goSyscall := []byte(`package x

import "syscall"

func g() { _ = syscall.ForkExec("/bin/sh", nil, nil) }
`)
	if len(violacoesGo("sintetico2.go", goSyscall)) == 0 {
		t.Fatal("negativo: syscall.ForkExec não reprovou")
	}
	objcSujo := `NSTask *t = [[NSTask alloc] init];
system("open http://x");`
	if len(violacoesObjC("sintetico.m", objcSujo)) < 2 {
		t.Fatal("negativo: NSTask e system( não reprovaram no .m")
	}
	// Positivo do verificador: comentário com NSTask não reprova, e NSWorkspace passa.
	objcLimpo := "// WHY NSWorkspace e não NSTask: o NSTask criaria processo.\n[[NSWorkspace sharedWorkspace] openURL:u];"
	if got := violacoesObjC("limpo.m", objcLimpo); len(got) != 0 {
		t.Fatalf("falso positivo em comentário/NSWorkspace: %v", got)
	}
}

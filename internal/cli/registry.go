package cli

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"sort"
	"time"

	"openlitepdf/internal/worker"
)

// Command é um subcomando do binário. O registro nasce vazio nesta tarefa: os
// subcomandos reais entram nas tarefas seguintes (render, info, search, doctor, annotate).
type Command struct {
	Name string
	// Usage é uma linha só: aparece na lista do --help global e no uso do próprio subcomando.
	Usage string
	// Flags registra as flags próprias. O FlagSet já traz --json antes desta chamada,
	// então um subcomando não precisa declará-lo; redeclarar "json" dá panic do pacote flag.
	Flags func(fs *flag.FlagSet)
	// Run recebe só os posicionais. As flags já passaram pelo parser e o valor de cada
	// uma se lê em env.Flags, que é o único lugar que conhece o tipo de cada flag.
	Run func(ctx context.Context, env Env, args []string) error
}

// Env é o que o despacho entrega a um subcomando. Os writers chegam injetados para
// que o teste leia a saída em memória, sem processo filho.
type Env struct {
	Stdout io.Writer
	Stderr io.Writer
	JSON   bool
	Flags  *flag.FlagSet
}

// WriteOut é o caminho padrão de texto no stdout. Comando novo deve usar este método
// e não fmt.Fprint: sem a sanitização, um título de bookmark com ESC reescreve o terminal.
func (e Env) WriteOut(s string) { writeText(e.Stdout, s) }

// WriteErr é o mesmo que WriteOut, para o stderr (progresso e erro).
func (e Env) WriteErr(s string) { writeText(e.Stderr, s) }

// WriteJSON escreve o valor como uma linha JSON no stdout. Não sanitiza, e isso é decisão:
// o encoder escapa C0 como \u00XX, mas deixa C1 (U+0080..U+009F) e bidi (U+202A..U+202E)
// passarem cruos. O AC7.4 e a ADR 0002 exigem a limpeza só na saída sem --json, porque o
// JSON é dado para programa e a string original precisa chegar intacta ao parser.
func (e Env) WriteJSON(v any) error {
	return json.NewEncoder(e.Stdout).Encode(v)
}

// Registry guarda os subcomandos por nome. Um mapa basta: a ordem de exibição sai
// de sorted(), então o registro não precisa manter ordem própria.
type Registry struct {
	cmds map[string]Command
}

// newRegistry monta o registro e dá panic em erro de programação. WHY: um nome vazio,
// um nome com "-", o nome interno do worker ou duplicado sombrearia outro subcomando
// sem nenhum sinal na execução, então é melhor falhar no primeiro teste que montar o registro.
func newRegistry(cmds ...Command) *Registry {
	r := &Registry{cmds: make(map[string]Command, len(cmds))}
	for _, c := range cmds {
		if c.Name == "" || c.Name[0] == '-' || c.Name == worker.Subcommand {
			panic("cli: nome de subcomando inválido: " + c.Name)
		}
		if c.Run == nil {
			panic("cli: subcomando sem Run: " + c.Name)
		}
		if _, dup := r.cmds[c.Name]; dup {
			panic("cli: subcomando duplicado: " + c.Name)
		}
		r.cmds[c.Name] = c
	}
	return r
}

// defaultRegistry é o registro do binário: os subcomandos com o PDFium real como opener.
func defaultRegistry() *Registry {
	return newRegistry(commands(openDocument)...)
}

// commands devolve os subcomandos com o opener injetado. WHY função e não lista fixa: o
// teste monta o registro com um motor fake e prova o despacho sem WASM.
func commands(open openFunc) []Command {
	return []Command{
		infoCommand(open), renderCommand(open), searchCommand(open), doctorCommand(doctorProd()),
		annotateCommand(annotDeps{open: open, newSaver: ProductionSaver, now: time.Now}),
		// WHY o registro é o único lugar que liga um subcomando ao binário: sem esta linha o cite e o
		// export-annots existem no pacote, passam nos testes de comando, e o usuário recebe "subcomando
		// desconhecido" (exit 2) sem nenhum sinal na compilação.
		citeCommand(citeDeps{open: open}),
		exportCommand(exportDeps{open: open, now: time.Now}),
	}
}

func (r *Registry) lookup(name string) (Command, bool) {
	c, ok := r.cmds[name]
	return c, ok
}

// sorted devolve os comandos por nome. O mapa não tem ordem, e o --help precisa ser
// estável entre execuções para o teste comparar a saída.
func (r *Registry) sorted() []Command {
	out := make([]Command, 0, len(r.cmds))
	for _, c := range r.cmds {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Package cli é a porta de entrada headless do binário. Fica separado de
// main.go para que o teste chame Run com writers em memória, sem processo
// filho, e para que a UI futura reuse o mesmo despacho sem depender de os.Args.
package cli

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"openlitepdf/internal/store"
	"openlitepdf/internal/worker"
)

// Versão fixa no código e não por -ldflags: um ldflags esquecido no build
// deixaria o binário mentir sobre a própria versão, e aqui o valor cabe numa linha.
const version = "0.1.0-dev"

// Run despacha os argumentos e devolve o exit code. Não chama os.Exit: quem
// decide o processo é o main, o que mantém a função testável em memória.
func Run(args []string, stdout, stderr io.Writer) int {
	ctx := context.Background()
	// WHY só fora do worker: signal.Notify troca a ação padrão de SIGINT e SIGTERM por um canal.
	// Se o processo filho __worker instalasse o handler, ele deixaria de morrer com o sinal e
	// o kill do pai não o derrubaria. O pai (que faz o save) instala; o filho não.
	if len(args) == 0 || args[0] != worker.Subcommand {
		var stop func()
		ctx, stop = store.WithSignals(ctx)
		defer stop()
	}
	return dispatch(ctx, defaultRegistry(), args, stdout, stderr)
}

// dispatch é o núcleo testável: recebe o registro como parâmetro, então o teste monta
// um registro com comandos fake sem mexer no registro do binário.
func dispatch(ctx context.Context, reg *Registry, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		writeText(stderr, globalUsage(reg))
		return 2
	}

	switch args[0] {
	case "--version":
		// Erro de escrita em stdout é ignorado de propósito: sem terminal
		// para reportar a falha, retornar erro só mudaria o exit code.
		writeText(stdout, "openlitepdf "+version+"\n")
		return 0
	case "--help", "-h":
		writeText(stdout, globalUsage(reg))
		return 0
	case worker.Subcommand:
		// WHY fora do registro: o worker não aparece no uso, e o usuário não deve
		// invocá-lo. Ele também não passa pelo parser de flags, porque o protocolo
		// é o handshake pelos fds herdados e não argumentos de linha de comando.
		// WHY os.Stdin direto e não o io.Reader recebido: o pedido do worker vem do processo
		// pai pelo stdin real, e Run só repassa. Os fds 3, 4 e 5 são os herdados pelo ExtraFiles
		// do pai; os.NewFile não valida o fd, o fstat do handshake é quem reprova um fd inválido.
		return worker.Main(os.Stdin, stdout, stderr,
			os.NewFile(3, "handshake"), os.NewFile(4, "entrada"), os.NewFile(5, "temporario"))
	}

	cmd, ok := reg.lookup(args[0])
	if !ok {
		// Subcomando desconhecido é uso inválido (exit 2, ADR 0002), não erro de execução:
		// o usuário digitou errado, nada foi tentado.
		writeText(stderr, "subcomando desconhecido: "+args[0]+"\n"+globalUsage(reg))
		return 2
	}

	// WHY ContinueOnError e saída em io.Discard: o pacote flag imprimiria o próprio erro e
	// o próprio uso. Aqui a mensagem de erro é nossa, e o uso passa pelo writeText.
	fs := flag.NewFlagSet(cmd.Name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	jsonOut := fs.Bool("json", false, "saída em JSON no stdout")
	if cmd.Flags != nil {
		cmd.Flags(fs)
	}

	pos, help, err := parseArgs(cmd.Name, fs, args[1:])
	env := Env{Stdout: stdout, Stderr: stderr, JSON: *jsonOut, Flags: fs}
	if err != nil {
		// Erro de uso sai antes de o comando rodar: é isto que deixa AC2.3 (render --page 0)
		// dar exit 2 sem nada no stdout, porque o comando nunca chega a escrever.
		return reportError(env, err)
	}
	if help {
		// Uso do subcomando sai no stdout com exit 0: pedir ajuda não é erro.
		writeText(stdout, cmdUsage(cmd, fs))
		return 0
	}
	if err := cmd.Run(ctx, env, pos); err != nil {
		return reportError(env, err)
	}
	return 0
}

// globalUsage lista o formato geral e os subcomandos registrados. Com o registro vazio
// mostra só o formato, e o worker fica de fora de propósito.
func globalUsage(reg *Registry) string {
	var b strings.Builder
	b.WriteString("uso: openlitepdf <comando> [opções] [argumentos]\n")
	b.WriteString("       openlitepdf --version\n")
	b.WriteString("       openlitepdf --help\n")
	if cmds := reg.sorted(); len(cmds) > 0 {
		b.WriteString("\ncomandos:\n")
		for _, c := range cmds {
			b.WriteString("  " + c.Name + "  " + c.Usage + "\n")
		}
	}
	return b.String()
}

// cmdUsage mostra o uso de um subcomando com as flags que o pacote flag formata. O
// PrintDefaults escreve num buffer e não direto no stdout, para o texto passar pelo writeText.
func cmdUsage(cmd Command, fs *flag.FlagSet) string {
	var b bytes.Buffer
	fmt.Fprintf(&b, "uso: openlitepdf %s [opções] [argumentos]\n%s\n", cmd.Name, cmd.Usage)
	fs.SetOutput(&b)
	fs.PrintDefaults()
	return b.String()
}

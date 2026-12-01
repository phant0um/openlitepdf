package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"openlitepdf/internal/domain"
)

// fakeState guarda o que o comando fake viu e o que deve fazer. Um estado por caso da
// tabela: o registro é montado de novo a cada teste, então nada vaza entre casos.
type fakeState struct {
	calls  int
	args   []string
	page   *int
	raw    *bool
	ret    error
	out    string
	errOut string
}

// fakeRegistry monta um registro com dois comandos fake. "fake" aceita flags quaisquer
// e devolve o que o caso pedir; "render" valida a página antes de escrever, como o AC2.3
// exige (a validação real é da T041).
func fakeRegistry(st *fakeState) *Registry {
	return newRegistry(
		Command{
			Name:  "fake",
			Usage: "comando de teste",
			Flags: func(fs *flag.FlagSet) {
				st.page = fs.Int("page", 1, "página")
				st.raw = fs.Bool("raw", false, "modo cru")
			},
			Run: func(ctx context.Context, env Env, args []string) error {
				st.calls++
				st.args = args
				if st.out != "" {
					env.WriteOut(st.out)
				}
				if st.errOut != "" {
					env.WriteErr(st.errOut)
				}
				return st.ret
			},
		},
		Command{
			Name:  "render",
			Usage: "comando de teste de página",
			Flags: func(fs *flag.FlagSet) {
				st.page = fs.Int("page", 1, "página")
			},
			Run: func(ctx context.Context, env Env, args []string) error {
				st.calls++
				// Validação antes de qualquer escrita: é isto que mantém o stdout vazio no AC2.3.
				if *st.page < 1 || *st.page > 3 {
					return domain.ErrPageRange
				}
				env.WriteOut("PNG\n")
				return nil
			},
		},
	)
}

// runCase executa dispatch com o registro fake e devolve código, stdout e stderr.
func runCase(args []string, st *fakeState) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := dispatch(context.Background(), fakeRegistry(st), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// Tabela em vez de um teste por caso: todos os casos compartilham o mesmo esqueleto
// (montar o registro, rodar, checar código e saída). Cada linha é um efeito observado.
func TestDispatch(t *testing.T) {
	cases := []struct {
		name      string
		args      []string
		setup     func(st *fakeState)
		wantCode  int
		wantCalls int
		wantArgs  []string
		wantPage  int // 0 = não checar
		noStdout  bool
		stderrHas string
		stdoutHas string
		stderrNot []string
		stdoutNot []string
	}{
		// Posicionais e "--".
		{name: "-x.pdf sem -- é flag desconhecida", args: []string{"fake", "-x.pdf"}, wantCode: 2, wantCalls: 0, noStdout: true, stderrHas: "flag desconhecida"},
		{name: "-- torna -x.pdf posicional", args: []string{"fake", "--", "-x.pdf"}, wantCode: 0, wantCalls: 1, wantArgs: []string{"-x.pdf"}},
		{name: "flag depois do posicional funciona", args: []string{"fake", "arquivo.pdf", "--page", "3"}, wantCode: 0, wantCalls: 1, wantArgs: []string{"arquivo.pdf"}, wantPage: 3},
		{name: "flag antes do posicional funciona", args: []string{"fake", "--page", "3", "arquivo.pdf"}, wantCode: 0, wantCalls: 1, wantArgs: []string{"arquivo.pdf"}, wantPage: 3},
		{name: "-- sozinho não vira posicional", args: []string{"fake", "--"}, wantCode: 0, wantCalls: 1},
		{name: "depois de -- uma flag real vira posicional", args: []string{"fake", "--", "--page"}, wantCode: 0, wantCalls: 1, wantArgs: []string{"--page"}, wantPage: 1},
		{name: "- sozinho é posicional", args: []string{"fake", "-"}, wantCode: 0, wantCalls: 1, wantArgs: []string{"-"}},

		// Flags inválidas: sempre exit 2, comando nunca roda, stdout vazio.
		{name: "flag desconhecida dá 2 sem stdout", args: []string{"fake", "--bogus"}, wantCode: 2, wantCalls: 0, noStdout: true, stderrHas: "flag desconhecida"},
		{name: "flag repetida dá 2", args: []string{"fake", "--page", "1", "--page", "2"}, wantCode: 2, wantCalls: 0, noStdout: true, stderrHas: "flag repetida"},
		{name: "flag repetida booleana dá 2", args: []string{"fake", "--raw", "--raw"}, wantCode: 2, wantCalls: 0, noStdout: true, stderrHas: "flag repetida"},
		{name: "valor inválido --page abc dá 2", args: []string{"fake", "--page", "abc"}, wantCode: 2, wantCalls: 0, noStdout: true, stderrHas: "valor inválido"},
		{name: "flag sem valor no fim dá 2", args: []string{"fake", "--page"}, wantCode: 2, wantCalls: 0, noStdout: true, stderrHas: "precisa de valor"},
		{name: "-- como valor de flag dá 2", args: []string{"fake", "--page", "--"}, wantCode: 2, wantCalls: 0, noStdout: true, stderrHas: "precisa de valor"},
		{name: "-h curta tem o uso no stdout", args: []string{"fake", "-h"}, wantCode: 0, wantCalls: 0, stdoutHas: "uso: openlitepdf fake"},

		// AC2.3: render --page 0 dá exit 2 sem stdout. O fake valida antes de escrever.
		{name: "AC2.3 render --page 0 dá 2 sem stdout", args: []string{"render", "--page", "0"}, wantCode: 2, wantCalls: 1, noStdout: true},
		{name: "AC2.3 render --page abc não chega ao comando", args: []string{"render", "--page", "abc"}, wantCode: 2, wantCalls: 0, noStdout: true},

		// Exit codes pelo catálogo do domínio.
		{name: "sentinela de uso (ErrPageRange) dá 2", args: []string{"fake"}, setup: func(st *fakeState) { st.ret = domain.ErrPageRange }, wantCode: 2, wantCalls: 1, stderrHas: "A página não existe"},
		{name: "sentinela de falha (ErrDiskChanged) dá 1", args: []string{"fake"}, setup: func(st *fakeState) { st.ret = domain.ErrDiskChanged }, wantCode: 1, wantCalls: 1},
		{name: "sentinela de dependência (ErrSandboxMissing) dá 3", args: []string{"fake"}, setup: func(st *fakeState) { st.ret = domain.ErrSandboxMissing }, wantCode: 3, wantCalls: 1},
		{name: "sentinela embrulhado com %w ainda acha o catálogo", args: []string{"fake"}, setup: func(st *fakeState) { st.ret = wrapped(domain.ErrPageRange) }, wantCode: 2, wantCalls: 1},
		{name: "erro desconhecido dá 1", args: []string{"fake"}, setup: func(st *fakeState) { st.ret = errors.New("boom") }, wantCode: 1, wantCalls: 1},
		{name: "UserError montado à mão com Exit 0 não vira sucesso", args: []string{"fake"}, setup: func(st *fakeState) {
			st.ret = domain.UserError{Code: "x", Cause: "causa", Next: "passo"}
		}, wantCode: 1, wantCalls: 1},

		// Sucesso sem erro.
		{name: "sem erro dá 0", args: []string{"fake"}, wantCode: 0, wantCalls: 1},

		// Sanitização: sem --json, texto que vai para o terminal não carrega C0, C1 nem bidi.
		{
			name:     "stdout sem --json sai sanitizado (ESC, C1, bidi)",
			args:     []string{"fake"},
			setup:    func(st *fakeState) { st.out = "\x1b[31mtit\xc2\x9bulo\xe2\x80\xaetxt" },
			wantCode: 0, wantCalls: 1,
			stdoutHas: "tit", stdoutNot: []string{"\x1b", "\xc2\x9b", "\xe2\x80\xae"},
		},
		{
			name: "stderr de erro sem --json sai sanitizado",
			args: []string{"fake"},
			setup: func(st *fakeState) {
				st.ret = domain.UserError{Code: "x", Cause: "causa\x1b[0m\xc2\x9b", Next: "passo\xe2\x80\xae", Exit: domain.ExitFail}
			},
			wantCode: 1, wantCalls: 1,
			stderrHas: "causa", stderrNot: []string{"\x1b", "\xc2\x9b", "\xe2\x80\xae"},
		},
		{
			name:     "stderr via WriteErr sem --json sai sanitizado",
			args:     []string{"fake"},
			setup:    func(st *fakeState) { st.errOut = "aviso\x1b[2J\xe2\x80\xae" },
			wantCode: 0, wantCalls: 1,
			stderrHas: "aviso", stderrNot: []string{"\x1b", "\xe2\x80\xae"},
		},

		// Subcomandos e uso.
		{name: "subcomando desconhecido dá 2 com uso no stderr", args: []string{"bogus"}, wantCode: 2, noStdout: true, stderrHas: "subcomando desconhecido"},
		{name: "--help global dá 0 com uso no stdout", args: []string{"--help"}, wantCode: 0, stdoutHas: "uso: openlitepdf"},
		// "__worker" chamado direto fica FORA desta tabela: ver TestWorkerDiretoSemHandshake.
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &fakeState{}
			if tc.setup != nil {
				tc.setup(st)
			}
			code, stdout, stderr := runCase(tc.args, st)

			if code != tc.wantCode {
				t.Fatalf("exit code = %d, quero %d (stderr=%q)", code, tc.wantCode, stderr)
			}
			if st.calls != tc.wantCalls {
				t.Fatalf("comando rodou %d vezes, quero %d", st.calls, tc.wantCalls)
			}
			if tc.wantArgs != nil && !reflect.DeepEqual(st.args, tc.wantArgs) {
				t.Fatalf("posicionais = %q, quero %q", st.args, tc.wantArgs)
			}
			if tc.wantPage != 0 && *st.page != tc.wantPage {
				t.Fatalf("--page = %d, quero %d", *st.page, tc.wantPage)
			}
			if tc.noStdout && stdout != "" {
				t.Fatalf("stdout = %q, quero vazio", stdout)
			}
			if tc.stdoutHas != "" && !strings.Contains(stdout, tc.stdoutHas) {
				t.Fatalf("stdout = %q, quero conter %q", stdout, tc.stdoutHas)
			}
			if tc.stderrHas != "" && !strings.Contains(stderr, tc.stderrHas) {
				t.Fatalf("stderr = %q, quero conter %q", stderr, tc.stderrHas)
			}
			for _, bad := range tc.stdoutNot {
				if strings.Contains(stdout, bad) {
					t.Fatalf("stdout contém %q sem sanitizar: %q", bad, stdout)
				}
			}
			for _, bad := range tc.stderrNot {
				if strings.Contains(stderr, bad) {
					t.Fatalf("stderr contém %q sem sanitizar: %q", bad, stderr)
				}
			}
		})
	}
}

// wrapped embrulha o sentinela com %w, como os erros reais chegam do core. Serve para
// provar que o catálogo acha o sentinela mesmo com contexto na frente.
func wrapped(err error) error {
	return &wrapErr{err: err}
}

type wrapErr struct{ err error }

func (w *wrapErr) Error() string { return "contexto: " + w.err.Error() }
func (w *wrapErr) Unwrap() error { return w.err }

// TestErrorJSON prova o caminho --json: o erro vira um objeto com code, message e hint,
// vai para stderr e deixa o stdout vazio. Sem isto o JSON poderia sair do stream errado.
func TestErrorJSON(t *testing.T) {
	st := &fakeState{ret: domain.ErrDiskChanged}
	code, stdout, stderr := runCase([]string{"fake", "--json"}, st)

	if code != 1 {
		t.Fatalf("exit code = %d, quero 1", code)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, quero vazio: erro não vai para stdout", stdout)
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Hint    string `json:"hint"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(stderr), &body); err != nil {
		t.Fatalf("stderr não é JSON válido: %v (stderr=%q)", err, stderr)
	}
	if body.Error.Code != "disk_changed" {
		t.Fatalf("code = %q, quero disk_changed", body.Error.Code)
	}
	if body.Error.Message == "" || body.Error.Hint == "" {
		t.Fatalf("message ou hint vazio: %+v", body.Error)
	}
}

// TestErrorJSONSanitizes prova que o JSON de erro também limpa C1 e bidi. O encoder só
// escapa C0; sem a sanitização explícita, C1 e bidi passariam cru para o terminal.
func TestErrorJSONSanitizes(t *testing.T) {
	st := &fakeState{ret: domain.UserError{Code: "x", Cause: "causa\xc2\x9b", Next: "passo\xe2\x80\xae", Exit: domain.ExitFail}}
	_, _, stderr := runCase([]string{"fake", "--json"}, st)
	if strings.Contains(stderr, "\xc2\x9b") || strings.Contains(stderr, "\xe2\x80\xae") {
		t.Fatalf("JSON de erro carrega C1 ou bidi: %q", stderr)
	}
}

// TestSuccessJSONFlag prova que --json é aceito em todo subcomando, mesmo sem erro.
func TestSuccessJSONFlag(t *testing.T) {
	st := &fakeState{}
	code, _, _ := runCase([]string{"fake", "--json"}, st)
	if code != 0 || st.calls != 1 {
		t.Fatalf("code=%d calls=%d, quero 0 e 1", code, st.calls)
	}
}

// TestRegistryRejectsWorkerName prova que o nome interno do worker não entra no
// registro. WHY: um comando com esse nome seria inalcançável, porque dispatch
// roteia o worker antes de consultar o registro.
func TestRegistryRejectsWorkerName(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatalf("newRegistry aceitou o nome do worker")
		}
	}()
	newRegistry(Command{Name: "__worker", Run: func(context.Context, Env, []string) error { return nil }})
}

// envFilhoWorker liga o corpo do filho de TestWorkerDiretoSemHandshake.
const envFilhoWorker = "OLP_DISPATCH_WORKER_FILHO"

// TestWorkerDiretoSemHandshake: "__worker" chamado sem os fds do pai sai com 2 e stdout vazio.
// WHY subprocesso: o caminho do worker embrulha os fds 3, 4 e 5 com os.NewFile. No processo do
// go test esses números já são do próprio runtime (o fd 4 era o kqueue do netpoller); quando o
// *os.File é fechado ou coletado, o fd do runtime fecha junto, e minutos depois outro teste
// morria com "fatal error: signal_recv: inconsistent state" / "kevent on fd 4 failed with 9".
// Rodando num filho que sai logo depois, o estrago fica contido no filho.
func TestWorkerDiretoSemHandshake(t *testing.T) {
	if os.Getenv(envFilhoWorker) == "1" {
		var stdout, stderr bytes.Buffer
		code := dispatch(context.Background(), fakeRegistry(&fakeState{}), []string{"__worker"}, &stdout, &stderr)
		if stdout.Len() != 0 {
			os.Exit(90) // stdout não vazio: código distinto para o pai reprovar
		}
		os.Exit(code)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestWorkerDiretoSemHandshake$", "-test.count=1")
	cmd.Env = append(os.Environ(), envFilhoWorker+"=1")
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 2 {
		t.Fatalf("exit do filho = %d, quero 2 (saída=%q)", code, out)
	}
}

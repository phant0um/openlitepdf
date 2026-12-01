package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"runtime/debug"
	"strings"
	"testing"

	"openlitepdf/internal/cache"
)

// deps100 monta um doctor com tudo funcionando: cache ausente (ok), WASM sobe, sandbox presente.
// Cada teste troca só o campo que quer quebrar, então o caso negativo fica explícito.
func deps100() doctorDeps {
	return doctorDeps{
		cacheDir:   func() (string, error) { return "/fake/Caches/OpenLitePDF/wazero", nil },
		inspect:    func(dir string) cache.Status { return cache.Status{Path: dir} },
		backupRoot: func() (string, error) { return "/fake/Application Support/OpenLitePDF", nil },
		sandbox:    func() (string, error) { return "/usr/bin/sandbox-exec", nil },
		motor:      func(context.Context, string, func(error)) error { return nil },
		buildInfo: func() (*debug.BuildInfo, bool) {
			// Versões de propósito diferentes das reais: um mutante que grave a versão em string
			// fixa não acerta estes valores.
			return &debug.BuildInfo{Deps: []*debug.Module{
				{Path: pathGoPdfium, Version: "v7.7.7"},
				{Path: pathPdfcpu, Version: "v6.6.6"},
			}}, true
		},
	}
}

// rodarDoctor despacha o doctor com as dependências dadas, sem processo filho.
func rodarDoctor(t *testing.T, d doctorDeps, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := dispatch(context.Background(), newRegistry(doctorCommand(d)), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// TestDoctorTudoOK prova o caminho feliz: exit 0 e o JSON com todos os campos do AC7.1.
// Negativo plantado: um mutante que sai 1 sempre, ou que deixa de ler o BuildInfo, reprova aqui.
func TestDoctorTudoOK(t *testing.T) {
	code, stdout, stderr := rodarDoctor(t, deps100(), "doctor", "--json")
	if code != 0 {
		t.Fatalf("exit = %d, quero 0 (stderr=%q)", code, stderr)
	}
	var rep doctorJSON
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("JSON inválido: %v (%q)", err, stdout)
	}
	if rep.App != version {
		t.Errorf("app = %q, quero %q", rep.App, version)
	}
	if rep.GoPdfium != "v7.7.7" || rep.Pdfcpu != "v6.6.6" {
		t.Errorf("versões = %q e %q, quero v7.7.7 e v6.6.6 (lidas do BuildInfo)", rep.GoPdfium, rep.Pdfcpu)
	}
	if !rep.WasmLoaded || !rep.Cache.OK || rep.Cache.Exists {
		t.Errorf("wasm=%v cache=%+v, quero wasm true e cache ok sem existir", rep.WasmLoaded, rep.Cache)
	}
	if !rep.SandboxExec.Present || rep.SandboxExec.Path != "/usr/bin/sandbox-exec" {
		t.Errorf("sandbox = %+v, quero presente em /usr/bin/sandbox-exec", rep.SandboxExec)
	}
	if rep.Limits.MaxFileBytes != 500<<20 || rep.Limits.MaxPages != 10000 || rep.Limits.PageTimeoutSeconds != 5 {
		t.Errorf("limites = %+v, valores da spec não batem", rep.Limits)
	}
	for _, chave := range []string{`"go_pdfium"`, `"pdfcpu"`, `"wasm_loaded"`, `"cache"`, `"backup"`, `"limits"`, `"sandbox_exec"`, `"present"`} {
		if !strings.Contains(stdout, chave) {
			t.Errorf("JSON sem a chave %s: %q", chave, stdout)
		}
	}
}

// TestDoctorCache0755 prova o AC7.2: cache 0755 dá exit 1, e o stderr aponta a camada config e
// o chmod 700. O JSON também sai, com ok false. Negativo plantado: um mutante que aceita 0755
// (ver a integração) ou que sai 0 sempre reprova aqui.
func TestDoctorCache0755(t *testing.T) {
	d := deps100()
	d.inspect = func(dir string) cache.Status {
		return cache.Status{Path: dir, Exists: true, Perm: 0o755, Owner: uint32(os.Getuid()),
			Problem: dir + ": permissão 0755, esperada 0700"}
	}
	code, stdout, stderr := rodarDoctor(t, d, "doctor", "--json")
	if code != 1 {
		t.Fatalf("exit = %d, quero 1 (stderr=%q)", code, stderr)
	}
	for _, want := range []string{"camada config", "chmod 700"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr sem %q: %q", want, stderr)
		}
	}
	if !strings.Contains(stdout, `"ok":false`) || !strings.Contains(stdout, `"perm":"0755"`) {
		t.Errorf("stdout não reporta o cache inseguro: %q", stdout)
	}
}

// TestDoctorCacheDonoAlheio prova que dono alheio dá exit 1 e manda apagar a pasta, porque chmod
// não troca o dono. Negativo plantado: um mutante que ignora o dono faz o exit ficar 0.
func TestDoctorCacheDonoAlheio(t *testing.T) {
	d := deps100()
	alheio := uint32(os.Getuid()) + 1
	d.inspect = func(dir string) cache.Status {
		return cache.Status{Path: dir, Exists: true, Perm: 0o700, Owner: alheio,
			Problem: dir + ": dono uid 501, esperado uid 502"}
	}
	code, _, stderr := rodarDoctor(t, d, "doctor")
	if code != 1 {
		t.Fatalf("exit = %d, quero 1 (stderr=%q)", code, stderr)
	}
	if !strings.Contains(stderr, "rm -rf") {
		t.Errorf("stderr sem rm -rf para dono alheio: %q", stderr)
	}
}

// TestDoctorSandboxAusente prova a decisão do ADR 0006: sandbox-exec ausente dá exit 3 e
// present false. Negativo plantado: um mutante que trata o sandbox como exit 1 reprova aqui.
func TestDoctorSandboxAusente(t *testing.T) {
	d := deps100()
	d.sandbox = func() (string, error) {
		return "/usr/bin/sandbox-exec", errors.New("ausente")
	}
	code, stdout, stderr := rodarDoctor(t, d, "doctor", "--json")
	if code != 3 {
		t.Fatalf("exit = %d, quero 3 (stderr=%q)", code, stderr)
	}
	if !strings.Contains(stdout, `"present":false`) {
		t.Errorf("stdout sem present:false: %q", stdout)
	}
}

// TestDoctorMotorFalha prova que WASM que não sobe dá wasm_loaded false e exit 1, sem pânico.
func TestDoctorMotorFalha(t *testing.T) {
	d := deps100()
	d.motor = func(context.Context, string, func(error)) error { return errors.New("wasm quebrado") }
	code, stdout, stderr := rodarDoctor(t, d, "doctor", "--json")
	if code != 1 {
		t.Fatalf("exit = %d, quero 1 (stderr=%q)", code, stderr)
	}
	if !strings.Contains(stdout, `"wasm_loaded":false`) {
		t.Errorf("stdout sem wasm_loaded:false: %q", stdout)
	}
}

// TestDoctorVersaoSemBuildInfo prova o fallback do go test: sem BuildInfo, a versão sai como
// "desconhecida" e não vazia nem chutada. Também cobre dependência que não está no BuildInfo.
func TestDoctorVersaoSemBuildInfo(t *testing.T) {
	if got := versaoDe(nil, false, pathGoPdfium); got != versaoDesconhecida {
		t.Errorf("sem BuildInfo = %q, quero %q", got, versaoDesconhecida)
	}
	bi := &debug.BuildInfo{Deps: []*debug.Module{{Path: pathPdfcpu, Version: "v1.0.0"}}}
	if got := versaoDe(bi, true, pathGoPdfium); got != versaoDesconhecida {
		t.Errorf("dep ausente = %q, quero %q", got, versaoDesconhecida)
	}
}

// TestDoctorTextoSanitizado prova o AC7.4 no doctor: o caminho do cache com ESC não chega cru
// ao terminal sem --json. Negativo plantado: trocar WriteOut por fmt.Fprint reprova aqui.
func TestDoctorTextoSanitizado(t *testing.T) {
	d := deps100()
	d.cacheDir = func() (string, error) { return "/fake/\x1b[2Jcache/wazero", nil }
	code, stdout, stderr := rodarDoctor(t, d, "doctor")
	if code != 0 {
		t.Fatalf("exit = %d (stderr=%q)", code, stderr)
	}
	if strings.Contains(stdout, "\x1b") {
		t.Fatalf("stdout tem ESC sem sanitizar: %q", stdout)
	}
}

// TestDoctorRecusaPosicional prova o uso: doctor com argumento sai 2 sem relatório.
func TestDoctorRecusaPosicional(t *testing.T) {
	code, stdout, _ := rodarDoctor(t, deps100(), "doctor", "extra")
	if code != 2 || stdout != "" {
		t.Fatalf("exit=%d stdout=%q, quero 2 e vazio", code, stdout)
	}
}

// TestDoctorRecuperacaoAvisa prova o AC7.3 no relatório: o motor avisa que recompilou, e o doctor
// reporta recovered true com exit 0. Negativo plantado: sem o aviso (o caso do motor normal em
// TestDoctorTudoOK) recovered fica false; um doctor que ignora o aviso reprova aqui.
func TestDoctorRecuperacaoAvisa(t *testing.T) {
	d := deps100()
	d.motor = func(_ context.Context, _ string, onRecover func(error)) error {
		onRecover(errors.New("checksum"))
		return nil
	}
	code, stdout, stderr := rodarDoctor(t, d, "doctor", "--json")
	if code != 0 {
		t.Fatalf("exit = %d, quero 0 (stderr=%q)", code, stderr)
	}
	if !strings.Contains(stdout, `"recovered":true`) || !strings.Contains(stdout, "checksum inválido; cache apagado e recompilado") {
		t.Errorf("stdout sem o aviso de recuperação: %q", stdout)
	}
}

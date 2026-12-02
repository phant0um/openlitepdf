//go:build integration

package sandbox

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// sondaSinal roda dentro do sandbox quando OLP_SONDA_SINAL=1: tenta sinalizar o pai com SIGCONT (inofensivo se passar; sinal 0 não passa pela regra).
// Sair 97 é breach (o sinal chegou ao pai); sair 0 é negado. WHY código de saída: o processo
// sandboxed não tem como reportar pelo stdout sem outras permissões, e o pai lê só o exit.
func sondaSinal() {
	if os.Getenv("OLP_SONDA_SINAL") != "1" {
		return
	}
	if err := syscall.Kill(os.Getppid(), syscall.SIGCONT); err == nil {
		os.Exit(97)
	}
	os.Exit(0)
}

func init() { sondaSinal() }

// regraSinal é o trecho do perfil que o negativo plantado remove. Fica igual ao de profile.go.
const regraSinal = "(deny signal)\n(allow signal (target self))\n"

// rodaSonda executa o próprio binário de teste sob o perfil dado e devolve o exit code.
// WHY o próprio binário: é o único executável que o perfil deixa rodar (SELF). O ambiente é o
// mínimo que o worker de produção herda (PATH, HOME, TMPDIR, PWD e a variável do CoreFoundation).
func rodaSonda(t *testing.T, perfil string) int {
	t.Helper()
	bin, err := Available()
	if err != nil {
		t.Skipf("sandbox-exec indisponível: %v", err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(exe)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-D", "SELF="+real, "-p", perfil, real, "-test.run=^$")
	cmd.Env = []string{"OLP_SONDA_SINAL=1", "PATH=/usr/bin:/bin", "HOME=" + os.Getenv("HOME"),
		"TMPDIR=" + os.TempDir(), "PWD=" + os.Getenv("PWD"), "__CF_USER_TEXT_ENCODING=" + os.Getenv("__CF_USER_TEXT_ENCODING")}
	err = cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	if err != nil {
		t.Fatalf("rodar sonda: %v", err)
	}
	return 0
}

// TestSandbox_SinalAoPaiNegado: com o perfil de produção o worker não consegue sinalizar o pai.
// Exit 0 = kill negado (EPERM). O exit 97 seria breach.
func TestSandbox_SinalAoPaiNegado(t *testing.T) {
	// WHY exigir 0 e não só "diferente de 97": uma sonda morta pelo sandbox antes do kill
	// também não daria 97, e o teste ficaria verde sem a sonda ter tentado nada.
	if code := rodaSonda(t, Profile()); code != 0 {
		t.Fatalf("sonda saiu %d; quero 0 (kill negado). 97 = breach", code)
	}
}

// Negativo plantado: o mesmo perfil sem as regras de sinal tem de dar breach.
// Se este teste não der 97, a sonda não mede nada e o teste acima é verde de graça.
func TestSandbox_SinalAoPaiNegativoPlantado(t *testing.T) {
	semRegra := strings.Replace(Profile(), regraSinal, "", 1)
	if semRegra == Profile() {
		t.Fatal("a regra de sinal não está no perfil; o negativo não se aplica")
	}
	if code := rodaSonda(t, semRegra); code != 97 {
		t.Fatalf("sem a regra o sinal devia chegar ao pai (exit 97), veio %d", code)
	}
}

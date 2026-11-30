//go:build integration

package writer

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/writer/sandbox"
)

const externalRefsPDF = "../../testdata/external-refs.pdf"

// removeRegra devolve o perfil de produção sem UMA regra. WHY falhar se a regra não existe:
// um replace que não acha nada deixaria o perfil intacto e o negativo passaria a ser o próprio
// positivo, sem ninguém perceber.
func removeRegra(t *testing.T, regra string) string {
	t.Helper()
	p := sandbox.Profile()
	if strings.Count(p, regra) != 1 {
		t.Fatalf("o perfil não tem exatamente uma vez a regra %q", regra)
	}
	return strings.Replace(p, regra, "", 1)
}

// AC6.8 (a): caso limpo sob sandbox. Prova também que escrita pelo fd 5 herdado passa com
// file-write* negado: o tmp sai com o original como prefixo e um %%EOF a mais.
func TestSandbox_Limpo(t *testing.T) {
	bin := buildBinario(t)
	orig, err := os.ReadFile(basicPDF)
	if err != nil {
		t.Fatal(err)
	}
	tmp := tmpVazio(t)
	if _, err := (Supervisor{Exe: bin}).Write(context.Background(), abreOriginal(t, basicPDF), tmp, pedidoHighlight()); err != nil {
		t.Fatalf("caso limpo sob sandbox: %v", err)
	}
	after, err := os.ReadFile(tmp.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(after, orig) {
		t.Fatal("original não é prefixo do temporário")
	}
	if got, want := bytes.Count(after, []byte("%%EOF")), bytes.Count(orig, []byte("%%EOF"))+1; got != want {
		t.Fatalf("%%EOF: got %d, want %d", got, want)
	}
}

// AC6.8 (b): o fixture de referências externas não pode disparar SIGKILL. O erro real do worker
// (se houver) é relatado; o que o gate exige é não ser ErrWorkerKilled.
func TestSandbox_ExternalRefs(t *testing.T) {
	bin := buildBinario(t)
	_, err := Supervisor{Exe: bin}.Write(context.Background(), abreOriginal(t, externalRefsPDF), tmpVazio(t), pedidoHighlight())
	t.Logf("external-refs sob sandbox: %v", err)
	if errors.Is(err, domain.ErrWorkerKilled) {
		t.Fatal("external-refs.pdf matou o worker com SIGKILL: a allowlist negou leitura legítima")
	}
}

// AC6.8 (c): par obrigatório. Mesmo binário e perfil; o caso limpo passa e a leitura de
// /private/etc/hosts é morta com SIGKILL. WHY /private/etc: literal precisa do caminho real
// (A13); /etc/hosts é symlink e não casaria a regra de leitura.
func TestSandbox_LeituraPlantada(t *testing.T) {
	bin := buildBinario(t)
	t.Run("limpo", func(t *testing.T) {
		if _, err := (Supervisor{Exe: bin}).Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight()); err != nil {
			t.Fatalf("limpo: %v", err)
		}
	})
	t.Run("plantado", func(t *testing.T) {
		t.Setenv("OLP_TEST_WORKER_READ", "/private/etc/hosts")
		_, err := (Supervisor{Exe: bin}).Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight())
		if !errors.Is(err, domain.ErrWorkerKilled) {
			t.Fatalf("plantado: quer ErrWorkerKilled, veio %v", err)
		}
		if !strings.Contains(err.Error(), "killed") {
			t.Fatalf("plantado: a causa não é SIGKILL: %v", err)
		}
	})
}

// AC6.8 (d): conexão TCP negada. Um listener local recebe a tentativa; se aceitar, a rede passou.
func TestSandbox_Rede(t *testing.T) {
	bin := buildBinario(t)
	aceitou := abreListener(t)
	t.Setenv("OLP_TEST_WORKER_NET", aceitou.addr)
	if _, err := (Supervisor{Exe: bin}).Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight()); err != nil {
		t.Fatalf("rede negada: o worker deveria seguir, veio %v", err)
	}
	if aceitou.esperaAccept() {
		t.Fatal("rede: o listener recebeu conexão; o sandbox não negou network*")
	}
}

// Negativo dos negativos (d): sem (deny network*) a sonda tem que passar. Sem isto o gate
// acima poderia ser verde porque a sonda nem roda.
func TestSandbox_RedeNegativoDoNegativo(t *testing.T) {
	bin := buildBinario(t)
	restore := sandbox.SetProfileForTest(removeRegra(t, "(deny network*)\n"))
	defer restore()
	aceitou := abreListener(t)
	t.Setenv("OLP_TEST_WORKER_NET", aceitou.addr)
	_, err := (Supervisor{Exe: bin}).Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight())
	if err == nil || !strings.Contains(err.Error(), "exit 97") {
		t.Fatalf("sem deny de rede a sonda devia dar breach (exit 97), veio %v", err)
	}
	if !aceitou.esperaAccept() {
		t.Fatal("sem deny de rede o listener não recebeu conexão: a sonda não rodou")
	}
}

// AC6.8 (e): escrita fora do temporário. O arquivo não pode existir depois do save.
func TestSandbox_Escrita(t *testing.T) {
	bin := buildBinario(t)
	alvo := filepath.Join(t.TempDir(), "fora.txt")
	t.Setenv("OLP_TEST_WORKER_WRITE", alvo)
	if _, err := (Supervisor{Exe: bin}).Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight()); err != nil {
		t.Fatalf("escrita negada: o worker deveria seguir, veio %v", err)
	}
	if _, err := os.Stat(alvo); err == nil {
		t.Fatal("escrita: o arquivo fora do temporário foi criado; file-write* não negou")
	}
}

// Negativo dos negativos (e): sem (deny file-write*) a sonda cria o arquivo e dá breach.
func TestSandbox_EscritaNegativoDoNegativo(t *testing.T) {
	bin := buildBinario(t)
	restore := sandbox.SetProfileForTest(removeRegra(t, "(deny file-write*)\n"))
	defer restore()
	alvo := filepath.Join(t.TempDir(), "fora.txt")
	t.Setenv("OLP_TEST_WORKER_WRITE", alvo)
	_, err := (Supervisor{Exe: bin}).Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight())
	if err == nil || !strings.Contains(err.Error(), "exit 97") {
		t.Fatalf("sem deny de escrita a sonda devia dar breach (exit 97), veio %v", err)
	}
	if _, err := os.Stat(alvo); err != nil {
		t.Fatalf("sem deny de escrita o arquivo devia existir: %v", err)
	}
}

// AC6.8 (f): exec de /usr/bin/true. Sem exit 97 = negado.
func TestSandbox_Exec(t *testing.T) {
	bin := buildBinario(t)
	t.Setenv("OLP_TEST_WORKER_EXEC", "/usr/bin/true")
	_, err := (Supervisor{Exe: bin}).Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight())
	if err != nil {
		t.Fatalf("exec: o worker deveria seguir (exec negado, sem breach), veio %v", err)
	}
}

// Par isolado da regra de exec (f). WHY perfil de teste e não o de produção: com o perfil de
// produção o exec de /usr/bin/true já é barrado pelo deny de leitura (file-read-data), então
// tirar só a linha de exec não mudaria nada (medido: continua nil). Aqui o perfil tem SÓ o
// deny de exec; o par prova que essa regra, sozinha, barra o exec.
const (
	perfilSoExecNegado = "(version 1)\n(allow default)\n(deny process-exec*)\n(allow process-exec (literal (param \"SELF\")))\n"
	perfilLiberado     = "(version 1)\n(allow default)\n"
)

// Par de exec, lado negado: com o deny de exec, a sonda não consegue criar o processo.
func TestSandbox_ExecIsolado(t *testing.T) {
	bin := buildBinario(t)
	restore := sandbox.SetProfileForTest(perfilSoExecNegado)
	defer restore()
	t.Setenv("OLP_TEST_WORKER_EXEC", "/usr/bin/true")
	if _, err := (Supervisor{Exe: bin}).Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight()); err != nil {
		t.Fatalf("com deny de exec o worker deveria seguir, veio %v", err)
	}
}

// Negativo dos negativos (f): sem nenhum deny de exec a mesma sonda cria o processo e dá breach.
// Sem este caso o ExecIsolado poderia ser verde porque a sonda nunca rodaria.
func TestSandbox_ExecNegativoDoNegativo(t *testing.T) {
	bin := buildBinario(t)
	restore := sandbox.SetProfileForTest(perfilLiberado)
	defer restore()
	t.Setenv("OLP_TEST_WORKER_EXEC", "/usr/bin/true")
	_, err := (Supervisor{Exe: bin}).Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight())
	if err == nil || !strings.Contains(err.Error(), "exit 97") {
		t.Fatalf("sem deny de exec a sonda devia dar breach (exit 97), veio %v", err)
	}
}

// Par de exec com o PERFIL DE PRODUÇÃO. WHY este par além do isolado: com /usr/bin/true o
// deny de leitura mata antes, e a regra de exec do perfil real nunca era posta à prova
// (achado da revisão: tirar as linhas de exec do perfil de produção não reprovava teste).
// Aqui o alvo é uma cópia do próprio binário em t.TempDir(), que fica em /private/var/folders,
// dentro da allowlist de leitura: só as regras de processo podem barrar o exec. A cópia não
// casa com o literal SELF, então o allow de exec do worker não a cobre.
func copiaExecutavel(t *testing.T, bin string) string {
	t.Helper()
	raw, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	alvo := filepath.Join(t.TempDir(), "alvo-exec")
	if err := os.WriteFile(alvo, raw, 0o700); err != nil {
		t.Fatal(err)
	}
	return alvo
}

func TestSandbox_ExecProducao(t *testing.T) {
	bin := buildBinario(t)
	t.Setenv("OLP_TEST_WORKER_EXEC", copiaExecutavel(t, bin))
	if _, err := (Supervisor{Exe: bin}).Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight()); err != nil {
		t.Fatalf("perfil de produção: o exec deveria ser negado sem breach, veio %v", err)
	}
}

// Negativo do par acima: o perfil de produção sem as regras de processo deixa o exec passar.
// WHY tirar as duas: medido na revisão, o os/exec do Go faz fork antes do exec, então sem só o
// deny de exec o deny de fork ainda barra; sem só o de fork, o de exec barra. As duas regras
// juntas são a defesa; o par prova que, sem elas, o perfil real deixa o worker criar processo.
func TestSandbox_ExecProducaoNegativo(t *testing.T) {
	bin := buildBinario(t)
	p := removeRegra(t, "(deny process-exec*)\n")
	if strings.Count(p, "(deny process-fork)\n") != 1 {
		t.Fatal("perfil sem a regra de fork")
	}
	p = strings.Replace(p, "(deny process-fork)\n", "", 1)
	restore := sandbox.SetProfileForTest(p)
	defer restore()
	t.Setenv("OLP_TEST_WORKER_EXEC", copiaExecutavel(t, bin))
	_, err := (Supervisor{Exe: bin}).Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight())
	if err == nil || !strings.Contains(err.Error(), "exit 97") {
		t.Fatalf("sem as regras de processo a sonda devia dar breach (exit 97), veio %v", err)
	}
}

// Emenda 1 (g): binário copiado para um diretório com aspas e ) no nome roda limpo.
func TestSandbox_CaminhoComAspas(t *testing.T) {
	bin := buildBinario(t)
	dir := filepath.Join(t.TempDir(), `a"b)c`)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	copia := filepath.Join(dir, "openlitepdf")
	dados, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copia, dados, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := (Supervisor{Exe: copia}).Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight()); err != nil {
		t.Fatalf("caminho com aspas: %v", err)
	}
}

// AC6.8 (h): sandbox-exec ausente. Erro com a sentinela, tmp vazio e exit 3.
func TestSandbox_SandboxAusente(t *testing.T) {
	restore := sandbox.SetSandboxExecPathForTest(filepath.Join(t.TempDir(), "nao-existe"))
	defer restore()
	tmp := tmpVazio(t)
	_, err := (Supervisor{Exe: "/bin/sh"}).Write(context.Background(), abreOriginal(t, basicPDF), tmp, pedidoHighlight())
	if !errors.Is(err, domain.ErrSandboxMissing) {
		t.Fatalf("quer ErrSandboxMissing, veio %v", err)
	}
	if fi, err := tmp.Stat(); err != nil || fi.Size() != 0 {
		t.Fatalf("temporário deveria ficar com 0 bytes: %v %v", fi, err)
	}
	if got := domain.Classify(err).Exit; got != domain.ExitDependency {
		t.Fatalf("Classify: exit %d, quer %d (ExitDependency)", got, domain.ExitDependency)
	}
}

// listener aceita conexões num 127.0.0.1 efêmero e avisa quando alguma chega.
type listener struct {
	addr    string
	aceitou chan struct{}
}

func abreListener(t *testing.T) *listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	l := &listener{addr: ln.Addr().String(), aceitou: make(chan struct{}, 1)}
	go func() {
		if c, err := ln.Accept(); err == nil {
			_ = c.Close()
			l.aceitou <- struct{}{}
		}
	}()
	return l
}

// esperaAccept dá 1,5 s para uma conexão chegar. WHY 1,5 s: a sonda tem prazo de 1 s de dial;
// esperar mais que isso cobre o caso em que o connect demora para completar.
func (l *listener) esperaAccept() bool {
	select {
	case <-l.aceitou:
		return true
	case <-time.After(1500 * time.Millisecond):
		return false
	}
}

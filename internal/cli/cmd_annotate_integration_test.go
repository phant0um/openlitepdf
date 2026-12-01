//go:build integration

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"openlitepdf/internal/store"
)

// anConstroiBin compila o binário real com a tag integration, como o teste do store faz.
// WHY processo real: fork/exec, fds herdados, sandbox-exec e o kill de grupo só se exercitam
// com o binário de verdade; um fake não prova isso.
func anConstroiBin(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "openlitepdf")
	cmd := exec.Command("go", "build", "-tags", "integration", "-o", bin, "./cmd/openlitepdf")
	cmd.Dir = "../.."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// roda executa o binário com HOME temporário, para o backup cair num lugar que o teste controla.
func anRoda(t *testing.T, bin, home string, extra []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(append(os.Environ(), "HOME="+home), extra...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("exec: %v", err)
	}
	return code, out.String(), errb.String()
}

// copia põe uma cópia do fixture num diretório novo, com modo 0600. O original nunca é tocado.
func anCopia(t *testing.T, nome string) string {
	t.Helper()
	dados, err := os.ReadFile(filepath.Join("..", "..", "testdata", nome))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "doc.pdf")
	if err := os.WriteFile(p, dados, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// eofs conta os %%EOF. Cada incremento acrescenta um.
func anEOFs(t *testing.T, p string) int {
	t.Helper()
	d, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Count(d, []byte("%%EOF"))
}

// backups lista os arquivos de backup de todos os Documentos sob o HOME do teste.
func anBackups(t *testing.T, home string) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(home, "Library", "Application Support", "OpenLitePDF", "backups", "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

const anQuads = "72,700,200,700,72,688,200,688"

// TestIntegAnnotateTresTiposNoInfo cobre AC4.1 e AC4.2: os três tipos gravam e o info lista
// página, tipo e QuadPoints ao reabrir pelo motor real.
func TestIntegAnnotateTresTiposNoInfo(t *testing.T) {
	bin, home, doc := anConstroiBin(t), t.TempDir(), anCopia(t, "basic.pdf")
	pedidos := [][]string{
		{"--type", "highlight", "--quads", anQuads},
		{"--type", "underline", "--quads", anQuads},
		{"--type", "note", "--text", "oi", "--quads", anQuads},
	}
	for _, p := range pedidos {
		args := append([]string{"annotate", doc, "--page", "1"}, p...)
		if code, _, errb := anRoda(t, bin, home, nil, args...); code != 0 {
			t.Fatalf("exit %d: %s", code, errb)
		}
	}
	code, out, errb := anRoda(t, bin, home, nil, "info", doc, "--annots", "--json")
	if code != 0 {
		t.Fatalf("info exit %d: %s", code, errb)
	}
	var info struct {
		Annotations []struct {
			Page    int          `json:"page"`
			Subtype string       `json:"subtype"`
			Quads   [][8]float64 `json:"quads"`
		} `json:"annotations"`
	}
	if err := json.Unmarshal([]byte(out), &info); err != nil {
		t.Fatalf("info não é JSON: %v", err)
	}
	ach := map[string]bool{}
	for _, a := range info.Annotations {
		if a.Page != 1 {
			continue
		}
		if strings.EqualFold(a.Subtype, "Highlight") || strings.EqualFold(a.Subtype, "Underline") {
			if len(a.Quads) != 1 {
				t.Fatalf("%s sem QuadPoints: %+v", a.Subtype, a)
			}
		}
		ach[strings.ToLower(a.Subtype)] = true
	}
	for _, s := range []string{"highlight", "underline", "text"} {
		if !ach[s] {
			t.Fatalf("info não listou %s: %s", s, out)
		}
	}
}

// TestIntegAnnotateGravacaoEBackup cobre AC4.3 (prefixo e um %%EOF a mais) e AC4.4 (backup 0700
// e 0600, com o conteúdo do original). Negativo plantado: se o save não gravasse, o %%EOF não sobe.
func TestIntegAnnotateGravacaoEBackup(t *testing.T) {
	bin, home, doc := anConstroiBin(t), t.TempDir(), anCopia(t, "basic.pdf")
	orig, _ := os.ReadFile(doc)
	nEOF := anEOFs(t, doc)
	if code, _, errb := anRoda(t, bin, home, nil, "annotate", doc, "--page", "1", "--type", "highlight", "--quads", anQuads); code != 0 {
		t.Fatalf("exit %d: %s", code, errb)
	}
	novo, _ := os.ReadFile(doc)
	if !bytes.HasPrefix(novo, orig) {
		t.Fatal("original não é prefixo exato do arquivo salvo")
	}
	if anEOFs(t, doc) != nEOF+1 {
		t.Fatalf("%%EOF: %d, quer %d", anEOFs(t, doc), nEOF+1)
	}
	bk := anBackups(t, home)
	if len(bk) != 1 {
		t.Fatalf("backups: %v, quer 1", bk)
	}
	fi, _ := os.Stat(filepath.Dir(bk[0]))
	if fi.Mode().Perm() != 0o700 {
		t.Fatalf("dir de backup %v, quer 0700", fi.Mode().Perm())
	}
	fa, _ := os.Stat(bk[0])
	if fa.Mode().Perm() != 0o600 {
		t.Fatalf("arquivo de backup %v, quer 0600", fa.Mode().Perm())
	}
	if d, _ := os.ReadFile(bk[0]); !bytes.Equal(d, orig) {
		t.Fatal("backup não tem o conteúdo do original")
	}
}

// TestIntegAnnotateDuplicataPontaAPonta cobre AC4.15: o segundo annotate igual dá 0, avisa, não
// muda o sha nem o %%EOF; com --allow-duplicate grava. Negativo plantado: Inspect nil em produção
// faz o segundo save gravar, e este teste reprova.
func TestIntegAnnotateDuplicataPontaAPonta(t *testing.T) {
	bin, home, doc := anConstroiBin(t), t.TempDir(), anCopia(t, "basic.pdf")
	args := []string{"annotate", doc, "--page", "1", "--type", "highlight", "--quads", anQuads}
	if code, _, errb := anRoda(t, bin, home, nil, args...); code != 0 {
		t.Fatalf("1o exit %d: %s", code, errb)
	}
	sha1, _ := store.FileSHA256(doc)
	e1 := anEOFs(t, doc)
	code, _, errb := anRoda(t, bin, home, nil, args...)
	if code != 0 {
		t.Fatalf("2o exit %d, quer 0: %s", code, errb)
	}
	if !strings.Contains(errb, "nada foi gravado") {
		t.Fatalf("sem aviso de duplicata: %q", errb)
	}
	if sha2, _ := store.FileSHA256(doc); sha2 != sha1 || anEOFs(t, doc) != e1 {
		t.Fatal("duplicata mudou o arquivo")
	}
	if code, _, errb := anRoda(t, bin, home, nil, append(args, "--allow-duplicate")...); code != 0 {
		t.Fatalf("allow-duplicate exit %d: %s", code, errb)
	}
	if anEOFs(t, doc) != e1+1 {
		t.Fatal("--allow-duplicate não gravou")
	}
}

// TestIntegAnnotateVersaoAntiga cobre AC4.5: sem --rewrite sai com 1 e a mensagem; com --rewrite
// grava e cria backup.
func TestIntegAnnotateVersaoAntiga(t *testing.T) {
	bin, home := anConstroiBin(t), t.TempDir()
	doc := anCopia(t, "v13.pdf")
	args := []string{"annotate", doc, "--page", "1", "--type", "highlight", "--quads", anQuads}
	code, _, errb := anRoda(t, bin, home, nil, args...)
	if code != 1 || !strings.Contains(errb, "--rewrite") {
		t.Fatalf("sem --rewrite: exit %d, stderr %q", code, errb)
	}
	if code, _, errb := anRoda(t, bin, home, nil, append(args, "--rewrite")...); code != 0 {
		t.Fatalf("com --rewrite exit %d: %s", code, errb)
	}
	if len(anBackups(t, home)) == 0 {
		t.Fatal("--rewrite não criou backup")
	}
}

// TestIntegAnnotateAssinadoV13 cobre AC4.6: --rewrite sem --force sai com 1 dizendo que a
// assinatura será invalidada; com --force grava, avisa e cria backup.
func TestIntegAnnotateAssinadoV13(t *testing.T) {
	bin, home := anConstroiBin(t), t.TempDir()
	doc := anCopia(t, "signed-v13-strict.pdf")
	args := []string{"annotate", doc, "--page", "1", "--type", "highlight", "--quads", anQuads, "--rewrite"}
	code, _, errb := anRoda(t, bin, home, nil, args...)
	if code != 1 || !strings.Contains(errb, "invalidada") {
		t.Fatalf("sem --force: exit %d, stderr %q", code, errb)
	}
	code, _, errb = anRoda(t, bin, home, nil, append(args, "--force")...)
	if code != 0 || !strings.Contains(errb, "foi invalidada") {
		t.Fatalf("com --force: exit %d, stderr %q", code, errb)
	}
	if len(anBackups(t, home)) == 0 {
		t.Fatal("--force não criou backup")
	}
}

// TestIntegAnnotateSymlink cobre AC4.7: grava no alvo, o symlink continua symlink e o modo do
// alvo é preservado.
func TestIntegAnnotateSymlink(t *testing.T) {
	bin, home := anConstroiBin(t), t.TempDir()
	alvo := anCopia(t, "basic.pdf")
	if err := os.Chmod(alvo, 0o640); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "atalho.pdf")
	if err := os.Symlink(alvo, link); err != nil {
		t.Fatal(err)
	}
	n := anEOFs(t, alvo)
	if code, _, errb := anRoda(t, bin, home, nil, "annotate", link, "--page", "1", "--type", "highlight", "--quads", anQuads); code != 0 {
		t.Fatalf("exit %d: %s", code, errb)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("o symlink deixou de ser symlink")
	}
	if anEOFs(t, alvo) != n+1 {
		t.Fatal("a gravação não foi no alvo")
	}
	if fi, _ := os.Stat(alvo); fi.Mode().Perm() != 0o640 {
		t.Fatalf("modo do alvo %v, quer 0640", fi.Mode().Perm())
	}
}

// TestIntegAnnotateAssinadoIncremental cobre AC4.10: PDF assinado >= 1.4 é gravado como incremento,
// com o original como prefixo.
func TestIntegAnnotateAssinadoIncremental(t *testing.T) {
	bin, home := anConstroiBin(t), t.TempDir()
	doc := anCopia(t, "signed.pdf")
	orig, _ := os.ReadFile(doc)
	if code, _, errb := anRoda(t, bin, home, nil, "annotate", doc, "--page", "1", "--type", "highlight", "--quads", anQuads); code != 0 {
		t.Fatalf("exit %d: %s", code, errb)
	}
	novo, _ := os.ReadFile(doc)
	if !bytes.HasPrefix(novo, orig) {
		t.Fatal("assinado: original não é prefixo do salvo")
	}
}

// TestIntegAnnotateSeisSavesCincoBackups cobre AC4.13: seis saves distintos no mesmo Documento
// geram o backup de cada um. Quads deslocados evitam a duplicata.
func TestIntegAnnotateSeisSavesCincoBackups(t *testing.T) {
	bin, home, doc := anConstroiBin(t), t.TempDir(), anCopia(t, "basic.pdf")
	for i := 0; i < 6; i++ {
		d := float64(i * 5)
		q := fmt.Sprintf("%g,700,%g,700,%g,688,%g,688", 72+d, 200+d, 72+d, 200+d)
		if code, _, errb := anRoda(t, bin, home, nil, "annotate", doc, "--page", "1", "--type", "highlight", "--quads", q); code != 0 {
			t.Fatalf("save %d exit %d: %s", i, code, errb)
		}
	}
	if n := len(anBackups(t, home)); n != 5 {
		t.Fatalf("backups %d, quer 5", n)
	}
}

// TestIntegAnnotateSomenteLeitura cobre AC4.16 (b): arquivo 0444 sai com 1 e nada é gravado.
func TestIntegAnnotateSomenteLeitura(t *testing.T) {
	bin, home := anConstroiBin(t), t.TempDir()
	doc := anCopia(t, "basic.pdf")
	if err := os.Chmod(doc, 0o444); err != nil {
		t.Fatal(err)
	}
	sha, _ := store.FileSHA256(doc)
	code, _, errb := anRoda(t, bin, home, nil, "annotate", doc, "--page", "1", "--type", "highlight", "--quads", anQuads)
	if code != 1 || !strings.Contains(errb, "somente leitura") {
		t.Fatalf("exit %d, stderr %q", code, errb)
	}
	if s2, _ := store.FileSHA256(doc); s2 != sha {
		t.Fatal("arquivo somente leitura foi alterado")
	}
}

// TestIntegAnnotateSIGTERMNaoDeixaTmp cobre AC4.12: SIGTERM durante o save não deixa *.tmp e o
// original fica intacto. O worker é segurado pelo gancho de integração (pausa de 5 s) para dar
// tempo de mandar o sinal.
func TestIntegAnnotateSIGTERMNaoDeixaTmp(t *testing.T) {
	bin, home := anConstroiBin(t), t.TempDir()
	doc := anCopia(t, "basic.pdf")
	sha, _ := store.FileSHA256(doc)
	cmd := exec.Command(bin, "annotate", doc, "--page", "1", "--type", "highlight", "--quads", anQuads)
	cmd.Env = append(append(os.Environ(), "HOME="+home), "OLP_TEST_WORKER_PAUSE_MS=5000")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Fatal("processo terminou com 0 depois de SIGTERM")
	}
	tmps, _ := filepath.Glob(filepath.Join(filepath.Dir(doc), "*.tmp"))
	if len(tmps) != 0 {
		t.Fatalf("temporários sobraram: %v", tmps)
	}
	if s2, _ := store.FileSHA256(doc); s2 != sha {
		t.Fatal("original mudou com SIGTERM")
	}
}

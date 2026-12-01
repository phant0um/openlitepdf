//go:build integration

package cli

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"openlitepdf/internal/cache"
	"openlitepdf/internal/engine/pdfium"
)

// infoAlheia reporta outro dono em Sys() e deixa o resto do FileInfo real. Assim o doctor lê um
// arquivo de verdade com o dono trocado, sem chown (que exige root).
type infoAlheia struct {
	fs.FileInfo
	uid uint32
}

func (i infoAlheia) Sys() any { return &syscall.Stat_t{Uid: i.uid} }

// homeTemp aponta HOME para uma pasta descartável. O cache e o backup saem de dentro dela, então
// o teste não toca a pasta real do usuário.
func homeTemp(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

// versaoNoGoMod lê a versão de um módulo direto do go.mod, com parse de linha. WHY sem
// golang.org/x/mod: não adiciono dependência só para ler uma linha require.
func versaoNoGoMod(t *testing.T, modulo string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for _, linha := range strings.Split(string(data), "\n") {
		campos := strings.Fields(linha)
		if len(campos) >= 2 && campos[0] == modulo {
			return campos[1]
		}
	}
	t.Fatalf("%s não está no go.mod", modulo)
	return ""
}

// TestDoctorVersoesIguaisAoGoMod roda o binário construído (go build, como o store faz) e exige
// que go-pdfium e pdfcpu batam com o go.mod. Negativo plantado: um BuildInfo sem Deps dá
// "desconhecida" e reprova aqui; um go-pdfium que não bate com o go.mod também reprova.
func TestDoctorVersoesIguaisAoGoMod(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "openlitepdf")
	build := exec.Command("go", "build", "-tags", "integration", "-o", bin, "./cmd/openlitepdf")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	homeTemp(t)
	out, err := exec.Command(bin, "doctor", "--json").Output()
	if err != nil {
		t.Fatalf("doctor no binário construído falhou: %v (stdout=%q)", err, out)
	}
	var rep doctorJSON
	if err := json.Unmarshal(out, &rep); err != nil {
		t.Fatalf("JSON inválido: %v (%q)", err, out)
	}
	if want := versaoNoGoMod(t, pathGoPdfium); rep.GoPdfium != want {
		t.Errorf("go_pdfium = %q, go.mod diz %q", rep.GoPdfium, want)
	}
	if want := versaoNoGoMod(t, pathPdfcpu); rep.Pdfcpu != want {
		t.Errorf("pdfcpu = %q, go.mod diz %q", rep.Pdfcpu, want)
	}
}

// TestDoctorJSONReal prova o doctor in-process com HOME temporário: exit 0, WASM carregado, e o
// cache NÃO criado (AC7.5). Negativo plantado: um doctor que cria a pasta com cache.Ensure faz a
// última asserção falhar.
func TestDoctorJSONReal(t *testing.T) {
	homeTemp(t)
	code, out, errs := rodar(t, "doctor", "--json")
	if code != 0 {
		t.Fatalf("exit = %d, quero 0 (stderr=%q)", code, errs)
	}
	var rep doctorJSON
	if err := json.Unmarshal(out, &rep); err != nil {
		t.Fatalf("JSON inválido: %v (%q)", err, out)
	}
	if !rep.WasmLoaded {
		t.Errorf("wasm_loaded = false, quero true")
	}
	if rep.Cache.Exists || rep.Cache.Recovered {
		t.Errorf("cache = %+v: o doctor não pode criar nem recompilar sem cache existente", rep.Cache)
	}
	dir, err := cache.DefaultDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("a pasta %s existe depois do doctor; o doctor não pode criar nada", dir)
	}
}

// TestDoctorCache0755Real prova o AC7.2 com cache real: 0755 dá exit 1 e o stderr cita a camada
// config e o chmod 700. Negativo plantado: um mutante que aceita 0755 em validar faz sair 0.
func TestDoctorCache0755Real(t *testing.T) {
	homeTemp(t)
	dir, err := cache.DefaultDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, errs := rodar(t, "doctor", "--json")
	if code != 1 {
		t.Fatalf("exit = %d, quero 1 (stderr=%q)", code, errs)
	}
	if !strings.Contains(errs, "camada config") || !strings.Contains(errs, "chmod 700") {
		t.Errorf("stderr sem camada e conserto: %q", errs)
	}
	if !strings.Contains(string(out), `"perm":"0755"`) {
		t.Errorf("stdout sem a permissão real: %q", out)
	}
}

// TestDoctorCacheDonoAlheioReal prova que dono alheio dá exit 1 pelo seam de lstat. Negativo
// plantado: um mutante que ignora o uid em validar faz este teste sair 0.
func TestDoctorCacheDonoAlheioReal(t *testing.T) {
	homeTemp(t)
	dir, err := cache.DefaultDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	alheio := uint32(os.Getuid()) + 1
	restore := cache.SetLstatForTest(func(p string) (fs.FileInfo, error) {
		info, err := os.Lstat(p)
		if err != nil {
			return nil, err
		}
		return infoAlheia{FileInfo: info, uid: alheio}, nil
	})
	defer restore()

	code, _, errs := rodar(t, "doctor")
	if code != 1 {
		t.Fatalf("exit = %d, quero 1 (stderr=%q)", code, errs)
	}
	if !strings.Contains(errs, "rm -rf") {
		t.Errorf("stderr sem o conserto de dono: %q", errs)
	}
}

// arquivosDoCache lista os arquivos regulares do cache de compilação. WHY lista e não contagem
// fixa: o wazero escolhe os nomes, então o teste só exige que existam arquivos.
func arquivosDoCache(t *testing.T, dir string) []string {
	t.Helper()
	var nomes []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			nomes = append(nomes, p)
		}
		return nil
	})
	return nomes
}

// TestDoctorRecuperaCacheCorrompido prova o AC7.3 pelo caminho de produção. Primeiro cria o cache
// com o motor real (Ensure mais compilação), roda o doctor sem corrupção (recovered false), depois
// corrompe o maior arquivo do cache e roda de novo: exit 0, recovered true, e os arquivos voltam.
// Negativo plantado: sem a corrupção o recovered tem de ser false; um mutante que não avisa a
// recuperação faz a segunda rodada reprovar.
func TestDoctorRecuperaCacheCorrompido(t *testing.T) {
	homeTemp(t)
	dir, err := cache.DefaultDir()
	if err != nil {
		t.Fatal(err)
	}
	eng, err := pdfium.New(context.Background(), pdfium.Options{CacheDir: dir})
	if err != nil {
		t.Fatalf("criar cache pelo motor: %v", err)
	}
	_ = eng.Close()
	arquivos := arquivosDoCache(t, dir)
	if len(arquivos) == 0 {
		t.Fatalf("o motor não gerou arquivo no cache %s", dir)
	}

	code, out, errs := rodar(t, "doctor", "--json")
	if code != 0 {
		t.Fatalf("sem corrupção: exit = %d (stderr=%q)", code, errs)
	}
	if !strings.Contains(string(out), `"recovered":false`) {
		t.Fatalf("sem corrupção, recovered deveria ser false: %q", out)
	}

	// Corrompe o maior arquivo invertendo todos os bytes. WHY o maior: é o módulo compilado, e
	// inverter o conteúdo quebra o que o wazero lê, sem depender de formato interno.
	var maior string
	var tam int64 = -1
	for _, p := range arquivos {
		if fi, err := os.Stat(p); err == nil && fi.Size() > tam {
			maior, tam = p, fi.Size()
		}
	}
	dados, err := os.ReadFile(maior)
	if err != nil {
		t.Fatal(err)
	}
	for i := range dados {
		dados[i] ^= 0xFF
	}
	if err := os.WriteFile(maior, dados, 0o600); err != nil {
		t.Fatal(err)
	}

	code, out, errs = rodar(t, "doctor", "--json")
	if code != 0 {
		t.Fatalf("com corrupção: exit = %d, quero 0 porque o app se recupera (stderr=%q)", code, errs)
	}
	if !strings.Contains(string(out), `"recovered":true`) {
		t.Fatalf("com corrupção, recovered deveria ser true: %q", out)
	}
	if len(arquivosDoCache(t, dir)) == 0 {
		t.Fatalf("depois da recuperação o cache deveria estar recompilado")
	}
}

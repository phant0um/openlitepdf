//go:build integration

package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fixture resolve um arquivo de testdata de testdata a partir deste pacote (internal/cli).
func fixture(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// rodar chama Run com writers em memória, como o binário faria, mas sem processo filho.
func rodar(t *testing.T, args ...string) (int, []byte, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	return code, out.Bytes(), errb.String()
}

// AC1.1 e AC1.2: render de basic.pdf a 144 dpi gera PNG com as dimensões do golden e
// diferença dentro da tolerância (≤ 2 por canal, ≤ 0,1% dos pixels). Negativo plantado: o
// teste reprova se o PNG tiver outra largura (ver o caso de dimensão em TestRenderDimensaoErrada).
func TestRenderBasicBateComGolden(t *testing.T) {
	code, out, errs := rodar(t, "render", fixture(t, "basic.pdf"), "--page", "1", "--dpi", "144")
	if code != 0 {
		t.Fatalf("exit = %d (stderr=%q)", code, errs)
	}
	got, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("stdout não é PNG: %v", err)
	}
	gold := carregaGolden(t)
	if got.Bounds() != gold.Bounds() {
		t.Fatalf("dimensões %v, golden %v", got.Bounds(), gold.Bounds())
	}
	// WHY converter: png.Decode pode devolver outro modelo de cor; o diff compara bytes RGBA.
	rgba := image.NewRGBA(got.Bounds())
	draw.Draw(rgba, rgba.Bounds(), got, got.Bounds().Min, draw.Src)
	div := divergentes(rgba, gold)
	total := got.Bounds().Dx() * got.Bounds().Dy()
	if div*1000 > total {
		t.Fatalf("%d de %d pixels divergem do golden (limite 0,1%%)", div, total)
	}
}

// AC2.3 no binário real: page 0 sai com 2 e stdout vazio.
func TestRenderPaginaZeroBinarioReal(t *testing.T) {
	code, out, _ := rodar(t, "render", fixture(t, "basic.pdf"), "--page", "0")
	if code != 2 || len(out) != 0 {
		t.Fatalf("exit=%d stdout=%d bytes, quero 2 e vazio", code, len(out))
	}
}

// AC2.4 no binário real: --dpi 100000 sai com 2, sem nada no stdout.
func TestRenderDpiEnormeBinarioReal(t *testing.T) {
	code, out, _ := rodar(t, "render", fixture(t, "basic.pdf"), "--dpi", "100000")
	if code != 2 || len(out) != 0 {
		t.Fatalf("exit=%d stdout=%d bytes, quero 2 e vazio", code, len(out))
	}
}

// AC2.1: info --json tem pages igual ao número real de páginas do basic.pdf.
func TestInfoJSONPages(t *testing.T) {
	code, out, errs := rodar(t, "info", fixture(t, "basic.pdf"), "--json")
	if code != 0 {
		t.Fatalf("exit = %d (stderr=%q)", code, errs)
	}
	var j struct {
		Pages int `json:"pages"`
	}
	if err := json.Unmarshal(out, &j); err != nil {
		t.Fatalf("JSON inválido: %v (%q)", err, out)
	}
	// basic.pdf tem 3 páginas: contagem por /Type /Page no próprio arquivo bate com o motor.
	if j.Pages != 3 {
		t.Fatalf("pages = %d, quero 3", j.Pages)
	}
}

// AC2.2: info --json lista os bookmarks de outline.pdf com título e página.
func TestInfoJSONOutline(t *testing.T) {
	code, out, errs := rodar(t, "info", fixture(t, "outline.pdf"), "--json")
	if code != 0 {
		t.Fatalf("exit = %d (stderr=%q)", code, errs)
	}
	var j struct {
		Outline []struct {
			Title string `json:"title"`
			Page  int    `json:"page"`
		} `json:"outline"`
	}
	if err := json.Unmarshal(out, &j); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	want := []struct {
		t string
		p int
	}{{"Capitulo 1", 1}, {"Capitulo 2", 2}}
	if len(j.Outline) != len(want) {
		t.Fatalf("itens = %d, quero %d", len(j.Outline), len(want))
	}
	for i, w := range want {
		if j.Outline[i].Title != w.t || j.Outline[i].Page != w.p {
			t.Fatalf("item %d = %+v, quero %+v", i, j.Outline[i], w)
		}
	}
}

// AC3.1: search --json de termo-conhecido bate com testdata/golden/search.json (página e rects).
func TestSearchBateComGolden(t *testing.T) {
	code, out, errs := rodar(t, "search", fixture(t, "basic.pdf"), "termo-conhecido", "--json")
	if code != 0 {
		t.Fatalf("exit = %d (stderr=%q)", code, errs)
	}
	var got struct {
		Hits []struct {
			Page  int         `json:"page"`
			Rects [][]float64 `json:"rects"`
		} `json:"hits"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	var gold struct {
		Hits []struct {
			Page  int         `json:"page"`
			Rects [][]float64 `json:"rects"`
		} `json:"hits"`
	}
	raw, err := os.ReadFile(fixture(t, filepath.Join("golden", "search.json")))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &gold); err != nil {
		t.Fatal(err)
	}
	comparaHits(t, got.Hits, gold.Hits)
}

// AC3.2: a busca em maiúscula dá o mesmo resultado do golden de minúscula.
func TestSearchIgnoraCaixaBinarioReal(t *testing.T) {
	_, minus, _ := rodar(t, "search", fixture(t, "basic.pdf"), "termo-conhecido", "--json")
	_, maius, _ := rodar(t, "search", fixture(t, "basic.pdf"), "TERMO-CONHECIDO", "--json")
	if len(minus) == 0 || len(maius) == 0 || !jsonIguaisHits(minus, maius) {
		t.Fatalf("maiúscula diverge da minúscula:\n%s\n%s", minus, maius)
	}
}

// AC3.3: termo ausente dá exit 0 e hits []; nunca null.
func TestSearchTermoAusenteBinarioReal(t *testing.T) {
	code, out, _ := rodar(t, "search", fixture(t, "basic.pdf"), "nao-existe-nesta-pagina", "--json")
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if !bytes.Contains(out, []byte(`"hits":[]`)) {
		t.Fatalf("hits não é []: %s", out)
	}
}

// AC7.4 e AC7.4 com argumento começando por "-": `render -x.pdf` dá 2 (flag desconhecida);
// `render -- -x.pdf` dá 0 quando o arquivo existe com esse nome.
func TestCaminhoComTracoNoInicio(t *testing.T) {
	// WHY resolver o fixture antes do Chdir: o caminho de testdata é relativo ao pacote, e
	// depois de trocar o diretório ele não acharia mais o arquivo.
	src := fixture(t, "basic.pdf")
	dir := t.TempDir()
	t.Chdir(dir)
	copia(t, src, filepath.Join(dir, "-x.pdf"))

	if code, _, _ := rodar(t, "render", "-x.pdf"); code != 2 {
		t.Fatalf("render -x.pdf: exit = %d, quero 2", code)
	}
	if code, out, errs := rodar(t, "render", "--", "-x.pdf"); code != 0 || len(out) == 0 {
		t.Fatalf("render -- -x.pdf: exit = %d stdout=%d bytes (stderr=%q)", code, len(out), errs)
	}
}

// Caminho que é pasta ou FIFO dá erro sem travar. Cada caso roda numa goroutine com prazo:
// um FIFO sem O_NONBLOCK bloquearia o teste inteiro, e o prazo transforma isso em falha.
// Negativo plantado: tirar O_NONBLOCK ou o Fstat de openRegular faz este teste reprovar.
func TestCaminhoNaoRegularDaErroSemTravar(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{dir, fifo} {
		type res struct {
			code int
			errs string
		}
		done := make(chan res, 1)
		go func(path string) {
			code, _, errs := rodar(t, "info", path)
			done <- res{code, errs}
		}(p)
		select {
		case r := <-done:
			if r.code == 0 {
				t.Fatalf("%s: exit 0, quero erro", p)
			}
			// WHY checar a mensagem: sem ela, um open que falha por outro motivo (o motor
			// não lê um diretório) também daria exit diferente de zero e o Fstat ficaria sem prova.
			if !strings.Contains(r.errs, "arquivo comum") {
				t.Fatalf("%s: erro sem a causa de arquivo comum: %q", p, r.errs)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: travou (prazo de 10 s)", p)
		}
	}
}

// Ajudantes de comparação. Repetem a lógica de diffRGBA e de comparaHits do pacote do motor,
// porque o pacote de teste dele não exporta helper; o golden é o mesmo arquivo.
func carregaGolden(t *testing.T) *image.RGBA {
	t.Helper()
	raw, err := os.ReadFile(fixture(t, filepath.Join("golden", "basic-p1.png")))
	if err != nil {
		t.Fatal(err)
	}
	dec, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewRGBA(dec.Bounds())
	draw.Draw(out, out.Bounds(), dec, dec.Bounds().Min, draw.Src)
	return out
}

// divergentes conta pixels com diferença acima de 2 em algum canal.
func divergentes(a, b *image.RGBA) int {
	n := 0
	for i := 0; i < len(a.Pix); i += 4 {
		for c := 0; c < 4; c++ {
			d := int(a.Pix[i+c]) - int(b.Pix[i+c])
			if math.Abs(float64(d)) > 2 {
				n++
				break
			}
		}
	}
	return n
}

type hitJSON = struct {
	Page  int         `json:"page"`
	Rects [][]float64 `json:"rects"`
}

func comparaHits(t *testing.T, got, want []hitJSON) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("ocorrências = %d, golden %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Page != want[i].Page || len(got[i].Rects) != len(want[i].Rects) {
			t.Fatalf("ocorrência %d: página %d/%d rects %d/%d", i, got[i].Page, want[i].Page, len(got[i].Rects), len(want[i].Rects))
		}
		for j := range want[i].Rects {
			for k := range want[i].Rects[j] {
				if math.Abs(got[i].Rects[j][k]-want[i].Rects[j][k]) > 0.05 {
					t.Fatalf("rect %d/%d coord %d = %.2f, golden %.2f", i, j, k, got[i].Rects[j][k], want[i].Rects[j][k])
				}
			}
		}
	}
}

func jsonIguaisHits(a, b []byte) bool {
	var x, y struct {
		Hits json.RawMessage `json:"hits"`
	}
	_ = json.Unmarshal(a, &x)
	_ = json.Unmarshal(b, &y)
	return bytes.Equal(x.Hits, y.Hits)
}

func copia(t *testing.T, src, dst string) {
	t.Helper()
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

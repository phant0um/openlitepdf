//go:build integration

package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/store"
)

// higRoda executa o binário e devolve exit, se o processo terminou por exit normal, e as saídas.
// WHY exited separado: um processo morto por sinal também tem ExitCode -1, mas o AC6.1 pede
// exit 1 do próprio app; sem essa distinção um crash poderia passar por falha "normal".
func higRoda(t *testing.T, bin, home, cwd string, args ...string) (code int, normal bool, out, errs string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), "HOME="+home)
	cmd.Dir = cwd
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	if err == nil {
		return 0, true, o.String(), e.String()
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("exec: %v", err)
	}
	return ee.ExitCode(), ee.Exited(), o.String(), e.String()
}

// higCopiaDe põe uma cópia de um arquivo de origem num diretório novo. O original nunca é tocado,
// porque o AC6.9 compara o sha da cópia com o sha antes da execução.
func higCopiaDe(t *testing.T, src string) string {
	t.Helper()
	dados, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "doc.pdf")
	if err := os.WriteFile(p, dados, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// higSHA usa store.FileSHA256, a mesma função que o save usa para decidir se o arquivo mudou.
// WHY reusar: se o teste calculasse o sha por outro caminho, um bug no caminho do save ficaria invisível.
func higSHA(t *testing.T, p string) string {
	t.Helper()
	s, err := store.FileSHA256(p)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// higSHAInalterado é o helper de comparação do AC6.9. WHY função própria: o negativo plantado
// precisa exercitar a comparação sem reprovar o teste inteiro; um if inline não se testa assim.
// A string vazia nunca conta como igual, para um sha que falhou ao ser calculado não passar.
func higSHAInalterado(antes, depois string) bool {
	return antes != "" && antes == depois
}

// AC6.1: cada fixture hostil termina com exit 1 e stderr com causa, pelo binário real.
// WHY binário: "sem crash do processo principal" só se prova com fork/exec; in-process um panic
// derrubaria o próprio teste e não deixaria o sinal visível.
// WHY o circular tem dois casos: o ciclo está só na página 2, e o erro antes caía em "internal"
// (sem ErrMalformed no adapter pdfium). Corrigido com traduzCarga em internal/engine/pdfium.
// higTetoRSSBomba: teto do motor (1 GiB) mais folga para o runtime Go, o binário e a imagem
// da camada interna decodificada (~13,5 MB). Medido 1,1-1,5 GB; sem o alocador, 3,7-4,1 GB.
const higTetoRSSBomba = 2 << 30

func TestHygieneAC61FixturesHostisBinario(t *testing.T) {
	bin := anConstroiBin(t)

	// Bomba: ~97 KB que expandem para 2 GiB, o dobro do teto do motor. render e search
	// precisam devolver exit 1 com causa "malformado", sem stack trace do WASM na mensagem, e
	// o pico de RSS tem de ficar abaixo de higTetoRSSBomba. WHY o teto de RSS: antes do
	// alocador mmap (internal/engine/pdfium/linearmem.go) cada memory.grow copiava a memória
	// linear e deixava o buffer antigo no heap; este mesmo arquivo levava o processo a 3,7-4,1 GB
	// mesmo com o motor limitado a 1 GiB. Com o alocador, ~1,1-1,5 GB.
	for _, args := range [][]string{{"render", "--page", "1"}, {"search", "x"}} {
		t.Run("hostile-bomb.pdf "+args[0], func(t *testing.T) {
			doc := anCopia(t, "hostile-bomb.pdf")
			cmd := exec.Command(bin, append([]string{args[0], doc}, args[1:]...)...)
			cmd.Env = append(os.Environ(), "HOME="+t.TempDir())
			var errb bytes.Buffer
			cmd.Stderr = &errb
			_ = cmd.Run()
			errs := errb.String()
			if !cmd.ProcessState.Exited() || cmd.ProcessState.ExitCode() != 1 {
				t.Fatalf("estado %v, quero exit 1 (stderr=%q)", cmd.ProcessState, errs)
			}
			if !strings.Contains(errs, "malformado") || strings.Contains(errs, "interno inesperado") {
				t.Fatalf("stderr sem causa malformed: %q", errs)
			}
			if strings.Contains(errs, "stack trace") {
				t.Fatalf("stack trace do WASM vazou para o usuário: %q", errs)
			}
			ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage)
			if !ok {
				t.Fatal("SysUsage não é *syscall.Rusage")
			}
			rss, ok := perfMaxrssBytes(int64(ru.Maxrss), runtime.GOOS)
			if !ok {
				t.Fatalf("ru_maxrss sem unidade para %s", runtime.GOOS)
			}
			t.Logf("pico RSS na bomba (%s) = %.0f MiB", args[0], float64(rss)/(1<<20))
			if rss >= higTetoRSSBomba {
				t.Fatalf("pico RSS %.0f MiB, teto %d MiB", float64(rss)/(1<<20), higTetoRSSBomba>>20)
			}
		})
	}

	// Circular: a página 1 é válida e renderiza; o ciclo está na página 2. Por isso o caso exige
	// o erro na página 2 (render) e na busca, que toca todas as páginas. Código "malformed" e nunca
	// "internal": é o que o usuário vê como causa.
	t.Run("hostile-circular.pdf render --page 2", func(t *testing.T) {
		doc := anCopia(t, "hostile-circular.pdf")
		code, normal, _, errs := higRoda(t, bin, t.TempDir(), "", "render", doc, "--page", "2")
		if !normal || code != 1 {
			t.Fatalf("exit = %d (normal=%v), quero 1 (stderr=%q)", code, normal, errs)
		}
		if !strings.Contains(errs, "malformado") || strings.Contains(errs, "interno inesperado") {
			t.Fatalf("stderr sem causa malformed: %q", errs)
		}
	})
	t.Run("hostile-circular.pdf search ciclo", func(t *testing.T) {
		doc := anCopia(t, "hostile-circular.pdf")
		code, normal, out, errs := higRoda(t, bin, t.TempDir(), "", "search", doc, "ciclo", "--json")
		if !normal || code != 1 {
			t.Fatalf("exit = %d (normal=%v), quero 1 (stdout=%q stderr=%q)", code, normal, out, errs)
		}
		// WHY juntar stdout e stderr: com --json o erro sai no stderr; olhar só o stdout daria
		// um teste que nunca vê o code.
		todas := out + errs
		if !strings.Contains(todas, `"code":"malformed"`) || strings.Contains(todas, `"code":"internal"`) {
			t.Fatalf("saída sem code malformed: stdout=%q stderr=%q", out, errs)
		}
	})

	// Giant-page e many-pages: causa já mapeada pelo domínio (64 MP e 10.000 páginas).
	for _, nome := range []string{"hostile-giant-page.pdf", "hostile-many-pages.pdf"} {
		t.Run(nome, func(t *testing.T) {
			doc := anCopia(t, nome)
			code, normal, _, errs := higRoda(t, bin, t.TempDir(), "", "render", doc, "--page", "1")
			if !normal {
				t.Fatalf("processo terminou por sinal, não por exit: stderr=%q", errs)
			}
			if code != 1 {
				t.Fatalf("exit = %d, quero 1 (stderr=%q)", code, errs)
			}
			// WHY checar o texto: exit 1 sem causa também é exit 1; o AC pede mensagem de causa,
			// e o erro genérico "interno inesperado" não diz o que houve.
			if strings.TrimSpace(errs) == "" || strings.Contains(errs, "interno inesperado") {
				t.Fatalf("stderr sem causa: %q", errs)
			}
		})
	}
}

// AC6.1: arquivo acima de 500 MB é recusado antes da leitura, pelo binário real.
// A prova de "bytes lidos não passam de 500 MB + 1" já existe no pacote engine e não é repetida aqui:
// TestOpenRecusaTamanhoAcimaDoTetoAntesDeLer (reads == 0 quando o Seek declara o tamanho acima do teto)
// e TestReadCappedCortaLeitorQueMente (leitor que mente é cortado em max). Este teste cobre só
// exit 1 e tempo curto, que é o que o processo real acrescenta.
// Arquivo esparso: Truncate não aloca 500 MB no disco.
func TestHygieneAC61ArquivoAcimaDe500MB(t *testing.T) {
	bin := anConstroiBin(t)
	doc := filepath.Join(t.TempDir(), "grande.pdf")
	f, err := os.Create(doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("%PDF-1.7\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(domain.MaxFileBytes + 1); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	ini := time.Now()
	code, normal, _, errs := higRoda(t, bin, t.TempDir(), "", "render", doc, "--page", "1")
	dur := time.Since(ini)

	if !normal || code != 1 {
		t.Fatalf("exit = %d (normal=%v), quero 1 (stderr=%q)", code, normal, errs)
	}
	if !strings.Contains(errs, "500 MB") {
		t.Fatalf("stderr sem a causa do limite: %q", errs)
	}
	// WHY limite de 10 s: o teste não prova leitura, só que a recusa é rápida; uma leitura inteira
	// de 500 MB pelo motor levaria mais que isso e apareceria aqui como lentidão.
	if dur > 10*time.Second {
		t.Fatalf("recusa levou %s, quero < 10 s", dur)
	}
}

// AC6.9: info, render e search deixam o sha de toda fixture inalterado, hostis incluídas.
// WHY binário e não in-process: o rodar in-process carregava o WASM dentro do processo de teste, e
// com a suíte inteira o runtime Go derrubava o processo (fatal "netpoll failed"). O binário isola
// esse estado e é o caminho que o usuário executa de fato.
// WHY HOME temporário: render grava cache e backup sob HOME; o teste não deve tocar o HOME real.
// WHY não checar exit aqui: o AC6.9 é sobre o arquivo de entrada; o exit de cada hostil é o AC6.1.
func TestHygieneAC69SHAInalteradoTodasFixtures(t *testing.T) {
	bin := anConstroiBin(t)
	fixtures, err := filepath.Glob(fixture(t, "*.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if len(fixtures) == 0 {
		t.Fatal("nenhuma fixture *.pdf em testdata/")
	}
	for _, src := range fixtures {
		t.Run(filepath.Base(src), func(t *testing.T) {
			doc := higCopiaDe(t, src)
			home := t.TempDir()
			antes := higSHA(t, doc)
			higRoda(t, bin, home, "", "info", doc)
			higRoda(t, bin, home, "", "render", doc, "--page", "1")
			higRoda(t, bin, home, "", "search", doc, "termo")
			depois := higSHA(t, doc)
			if !higSHAInalterado(antes, depois) {
				t.Fatalf("sha mudou: antes=%s depois=%s", antes, depois)
			}
		})
	}
}

// AC6.9 negativo plantado: 1 byte alterado na cópia tem de ser detectado pelo helper.
// Sem este teste, um helper que sempre devolvesse true deixaria o AC6.9 verde sem provar nada.
func TestHygieneAC69NegativoUmByteAlterado(t *testing.T) {
	doc := higCopiaDe(t, fixture(t, "basic.pdf"))
	antes := higSHA(t, doc)
	dados, err := os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	dados[len(dados)/2] ^= 0x01
	if err := os.WriteFile(doc, dados, 0o600); err != nil {
		t.Fatal(err)
	}
	depois := higSHA(t, doc)
	if antes == depois {
		t.Fatal("o plantio não mudou o sha; o negativo seria inútil")
	}
	if higSHAInalterado(antes, depois) {
		t.Fatal("helper aceitou sha alterado: o AC6.9 não detectaria mutação")
	}
}

// higSnapshot anda cada raiz e guarda "RÓTULO/caminho relativo" → tamanho. Diretórios entram com
// tamanho 0 e sem barra final, para que criar um diretório novo também seja visto.
// WHY tamanho e não conteúdo: o arquivo anotado muda de conteúdo por desenho; o tamanho pega
// arquivo novo e remoção, e o conteúdo do PDF já é coberto pelo AC6.9.
func higSnapshot(t *testing.T, raizes map[string]string) map[string]int64 {
	t.Helper()
	snap := map[string]int64{}
	for rot, dir := range raizes {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			if rel == "." {
				return nil
			}
			chave := rot + "/" + filepath.ToSlash(rel)
			if d.IsDir() {
				snap[chave] = 0
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			snap[chave] = info.Size()
			return nil
		})
		if err != nil {
			t.Fatalf("snapshot de %s: %v", rot, err)
		}
	}
	return snap
}

// diffSnapshot devolve as diferenças não permitidas entre dois snapshots, em ordem.
// Regra: sumir, aparecer ou mudar de tamanho conta, salvo se o caminho for permitido.
// Permitido = igual à entrada ou dentro dela como diretório (p + "/"). Assim o cache e os backups
// podem crescer sem listar cada arquivo do wazero, e os diretórios-ancestrais ficam exatos:
// permitir "HOME/Library" como prefixo liberaria também o state.json.
// WHY função pura: o negativo plantado a exercita sem FS e sem processo.
func diffSnapshot(antes, depois map[string]int64, permitidos []string) []string {
	chaves := map[string]bool{}
	for k := range antes {
		chaves[k] = true
	}
	for k := range depois {
		chaves[k] = true
	}
	var ordem []string
	for k := range chaves {
		ordem = append(ordem, k)
	}
	sort.Strings(ordem)

	var ruins []string
	for _, k := range ordem {
		a, inA := antes[k]
		b, inB := depois[k]
		if inA && inB && a == b {
			continue
		}
		if higPermitido(k, permitidos) {
			continue
		}
		switch {
		case !inA:
			ruins = append(ruins, fmt.Sprintf("novo: %s", k))
		case !inB:
			ruins = append(ruins, fmt.Sprintf("removido: %s", k))
		default:
			ruins = append(ruins, fmt.Sprintf("tamanho mudou: %s (%d → %d)", k, a, b))
		}
	}
	return ruins
}

// higPermitido: entrada com "/" final é árvore (aceita tudo sob ela e a própria pasta); sem barra
// é exata. WHY essa distinção: se todo entry fosse prefixo, permitir a pasta OpenLitePDF liberaria
// também o state.json que mora nela, e o comparador deixaria de pegar a escrita indevida.
func higPermitido(k string, permitidos []string) bool {
	for _, p := range permitidos {
		if strings.HasSuffix(p, "/") {
			if k == strings.TrimSuffix(p, "/") || strings.HasPrefix(k, p) {
				return true
			}
			continue
		}
		if k == p {
			return true
		}
	}
	return false
}

// higPermitidosRenderAnnotate lista o que AC7.5 aceita: o arquivo anotado (mesmo caminho, conteúdo
// muda), os backups e o cache (árvores, com "/" final). As pastas-ancestrais criadas no HOME novo
// entram exatas, sem barra, para não liberarem o que mora dentro delas (state.json).
// Os caminhos vêm de internal/store (DefaultRoot = HOME/Library/Application Support/OpenLitePDF,
// BackupDir = .../backups) e de internal/cache (os.UserCacheDir + "OpenLitePDF/wazero"); os dois
// leem HOME por os.UserHomeDir e os.UserCacheDir, então o HOME temporário redireciona ambos.
func higPermitidosRenderAnnotate(docRel string) []string {
	return []string{
		"PDF/" + docRel,
		"HOME/Library",
		"HOME/Library/Application Support",
		"HOME/Library/Application Support/OpenLitePDF",
		"HOME/Library/Application Support/OpenLitePDF/backups/",
		"HOME/Library/Caches",
		"HOME/Library/Caches/OpenLitePDF",
		"HOME/Library/Caches/OpenLitePDF/wazero/",
	}
}

// AC7.5: render e annotate pelo binário, com HOME e CWD temporários, só criam o que é permitido.
// Os três snapshots de raiz (HOME, CWD e diretório do PDF) são comparados antes e depois.
func TestHygieneAC75RenderEAnnotateSemArquivoExtra(t *testing.T) {
	bin := anConstroiBin(t)
	home, cwd := t.TempDir(), t.TempDir()
	doc := anCopia(t, "basic.pdf")
	raizes := map[string]string{"HOME": home, "CWD": cwd, "PDF": filepath.Dir(doc)}
	antes := higSnapshot(t, raizes)

	if code, normal, _, errs := higRoda(t, bin, home, cwd, "render", doc, "--page", "1"); !normal || code != 0 {
		t.Fatalf("render exit %d (normal=%v): %s", code, normal, errs)
	}
	args := []string{"annotate", doc, "--page", "1", "--type", "highlight", "--quads", anQuads}
	if code, normal, _, errs := higRoda(t, bin, home, cwd, args...); !normal || code != 0 {
		t.Fatalf("annotate exit %d (normal=%v): %s", code, normal, errs)
	}

	depois := higSnapshot(t, raizes)
	permitidos := higPermitidosRenderAnnotate(filepath.Base(doc))
	if ruins := diffSnapshot(antes, depois, permitidos); len(ruins) > 0 {
		t.Fatalf("arquivos não permitidos criados:\n%s", strings.Join(ruins, "\n"))
	}
}

// AC7.5 negativo plantado: um arquivo criado entre os snapshots tem de reprovar o comparador.
// Usa o FS real e a mesma lista de permitidos do teste de cima, para o negativo provar a regra real.
func TestHygieneAC75NegativoArquivoPlantado(t *testing.T) {
	home, cwd := t.TempDir(), t.TempDir()
	doc := anCopia(t, "basic.pdf")
	raizes := map[string]string{"HOME": home, "CWD": cwd, "PDF": filepath.Dir(doc)}
	permitidos := higPermitidosRenderAnnotate(filepath.Base(doc))
	antes := higSnapshot(t, raizes)

	plantado := filepath.Join(cwd, "vazado.txt")
	if err := os.WriteFile(plantado, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	depois := higSnapshot(t, raizes)

	ruins := diffSnapshot(antes, depois, permitidos)
	if len(ruins) != 1 || ruins[0] != "novo: CWD/vazado.txt" {
		t.Fatalf("comparador não reprovou o arquivo plantado: %v", ruins)
	}
}

// AC7.5: regras puras do comparador, sem FS. Cobre o que o negativo de FS não cobre:
// mudança de tamanho no arquivo anotado é permitida; arquivo novo fora da lista (state.json) é
// reprovado mesmo estando sob ancestral permitido; cache aceita arquivos novos sob o diretório.
func TestHygieneDiffSnapshotRegras(t *testing.T) {
	permitidos := higPermitidosRenderAnnotate("doc.pdf")
	antes := map[string]int64{
		"PDF/doc.pdf":                            100,
		"HOME/Library/Application Support":       0,
		"HOME/Library/Caches/OpenLitePDF/wazero": 0,
	}
	depois := map[string]int64{
		"PDF/doc.pdf":                                             180,
		"HOME/Library/Application Support":                        0,
		"HOME/Library/Application Support/OpenLitePDF":            0,
		"HOME/Library/Application Support/OpenLitePDF/state.json": 12,
		"HOME/Library/Caches/OpenLitePDF/wazero":                  0,
		"HOME/Library/Caches/OpenLitePDF/wazero/modulo.bin":       900,
		"HOME/Library/Caches/OpenLitePDF/outro.txt":               5,
	}
	ruins := diffSnapshot(antes, depois, permitidos)
	// Esperado: state.json (fora de qualquer permitido) e outro.txt (sob Caches/OpenLitePDF, mas
	// fora de wazero/). O modulo.bin dentro de wazero/ e a pasta OpenLitePDF são permitidos.
	if len(ruins) != 2 {
		t.Fatalf("quero 2 reprovações (state.json e outro.txt), veio %v", ruins)
	}
	// WHY ordem fixa: diffSnapshot ordena as chaves; "Application Support" vem antes de "Caches".
	if !strings.Contains(ruins[0], "state.json") || !strings.Contains(ruins[1], "outro.txt") {
		t.Fatalf("reprovações inesperadas: %v", ruins)
	}
}

// probe mede as suposições do spike F3 sobre o motor go-pdfium WASM.
// Descartável: existe só para produzir números. A decisão fica no ADR/spec (Nexus).
//
// Subcomandos:
//
//	a1 <ok|neg|contra|contra-real> <basic.pdf>   abrir/ler com FSConfig vazio ou nil
//	run [flags]                                   uma execução: init+open+render (JSON numa linha)
//	bench [flags]                                 N execuções em subprocesso, mediana + maxrss
//	wasm <pdfium.wasm>                            exports e custom sections do módulo
//	cache <dir> <basic.pdf>                       A15: corrompe o cache e reexecuta
package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// baseRuntimeConfig replica o default do go-pdfium (exception handling é obrigatório,
// o pdfium.wasm lowera setjmp/longjmp para EH). Não usamos nil porque precisamos
// acrescentar cache e limite de memória sem perder esse feature.
func baseRuntimeConfig() wazero.RuntimeConfig {
	return wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling)
}

type runOpts struct {
	file      string
	dpi       int
	pages     string // "1" = só a pág. 1; "all" = todas
	passes    int
	recycle   int // recria instância a cada N páginas renderizadas; 0 = nunca
	cacheDir  string
	memPages  uint32
	ctxCancel int // ms após o início do render para cancelar o contexto do pool; 0 = off
	fsEmpty   bool
}

type runResult struct {
	OK          bool    `json:"ok"`
	Err         string  `json:"err,omitempty"`
	InitMs      float64 `json:"init_ms"`
	OpenMs      float64 `json:"open_ms"`
	RenderMs    float64 `json:"render_ms"`
	TotalMs     float64 `json:"total_ms"`
	PagesDone   int     `json:"pages_done"`
	MaxRSSBytes int64   `json:"self_maxrss_bytes"`
	NextOK      *bool   `json:"next_instance_ok,omitempty"`
	NextErr     string  `json:"next_instance_err,omitempty"`
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000.0 }

func selfMaxRSS() int64 {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return -1
	}
	// No macOS ru_maxrss está em bytes (no Linux em KB). Este probe roda no Mac.
	return int64(ru.Maxrss)
}

// newPool cria o pool. FSConfig vazio = nada montado (A1). ctx controla o runtime
// e os workers; com WithCloseOnContextDone, cancelar o ctx derruba a instância (A11).
func newPool(ctx context.Context, o runOpts) (pdfium.Pool, error) {
	rc := baseRuntimeConfig()
	if o.cacheDir != "" {
		cache, err := wazero.NewCompilationCacheWithDir(o.cacheDir)
		if err != nil {
			return nil, err
		}
		rc = rc.WithCompilationCache(cache)
	}
	if o.memPages > 0 {
		rc = rc.WithMemoryLimitPages(o.memPages)
	}
	if o.ctxCancel > 0 {
		rc = rc.WithCloseOnContextDone(true)
	}
	return webassembly.Init(webassembly.Config{
		Context:       ctx,
		MinIdle:       1,
		MaxIdle:       1,
		MaxTotal:      1,
		FSConfig:      wazero.NewFSConfig(),
		RuntimeConfig: rc,
	})
}

func openFile(inst pdfium.Pdfium, path string) (*os.File, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, st.Size(), nil
}

// doRun executa init+open+render. Não usa log.Fatal: o bench precisa do erro como dado.
func doRun(o runOpts) (res runResult) {
	defer func() {
		if r := recover(); r != nil {
			res.OK = false
			res.Err = fmt.Sprintf("panic: %v", r)
		}
		res.MaxRSSBytes = selfMaxRSS()
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	t0 := time.Now()
	pool, err := newPool(ctx, o)
	if err != nil {
		res.Err = "init: " + err.Error()
		return res
	}
	inst, err := pool.GetInstance(30 * time.Second)
	if err != nil {
		res.Err = "getinstance: " + err.Error()
		return res
	}
	res.InitMs = ms(time.Since(t0))

	f, size, err := openFile(inst, o.file)
	if err != nil {
		res.Err = "file: " + err.Error()
		return res
	}
	defer f.Close()

	t1 := time.Now()
	doc, err := inst.OpenDocument(&requests.OpenDocument{FileReader: f, FileReaderSize: size})
	if err != nil {
		res.Err = "open: " + err.Error()
		return res
	}
	res.OpenMs = ms(time.Since(t1))

	pc, err := inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil {
		res.Err = "pagecount: " + err.Error()
		return res
	}
	idx := []int{0}
	if o.pages == "all" {
		idx = idx[:0]
		for i := 0; i < pc.PageCount; i++ {
			idx = append(idx, i)
		}
	}

	if o.ctxCancel > 0 {
		time.AfterFunc(time.Duration(o.ctxCancel)*time.Millisecond, cancel)
	}

	t2 := time.Now()
	done := 0
	var renderErr error
	for p := 0; p < max(o.passes, 1) && renderErr == nil; p++ {
		for _, i := range idx {
			if o.recycle > 0 && done > 0 && done%o.recycle == 0 {
				// Fecha documento e instância e recria: libera a memória linear do WASM (A16).
				if _, err := inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document}); err != nil {
					renderErr = err
					break
				}
				if err := inst.Close(); err != nil {
					renderErr = err
					break
				}
				if inst, err = pool.GetInstance(30 * time.Second); err != nil {
					renderErr = err
					break
				}
				if doc, err = inst.OpenDocument(&requests.OpenDocument{FileReader: f, FileReaderSize: size}); err != nil {
					renderErr = err
					break
				}
			}
			r, err := inst.RenderPageInDPI(&requests.RenderPageInDPI{
				Page: requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i}},
				DPI:  o.dpi,
			})
			if err != nil {
				renderErr = err
				break
			}
			if r.CleanupFunc != nil {
				r.CleanupFunc()
			}
			done++
		}
	}
	res.RenderMs = ms(time.Since(t2))
	res.PagesDone = done
	res.TotalMs = res.InitMs + res.OpenMs + res.RenderMs
	if renderErr != nil {
		res.Err = "render: " + renderErr.Error()
		res.OK = false
	} else {
		res.OK = true
	}

	// A11: depois de cancelar, a instância seguinte precisa funcionar. Como o runtime do
	// pool morre com o contexto, a "seguinte" é um pool novo com contexto saudável.
	if o.ctxCancel > 0 && !res.OK {
		ctx2 := context.Background()
		p2, err := newPool(ctx2, runOpts{dpi: o.dpi, cacheDir: o.cacheDir})
		ok := false
		var errStr string
		if err != nil {
			errStr = "init: " + err.Error()
		} else if i2, err := p2.GetInstance(30 * time.Second); err != nil {
			errStr = "getinstance: " + err.Error()
		} else {
			f2, sz, _ := openFile(i2, o.file)
			if d2, err := i2.OpenDocument(&requests.OpenDocument{FileReader: f2, FileReaderSize: sz}); err != nil {
				errStr = "open: " + err.Error()
			} else if r2, err := i2.RenderPageInDPI(&requests.RenderPageInDPI{
				Page: requests.Page{ByIndex: &requests.PageByIndex{Document: d2.Document, Index: 0}}, DPI: 72,
			}); err != nil {
				errStr = "render: " + err.Error()
			} else {
				if r2.CleanupFunc != nil {
					r2.CleanupFunc()
				}
				ok = true
			}
			f2.Close()
		}
		res.NextOK = &ok
		res.NextErr = errStr
	}
	return res
}

func parseRunFlags(args []string) runOpts {
	o := runOpts{dpi: 144, pages: "1", passes: 1}
	fs := map[string]*string{}
	keys := []string{"file", "dpi", "pages", "passes", "recycle", "cache", "mem", "ctxcancel"}
	for _, k := range keys {
		v := ""
		fs[k] = &v
	}
	for i := 0; i < len(args); i++ {
		a := strings.TrimPrefix(args[i], "--")
		k, v, ok := strings.Cut(a, "=")
		if !ok {
			i++
			v = args[i]
			k = a
		}
		if p, found := fs[k]; found {
			*p = v
		} else {
			log.Fatalf("flag desconhecida: %s", k)
		}
	}
	o.file = *fs["file"]
	fmt.Sscan(orDefault(*fs["dpi"], "144"), &o.dpi)
	o.pages = orDefault(*fs["pages"], "1")
	fmt.Sscan(orDefault(*fs["passes"], "1"), &o.passes)
	fmt.Sscan(orDefault(*fs["recycle"], "0"), &o.recycle)
	o.cacheDir = *fs["cache"]
	var mem uint32
	fmt.Sscan(orDefault(*fs["mem"], "0"), &mem)
	o.memPages = mem
	fmt.Sscan(orDefault(*fs["ctxcancel"], "0"), &o.ctxCancel)
	return o
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// cmdRun imprime o JSON do resultado. Sai com 0 mesmo em erro de motor: o erro é dado.
func cmdRun(args []string) {
	res := doRun(parseRunFlags(args))
	b, _ := json.Marshal(res)
	fmt.Println(string(b))
}

// cmdBench roda warm-up + N execuções como subprocesso (`probe run ...`) e mede o
// ru_maxrss do próprio filho via ProcessState.SysUsage. Mediana para tempos.
func cmdBench(args []string) {
	n, warm := 5, 1
	var passThrough []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--n":
			fmt.Sscan(args[i+1], &n)
			i++
		case "--warm":
			fmt.Sscan(args[i+1], &warm)
			i++
		default:
			passThrough = append(passThrough, args[i])
		}
	}
	self, err := os.Executable()
	must(err)

	type sample struct {
		res      runResult
		childRSS int64
		exit     string
		stderr   string
	}
	var samples []sample
	for i := 0; i < warm+n; i++ {
		cmd := exec.Command(self, append([]string{"run"}, passThrough...)...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, runErr := cmd.Output()
		s := sample{}
		if ps := cmd.ProcessState; ps != nil {
			if ru, ok := ps.SysUsage().(*syscall.Rusage); ok {
				s.childRSS = int64(ru.Maxrss)
			}
		}
		if runErr != nil {
			s.exit = runErr.Error()
		}
		s.stderr = tail(stderr.String(), 400)
		if err := json.Unmarshal(out, &s.res); err != nil && s.exit == "" {
			s.exit = "saida nao-JSON: " + err.Error()
		}
		if i >= warm {
			samples = append(samples, s)
		}
	}

	summary := map[string]any{"n": n, "warm": warm, "args": passThrough}
	var totals, inits, opens, renders []float64
	var rss []int64
	var errs []string
	for _, s := range samples {
		if s.exit != "" || !s.res.OK {
			errs = append(errs, fmt.Sprintf("exit=%q err=%q stderr=%q", s.exit, s.res.Err, s.stderr))
			continue
		}
		totals = append(totals, s.res.TotalMs)
		inits = append(inits, s.res.InitMs)
		opens = append(opens, s.res.OpenMs)
		renders = append(renders, s.res.RenderMs)
		rss = append(rss, s.childRSS)
	}
	if len(errs) > 0 {
		summary["falhas"] = errs
	}
	if len(totals) > 0 {
		summary["mediana_total_ms"] = median(totals)
		summary["mediana_init_ms"] = median(inits)
		summary["mediana_open_ms"] = median(opens)
		summary["mediana_render_ms"] = median(renders)
		summary["amostras_total_ms"] = totals
		summary["rss_filho_bytes"] = rss
		summary["rss_max_bytes"] = maxI64(rss)
		summary["pages_done"] = samples[0].res.PagesDone
	}
	b, _ := json.MarshalIndent(summary, "", "  ")
	fmt.Println(string(b))
}

func median(v []float64) float64 {
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	return c[len(c)/2]
}

func maxI64(v []int64) int64 {
	var m int64
	for _, x := range v {
		m = max(m, x)
	}
	return m
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// cmdA1 cobre as três variantes da suposição A1 com o mesmo caminho de código.
func cmdA1(mode, path string) {
	type out struct {
		Mode     string `json:"mode"`
		FSConfig string `json:"fsconfig"`
		Open     string `json:"open_result"`
		Text2    string `json:"texto_pag2,omitempty"`
		Found    *bool  `json:"termo_encontrado,omitempty"`
	}
	o := out{Mode: mode}
	var fs wazero.FSConfig
	switch mode {
	case "ok", "neg":
		fs = wazero.NewFSConfig() // vazio, não-nil: nada montado
		o.FSConfig = "NewFSConfig() vazio"
	case "contra", "contra-real":
		fs = nil // o go-pdfium monta "/" quando nil
		o.FSConfig = "nil (go-pdfium monta /)"
	default:
		log.Fatalf("modo desconhecido: %s", mode)
	}
	ctx := context.Background()
	pool, err := webassembly.Init(webassembly.Config{MinIdle: 1, MaxIdle: 1, MaxTotal: 1, FSConfig: fs})
	must(err)
	defer pool.Close()
	inst, err := pool.GetInstance(30 * time.Second)
	must(err)
	defer inst.Close()
	_ = ctx

	var req *requests.OpenDocument
	switch mode {
	case "ok":
		f, size, err := openFile(inst, path)
		must(err)
		defer f.Close()
		req = &requests.OpenDocument{FileReader: f, FileReaderSize: size}
	default: // neg, contra usam o caminho de sistema; contra-real usa basic.pdf absoluto
		p := "/etc/hosts"
		if mode == "contra-real" {
			p = path
		}
		req = &requests.OpenDocument{FilePath: &p}
	}
	doc, err := inst.OpenDocument(req)
	if err != nil {
		o.Open = "ERRO: " + err.Error()
		emit(o)
		return
	}
	o.Open = "OK"
	txt, err := inst.GetPageText(&requests.GetPageText{Page: requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: 1}}})
	if err != nil {
		o.Text2 = "ERRO texto: " + err.Error()
	} else {
		o.Text2 = strings.TrimSpace(txt.Text)
		found := strings.Contains(txt.Text, "termo-conhecido")
		o.Found = &found
	}
	emit(o)
}

func emit(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

// ---- A2: exports e custom section `name` do pdfium.wasm -------------------

type symCount struct {
	Pattern   string `json:"padrao"`
	Sensitive int    `json:"exports_name_section_sensivel"`
	Insens    int    `json:"exports_name_section_insensivel"`
}

// readNameSection extrai nomes de função do custom section "name" (subseção 1).
// Parser mínimo de propósito: só o necessário para contar símbolos.
func readNameSection(data []byte) []string {
	var names []string
	i := 0
	uleb := func() uint32 {
		var r uint32
		var shift uint
		for {
			b := data[i]
			i++
			r |= uint32(b&0x7f) << shift
			if b&0x80 == 0 {
				return r
			}
			shift += 7
		}
	}
	for i < len(data) {
		id := data[i]
		i++
		size := int(uleb())
		end := i + size
		if id == 1 {
			count := uleb()
			for c := uint32(0); c < count; c++ {
				_ = uleb() // índice
				n := int(uleb())
				names = append(names, string(data[i:i+n]))
				i += n
			}
		}
		i = end
	}
	return names
}

func cmdWasm(path string) {
	raw, err := os.ReadFile(path)
	must(err)
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, baseRuntimeConfig())
	defer rt.Close(ctx)
	cm, err := rt.CompileModule(ctx, raw)
	must(err)

	exports := []string{}
	for name := range cm.ExportedFunctions() {
		exports = append(exports, name)
	}
	sort.Strings(exports)

	var nameFns []string
	var sections []map[string]any
	for _, cs := range cm.CustomSections() {
		sections = append(sections, map[string]any{"nome": cs.Name(), "bytes": len(cs.Data())})
		if cs.Name() == "name" {
			nameFns = readNameSection(cs.Data())
		}
	}

	patterns := []string{"FXJS_", "v8", "XFA"}
	var counts []symCount
	for _, p := range patterns {
		sc := symCount{Pattern: p}
		for _, n := range append(append([]string{}, exports...), nameFns...) {
			if strings.Contains(n, p) {
				sc.Sensitive++
			}
			if strings.Contains(strings.ToLower(n), strings.ToLower(p)) {
				sc.Insens++
			}
		}
		counts = append(counts, sc)
	}
	emit(map[string]any{
		"wasm_bytes":               len(raw),
		"exports":                  len(exports),
		"name_section_funcs":       len(nameFns),
		"custom_sections":          sections,
		"contagem":                 counts,
		"exports_amostra":          head(exports, 12),
		"name_amostra_fxjs_v8_xfa": filterContains(nameFns, []string{"FXJS_", "v8", "XFA", "xfa", "fxjs"}, 25),
	})
}

func head(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func filterContains(s []string, pats []string, n int) []string {
	var out []string
	for _, x := range s {
		for _, p := range pats {
			if strings.Contains(x, p) {
				out = append(out, x)
				break
			}
		}
		if len(out) >= n {
			break
		}
	}
	return out
}

// ---- A15: integridade do cache de compilação -------------------------------

func cmdCache(dir, file string) {
	type step struct {
		Etapa string `json:"etapa"`
		Res   runResult
	}
	var steps []step
	o := runOpts{file: file, dpi: 72, pages: "1", passes: 1, cacheDir: dir}
	steps = append(steps, step{"1 popula cache (limpo)", doRun(o)})

	// O wazero grava em subdiretório (wazero-<versão>-<arch>-<os>/), então caminha
	// recursivamente em vez de ler só o primeiro nível.
	var files []string
	must(filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, p)
		}
		return nil
	}))
	sort.Strings(files)
	summary := map[string]any{"arquivos_no_cache": len(files)}
	if len(files) == 0 {
		summary["aviso"] = "cache vazio: wazero não gravou arquivo; A15 = null"
		emit(map[string]any{"resumo": summary, "passos": steps})
		return
	}
	// Corrompe o maior arquivo: troca bytes do meio, sem mudar o tamanho.
	target := files[0]
	for _, f := range files {
		if st, _ := os.Stat(f); st != nil {
			if ts, _ := os.Stat(target); ts == nil || st.Size() > ts.Size() {
				target = f
			}
		}
	}
	summary["alvo_corrompido"] = filepath.Base(target)
	orig, err := os.ReadFile(target)
	must(err)
	summary["tamanho_bytes"] = len(orig)
	bad := append([]byte(nil), orig...)
	for i := len(bad) / 2; i < len(bad)/2+64 && i < len(bad); i++ {
		bad[i] ^= 0xFF
	}
	must(os.WriteFile(target, bad, 0o600))

	steps = append(steps, step{"2 reexecuta com cache corrompido", doRun(o)})

	// Terceira rodada: truncado. Mesma pergunta, outro modo de corrupção.
	must(os.WriteFile(target, orig[:len(orig)/3], 0o600))
	steps = append(steps, step{"3 reexecuta com cache truncado", doRun(o)})

	// Restaura o original e confirma que volta a funcionar.
	must(os.WriteFile(target, orig, 0o600))
	steps = append(steps, step{"4 restaura original", doRun(o)})
	emit(map[string]any{"resumo": summary, "passos": steps})
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "uso: probe a1|run|bench|wasm|cache ...")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "a1":
		cmdA1(os.Args[2], os.Args[3])
	case "run":
		cmdRun(os.Args[2:])
	case "bench":
		cmdBench(os.Args[2:])
	case "wasm":
		cmdWasm(os.Args[2])
	case "cache":
		cmdCache(os.Args[2], os.Args[3])
	default:
		must(errors.New("subcomando desconhecido: " + os.Args[1]))
	}
	_ = io.EOF
	_ = binary.LittleEndian
}

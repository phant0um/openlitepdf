// Plano B da F3: PDFium nativo via cgo, modo multi-threaded (go-pdfium).
//
// O mesmo binário serve de CLI e de worker. O go-plugin do multi_threaded
// relança o próprio executável com o argumento "worker" e o PDFium roda nesse
// processo filho. Por isso o RSS do worker precisa ser lido à parte (ver doRun).
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/klippa-app/go-pdfium/multi_threaded"
	"github.com/klippa-app/go-pdfium/multi_threaded/worker"
	"github.com/klippa-app/go-pdfium/requests"
)

type runResult struct {
	OK             bool    `json:"ok"`
	Err            string  `json:"err,omitempty"`
	Pages          int     `json:"pages"`
	InitMs         float64 `json:"init_ms"`
	OpenMs         float64 `json:"open_ms"`
	RenderMs       float64 `json:"render_ms"`
	TotalMs        float64 `json:"total_ms"`
	MainRSSBytes   int64   `json:"main_rss_bytes"`
	WorkerRSSBytes int64   `json:"worker_rss_bytes"`
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000.0 }

// selfRSS devolve o pico do processo atual. No macOS ru_maxrss está em bytes
// (no Linux em KB); este spike roda só no Mac.
func selfRSS() int64 {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return -1
	}
	return int64(ru.Maxrss)
}

// childRSS é o fallback: maior pico entre filhos já colhidos (RUSAGE_CHILDREN).
// Não é a leitura principal porque, se o worker ainda não foi colhido, o kernel
// não o contabiliza aqui e o valor sai 0 (foi o que o primeiro smoke mostrou).
func childRSS() int64 {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_CHILDREN, &ru); err != nil {
		return -1
	}
	return int64(ru.Maxrss)
}

// childPIDs lista os filhos diretos deste processo (o worker do go-plugin).
// Usa pgrep porque não há API de Go para listar filhos no macOS.
func childPIDs() []int {
	out, err := exec.Command("pgrep", "-P", fmt.Sprint(os.Getpid())).Output()
	if err != nil {
		return nil
	}
	var pids []int
	for _, f := range strings.Fields(string(out)) {
		var p int
		if _, err := fmt.Sscan(f, &p); err == nil && p > 0 {
			pids = append(pids, p)
		}
	}
	return pids
}

// reapWorkerRSS espera cada worker e lê o pico dele via wait4 (ru_maxrss é
// high-water mark, então o valor na colheita é o pico da vida do processo).
// Se o go-plugin já colheu o filho (ECHILD), cai no RUSAGE_CHILDREN.
// Passado o prazo de 5 s, mata com SIGKILL: o medido é o pico, não a saída limpa.
func reapWorkerRSS(pids []int) int64 {
	if len(pids) == 0 {
		return childRSS()
	}
	var peak int64
	for _, pid := range pids {
		var ws syscall.WaitStatus
		var ru syscall.Rusage
		deadline := time.Now().Add(5 * time.Second)
		for {
			wpid, err := syscall.Wait4(pid, &ws, syscall.WNOHANG, &ru)
			if err != nil {
				return childRSS()
			}
			if wpid == pid {
				break
			}
			if time.Now().After(deadline) {
				syscall.Kill(pid, syscall.SIGKILL)
				syscall.Wait4(pid, &ws, 0, &ru)
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if int64(ru.Maxrss) > peak {
			peak = int64(ru.Maxrss)
		}
	}
	return peak
}

// doRun mede uma execução completa: sobe o pool, abre por bytes, renderiza
// as páginas pedidas e fecha. Init = pool + GetInstance (inclui spawn do worker
// e carga da lib), igual à definição de init do probe WASM.
func doRun(file, pages string, dpi int) (res runResult) {
	defer func() {
		if r := recover(); r != nil {
			res.OK = false
			res.Err = fmt.Sprintf("panic: %v", r)
		}
	}()

	exe, err := os.Executable()
	if err != nil {
		res.Err = "executable: " + err.Error()
		return res
	}

	t0 := time.Now()
	pool := multi_threaded.Init(multi_threaded.Config{
		MinIdle:  1,
		MaxIdle:  1,
		MaxTotal: 1,
		Command: multi_threaded.Command{
			// BinPath absoluto: o go-plugin relança este mesmo binário com "worker".
			BinPath: exe,
			Args:    []string{"worker"},
		},
	})
	inst, err := pool.GetInstance(30 * time.Second)
	if err != nil {
		res.Err = "getinstance: " + err.Error()
		return res
	}
	res.InitMs = ms(time.Since(t0))

	// Lê o arquivo inteiro e passa por bytes (File), não por FileReader:
	// é o caminho que o spike WASM usa no `run` com OpenDocument.
	pdfBytes, err := os.ReadFile(file)
	if err != nil {
		res.Err = "file: " + err.Error()
		return res
	}

	t1 := time.Now()
	doc, err := inst.OpenDocument(&requests.OpenDocument{File: &pdfBytes})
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
	if pages == "all" {
		idx = idx[:0]
		for i := 0; i < pc.PageCount; i++ {
			idx = append(idx, i)
		}
	}
	res.Pages = len(idx)

	t2 := time.Now()
	for _, i := range idx {
		r, err := inst.RenderPageInDPI(&requests.RenderPageInDPI{
			Page: requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i}},
			DPI:  dpi,
		})
		if err != nil {
			res.Err = fmt.Sprintf("render p%d: %v", i, err)
			return res
		}
		// CleanupFunc libera o bitmap nativo; sem ele o RSS do worker cresce à toa.
		if r.CleanupFunc != nil {
			r.CleanupFunc()
		}
	}
	res.RenderMs = ms(time.Since(t2))
	res.TotalMs = ms(time.Since(t0))

	// Captura o PID do worker ANTES de fechar: depois do Close ele não aparece
	// mais como filho direto de forma confiável. Só o pid dele serve para wait4.
	workers := childPIDs()
	inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	inst.Close()
	pool.Close()

	res.MainRSSBytes = selfRSS()
	res.WorkerRSSBytes = reapWorkerRSS(workers)
	res.OK = true
	return res
}

func cmdRun(args []string) {
	file, pages, dpi := parseFlags(args)
	res := doRun(file, pages, dpi)
	// Prefixo: o go-plugin escreve os próprios logs no stdout deste processo,
	// então o bench não pode assumir que o JSON é a saída inteira.
	b, _ := json.Marshal(res)
	fmt.Println(resultPrefix + string(b))
}

const resultPrefix = "RESULT "

// parseResult acha a última linha com o prefixo e ignora os logs do go-plugin.
func parseResult(out []byte) (runResult, error) {
	var res runResult
	var found string
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, resultPrefix) {
			found = strings.TrimPrefix(line, resultPrefix)
		}
	}
	if found == "" {
		return res, fmt.Errorf("sem linha RESULT no stdout")
	}
	return res, json.Unmarshal([]byte(found), &res)
}

// cmdBench roda `run` como subprocesso, descarta `warm` amostras e reporta
// medianas. RSS é lido do JSON do próprio run (main e worker), e o ProcessState
// do filho entra como checagem cruzada do main.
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
	if err != nil {
		fmt.Println(`{"ok":false,"err":"executable"}`)
		return
	}

	type sample struct {
		res        runResult
		procRSS    int64
		exit       string
		stderrTail string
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
				s.procRSS = int64(ru.Maxrss)
			}
		}
		if runErr != nil {
			s.exit = runErr.Error()
		}
		s.stderrTail = tail(stderr.String(), 400)
		parsed, perr := parseResult(out)
		s.res = parsed
		if err := perr; err != nil && s.exit == "" {
			s.exit = "saida nao-JSON: " + err.Error()
		}
		if i >= warm {
			samples = append(samples, s)
		}
	}

	var totals, inits, opens, renders []float64
	var mainRSS, workerRSS, procRSS []float64
	var errs []string
	for _, s := range samples {
		if s.exit != "" || !s.res.OK {
			errs = append(errs, fmt.Sprintf("exit=%q err=%q stderr=%q", s.exit, s.res.Err, s.stderrTail))
			continue
		}
		totals = append(totals, s.res.TotalMs)
		inits = append(inits, s.res.InitMs)
		opens = append(opens, s.res.OpenMs)
		renders = append(renders, s.res.RenderMs)
		mainRSS = append(mainRSS, float64(s.res.MainRSSBytes))
		workerRSS = append(workerRSS, float64(s.res.WorkerRSSBytes))
		procRSS = append(procRSS, float64(s.procRSS))
	}

	summary := map[string]any{
		"n": n, "warm": warm, "args": passThrough,
		"ok_samples": len(totals),
	}
	if len(totals) > 0 {
		summary["init_ms_median"] = median(inits)
		summary["open_ms_median"] = median(opens)
		summary["render_ms_median"] = median(renders)
		summary["total_ms_median"] = median(totals)
		summary["main_rss_mb_median"] = median(mainRSS) / (1 << 20)
		summary["main_rss_mb_max"] = maxOf(mainRSS) / (1 << 20)
		summary["worker_rss_mb_median"] = median(workerRSS) / (1 << 20)
		summary["worker_rss_mb_max"] = maxOf(workerRSS) / (1 << 20)
		summary["proc_rss_mb_check_max"] = maxOf(procRSS) / (1 << 20)
	}
	if len(errs) > 0 {
		summary["falhas"] = errs
	}
	json.NewEncoder(os.Stdout).Encode(summary)
}

func parseFlags(args []string) (file, pages string, dpi int) {
	pages, dpi = "1", 144
	for i := 0; i+1 < len(args); i += 2 {
		switch args[i] {
		case "--file":
			file = args[i+1]
		case "--pages":
			pages = args[i+1]
		case "--dpi":
			fmt.Sscan(args[i+1], &dpi)
		}
	}
	return
}

func median(v []float64) float64 {
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	if len(c) == 0 {
		return 0
	}
	if len(c)%2 == 1 {
		return c[len(c)/2]
	}
	return (c[len(c)/2-1] + c[len(c)/2]) / 2
}

func maxOf(v []float64) float64 {
	m := 0.0
	for _, x := range v {
		if x > m {
			m = x
		}
	}
	return m
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "worker" {
		// Processo filho: serve o PDFium via go-plugin e termina quando o pai fecha o pool.
		worker.StartWorker(nil)
		return
	}
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "uso: engine-cgo run|bench [flags]")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "run":
		cmdRun(os.Args[2:])
	case "bench":
		cmdBench(os.Args[2:])
	default:
		fmt.Fprintln(os.Stderr, "subcomando desconhecido:", os.Args[1])
		os.Exit(2)
	}
}

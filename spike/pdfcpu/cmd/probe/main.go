// probe mede as suposições do spike F3 sobre pdfcpu v0.16.4 e go-pdfium WASM.
// Descartável: existe só para produzir números. A decisão fica no ADR/spec.
//
// Subcomandos (cada um imprime JSON numa linha; erro do pdfcpu é dado, exit 0):
//
//	annot <in.pdf> <out.pdf>                 A8: anotações incrementais + leitura por PDFium
//	worker <in.pdf> [--cap-mb N] [--timeout D]  A7: pai mede RSS do filho child-parse
//	child-parse <in.pdf>                     leitura completa pelo pdfcpu; exit 0 ok, 1 rejeitado
//	ctx <in.pdf> [--cancel-ms N]             A12: cancelamento por contexto
//	extref <in.pdf> [--plant]                A13 + AC6.8: sandbox-exec + log show
//	extref-inner <in.pdf> [--plant]         (uso interno, executado sob sandbox)
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/color"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"github.com/tetratelabs/wazero"
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(2)
	}
}

func emit(v any) {
	b, err := json.Marshal(v)
	must(err)
	fmt.Println(string(b))
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// splitPos separa o argumento posicional do resto. Go flag para no primeiro
// não-flag, então `probe ctx in.pdf --cancel-ms 50` precisa desta troca.
func splitPos(args []string) (string, []string) {
	if len(args) == 0 {
		return "", nil
	}
	return args[0], args[1:]
}

// openPdfium abre o documento no WASM com FSConfig vazio (nada montado).
// Cada chamada cria um pool novo: custo alto, mas isolado por subcomando.
func openPdfium(path string) (pdfium.Pool, pdfium.Pdfium, references.FPDF_DOCUMENT, error) {
	var none references.FPDF_DOCUMENT // zero value: o caller só usa doc quando err == nil
	pool, err := webassembly.Init(webassembly.Config{
		MinIdle:  1,
		MaxIdle:  1,
		MaxTotal: 1,
		FSConfig: wazero.NewFSConfig(),
	})
	if err != nil {
		return nil, nil, none, err
	}
	inst, err := pool.GetInstance(30 * time.Second)
	if err != nil {
		pool.Close()
		return nil, nil, none, err
	}
	// Lê o arquivo inteiro para memória. Antes passava um *os.File e fechava com
	// defer: o PDFium carrega páginas de forma preguiçosa, então FPDF_LoadPage
	// rodava com o handle já fechado e falhava com erro 6 (FPDF_ERR_PAGE).
	data, err := os.ReadFile(path)
	if err != nil {
		pool.Close()
		return nil, nil, none, err
	}
	doc, err := inst.OpenDocument(&requests.OpenDocument{File: &data})
	if err != nil {
		pool.Close()
		return nil, nil, none, err
	}
	return pool, inst, doc.Document, nil
}

// pdfiumAnnots conta anotações e lista subtipos da página 1 (índice 0).
// Usa Page.ByIndex, o mesmo caminho dos testes do próprio go-pdfium
// (shared_tests/fpdf_annot.go). Não chama FPDF_LoadPage à mão: ByIndex já carrega.
func pdfiumAnnots(path string) (count int, subtypes []int, err error) {
	pool, inst, doc, err := openPdfium(path)
	if err != nil {
		return 0, nil, err
	}
	defer pool.Close()
	page := requests.Page{ByIndex: &requests.PageByIndex{Document: doc, Index: 0}}
	c, err := inst.FPDFPage_GetAnnotCount(&requests.FPDFPage_GetAnnotCount{Page: page})
	if err != nil {
		return 0, nil, fmt.Errorf("annotcount: %w", err)
	}
	for i := 0; i < c.Count; i++ {
		a, err := inst.FPDFPage_GetAnnot(&requests.FPDFPage_GetAnnot{Page: page, Index: i})
		if err != nil {
			return c.Count, subtypes, fmt.Errorf("getannot[%d]: %w", i, err)
		}
		st, err := inst.FPDFAnnot_GetSubtype(&requests.FPDFAnnot_GetSubtype{Annotation: a.Annotation})
		if err != nil {
			return c.Count, subtypes, err
		}
		subtypes = append(subtypes, int(st.Subtype))
		_, _ = inst.FPDFPage_CloseAnnot(&requests.FPDFPage_CloseAnnot{Annotation: a.Annotation})
	}
	return c.Count, subtypes, nil
}

// ---------------------------------------------------------------- annot (A8)

func cmdAnnot(args []string) {
	if len(args) != 2 {
		log.Fatalf("uso: annot <in.pdf> <out.pdf>")
	}
	in, out := args[0], args[1]
	orig, err := os.ReadFile(in)
	must(err)
	must(os.WriteFile(out, orig, 0o644))

	type res struct {
		Cmd          string            `json:"cmd"`
		PrefixOK     bool              `json:"prefix_bytes_ok"`
		EOFBefore    int               `json:"eof_before"`
		EOFAfter     int               `json:"eof_after"`
		AddErrs      map[string]string `json:"add_errors"`
		PdfcpuTypes  map[string]int    `json:"pdfcpu_annots"`
		PdfiumCount  int               `json:"pdfium_annots"`
		PdfiumSubs   []int             `json:"pdfium_subtypes"`
		PdfiumErr    string            `json:"pdfium_err,omitempty"`
		SubtypeNotes string            `json:"subtype_legend"`
	}
	r := res{Cmd: "annot", AddErrs: map[string]string{}, PdfcpuTypes: map[string]int{},
		SubtypeNotes: "FPDF_ANNOT_SUBTYPE: 1=TEXT 9=HIGHLIGHT 10=UNDERLINE (enum do PDFium, fpdf_annot.h)"}

	rws, err := os.OpenFile(out, os.O_RDWR, 0)
	must(err)
	defer rws.Close()

	conf := model.NewDefaultConfiguration()
	// Quad do highlight/underline: dois segmentos de 128 pt na pág. 1.
	quad := types.QuadPoints{types.QuadLiteral{
		P1: types.Point{X: 72, Y: 700}, P2: types.Point{X: 200, Y: 700},
		P3: types.Point{X: 72, Y: 688}, P4: types.Point{X: 200, Y: 688},
	}}
	rect := types.Rectangle{LL: types.Point{X: 72, Y: 688}, UR: types.Point{X: 200, Y: 700}}
	yellow := &color.SimpleColor{R: 1, G: 1, B: 0}

	hl := model.NewHighlightAnnotation(rect, 0, "hl", "a1", "D:20261117000000Z",
		model.AnnPrint, yellow, 0, 0, 1, "t", nil, nil, "", "", quad)
	ul := model.NewUnderlineAnnotation(rect, 0, "ul", "a2", "D:20261117000000Z",
		model.AnnPrint, yellow, 0, 0, 1, "t", nil, nil, "", "", quad)
	note := model.NewTextAnnotation(types.Rectangle{LL: types.Point{X: 300, Y: 700}, UR: types.Point{X: 320, Y: 720}},
		0, "nota", "a3", "D:20261117000000Z", model.AnnPrint, yellow, "t", nil, nil, "", "",
		0, 0, 1, false, "Note")

	// Três chamadas separadas: cada AddAnnotationsAsIncrement gera um incremento
	// próprio. É o caso de uso que o spike mede (o pedido era um incremento por
	// anotação, não um lote).
	ctx := context.Background()
	for name, ar := range map[string]model.AnnotationRenderer{"highlight": hl, "underline": ul, "text": note} {
		if _, err := rws.Seek(0, io.SeekEnd); err != nil {
			r.AddErrs[name] = "seek: " + err.Error()
			continue
		}
		if err := api.AddAnnotationsAsIncrement(ctx, rws, []string{"1"}, ar, conf); err != nil {
			r.AddErrs[name] = err.Error()
		}
	}
	rws.Close()

	after, err := os.ReadFile(out)
	must(err)
	// Comparação de bytes do arquivo inteiro: prova que o pdfcpu não reescreveu
	// nenhum byte original, só anexou incrementos.
	r.PrefixOK = bytes.HasPrefix(after, orig)
	r.EOFBefore = bytes.Count(orig, []byte("%%EOF"))
	r.EOFAfter = bytes.Count(after, []byte("%%EOF"))

	rd, err := os.Open(out)
	must(err)
	pg, err := api.Annotations(ctx, rd, []string{"1"}, nil)
	rd.Close()
	if err != nil {
		r.AddErrs["list"] = err.Error()
	}
	for _, pa := range pg {
		for typ, a := range pa {
			n := 0
			if a.IndRefs != nil {
				n = len(*a.IndRefs)
			}
			r.PdfcpuTypes[fmt.Sprint(typ)] += n
		}
	}

	r.PdfiumCount, r.PdfiumSubs, err = pdfiumAnnots(out)
	r.PdfiumErr = errStr(err)
	emit(r)
}

// ---------------------------------------------------------- child-parse (A7)

// cmdChildParse é o trabalho medido pelo worker: leitura completa + validação.
// Saída 0 = aceito, 1 = rejeitado pelo pdfcpu (dado, não crash). Crash é o
// processo morrer por sinal ou sair com código fora de {0,1}.
func cmdChildParse(args []string) {
	in, _ := splitPos(args)
	if in == "" {
		log.Fatal("uso: child-parse <in.pdf>")
	}
	ok, err := parseFull(context.Background(), in)
	if err != nil {
		emit(map[string]any{"cmd": "child-parse", "ok": false, "err": err.Error()})
		os.Exit(1)
	}
	emit(map[string]any{"cmd": "child-parse", "ok": ok})
	os.Exit(0)
}

// parseFull = ReadContext + ValidateContext, o mesmo caminho que `pdfcpu validate`.
func parseFull(c context.Context, path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	conf := model.NewDefaultConfiguration()
	ctx, err := api.ReadContext(c, f, conf)
	if err != nil {
		return false, err
	}
	if err := api.ValidateContext(c, ctx); err != nil {
		return false, err
	}
	return true, nil
}

// ------------------------------------------------------------- worker (A7)

func readRSSKB(pid int) (int64, bool) {
	out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func cmdWorker(args []string) {
	in, rest := splitPos(args)
	fs := flag.NewFlagSet("worker", flag.ExitOnError)
	capMB := fs.Int("cap-mb", 1024, "teto de RSS do filho em MB")
	timeout := fs.Duration("timeout", 5*time.Second, "tempo máximo do filho")
	_ = fs.Parse(rest)
	if in == "" {
		log.Fatal("uso: worker <in.pdf> [--cap-mb N] [--timeout D]")
	}

	self, err := os.Executable()
	must(err)
	cmd := exec.Command(self, "child-parse", in)
	cmd.Env = append(os.Environ(), "GOMEMLIMIT=256MiB")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = io.Discard

	start := time.Now()
	must(cmd.Start())
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	var peakKB int64
	reason := ""
	// 10 ms: filho de vida curta some entre amostras de 50 ms. O pico real vem de
	// ru_maxrss abaixo; a amostragem só serve para matar o filho ao passar do teto.
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	deadline := time.NewTimer(*timeout)
	defer deadline.Stop()

	var waitErr error
loop:
	for {
		select {
		case waitErr = <-done:
			break loop
		case <-tick.C:
			if kb, ok := readRSSKB(cmd.Process.Pid); ok && kb > peakKB {
				peakKB = kb
				if kb*1024 > int64(*capMB)<<20 {
					_ = cmd.Process.Kill()
					reason = "killed-rss"
					waitErr = <-done
					break loop
				}
			}
		case <-deadline.C:
			_ = cmd.Process.Kill()
			reason = "killed-timeout"
			waitErr = <-done
			break loop
		}
	}
	elapsed := time.Since(start)

	childStatus := "accepted"
	if reason == "" {
		var exitErr *exec.ExitError
		switch {
		case waitErr == nil:
			reason = "ok"
		case errors.As(waitErr, &exitErr) && exitErr.ExitCode() == 1:
			reason = "ok"
			childStatus = "rejected"
		default:
			reason = "crash"
		}
	}

	// ru_maxrss do filho: pico real do processo, inclusive em filho que termina
	// antes da próxima amostra. macOS reporta em bytes; Linux em KB.
	var maxrssMB float64
	if ps := cmd.ProcessState; ps != nil {
		if ru, ok := ps.SysUsage().(*syscall.Rusage); ok {
			if runtime.GOOS == "darwin" {
				maxrssMB = float64(ru.Maxrss) / (1 << 20)
			} else {
				maxrssMB = float64(ru.Maxrss) / 1024.0
			}
		}
	}

	emit(map[string]any{
		"cmd":            "worker",
		"ru_maxrss_mb":   maxrssMB,
		"reason":         reason,
		"child_status":   childStatus,
		"peak_rss_mb":    float64(peakKB) / 1024.0,
		"elapsed_ms":     float64(elapsed.Microseconds()) / 1000.0,
		"cap_mb":         *capMB,
		"timeout_s":      timeout.Seconds(),
		"child_err_tail": tail(stderr.String(), 300),
		"rss_note":       "peak_rss_mb = amostragem ps a cada 10 ms (subestima filho curto); ru_maxrss_mb = pico do kernel (fonte primária)",
	})
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// ---------------------------------------------------------------- ctx (A12)

func cmdCtx(args []string) {
	in, rest := splitPos(args)
	fs := flag.NewFlagSet("ctx", flag.ExitOnError)
	cancelMs := fs.Int("cancel-ms", 0, "cancela o contexto após N ms; 0 = só medição completa")
	_ = fs.Parse(rest)
	if in == "" {
		log.Fatal("uso: ctx <in.pdf> [--cancel-ms N]")
	}

	t0 := time.Now()
	_, fullErr := parseFull(context.Background(), in)
	fullMs := float64(time.Since(t0).Microseconds()) / 1000.0

	out := map[string]any{
		"cmd":       "ctx",
		"full_ms":   fullMs,
		"full_err":  errStr(fullErr),
		"cancel_ms": *cancelMs,
	}
	if *cancelMs > 0 {
		c, cancel := context.WithTimeout(context.Background(), time.Duration(*cancelMs)*time.Millisecond)
		defer cancel()
		t1 := time.Now()
		_, cErr := parseFull(c, in)
		cElapsed := float64(time.Since(t1).Microseconds()) / 1000.0
		deadline := errors.Is(cErr, context.DeadlineExceeded) || strings.Contains(errStr(cErr), "deadline exceeded")
		out["cancel_elapsed_ms"] = cElapsed
		out["cancel_err"] = errStr(cErr)
		out["deadline_exceeded"] = deadline
		// Retornou antes do fim sem cancelamento = o cancelamento de fato cortou o parse.
		out["returned_before_full_end"] = deadline && cElapsed < fullMs
	}
	emit(out)
}

// ------------------------------------------------------------ extref (A13)

const extrefTarget = "/tmp/olp-extref-target.pdf"

// Alvos do extref.pdf que, se lidos, contam como achado (GoToR, Launch, URI).
var externalTargets = []string{"olp-extref-target.pdf", "/usr/bin/true", "/etc/hosts"}

// sandboxProfile: (allow default) + deny de LEITURA DE CONTEÚDO (file-read-data)
// fora da allowlist, com SIGKILL. file-read* inteiro mata o runtime no stat de
// componentes de caminho; metadata (stat) fica fora do alcance deste probe.
// A lista
// foi descoberta por bisseção contra o log do sandboxd; o runtime Go só precisa
// do próprio binário, do dyld/libs do sistema e da raiz. Nada de /tmp inteiro:
// o alvo do GoToR mora em /tmp e precisa continuar negado. O diretório de
// trabalho (cópia da entrada) é subpath próprio.
func sandboxProfile(self, work string) string {
	return fmt.Sprintf(`(version 1)
(allow default)
(deny file-read-data (with send-signal SIGKILL)
  (require-not
    (require-any
      (literal "%s")
      (subpath "%s")
      (subpath "/usr/lib")
      (subpath "/System/Library/Frameworks")
      (subpath "/System/Library/PrivateFrameworks")
      (subpath "/System/Volumes/Preboot/Cryptexes")
      (subpath "/private/var/db")
      (subpath "/private/var/folders")
      (subpath "/dev")
      (literal "/")
    )
  )
)
`, self, work)
}

func cmdExtref(args []string) {
	in, rest := splitPos(args)
	fs := flag.NewFlagSet("extref", flag.ExitOnError)
	plant := fs.Bool("plant", false, "modo negativo: o probe abre /etc/hosts de propósito")
	_ = fs.Parse(rest)
	if in == "" {
		log.Fatal("uso: extref <in.pdf> [--plant]")
	}
	absIn, err := filepath.Abs(in)
	must(err)
	self, err := os.Executable()
	must(err)
	self, err = filepath.EvalSymlinks(self)
	must(err)

	// Alvo do GoToR existe de verdade: se o pdfcpu/PDFium o abrir, o log mostra.
	src, err := os.ReadFile(absIn)
	must(err)
	must(os.WriteFile(extrefTarget, src, 0o644))
	// Cópia da entrada em diretório exclusivo, fora de /tmp "solto".
	work, err := os.MkdirTemp("/private/tmp", "olp-work-")
	must(err)
	defer os.RemoveAll(work)
	workIn := filepath.Join(work, "in.pdf")
	must(os.WriteFile(workIn, src, 0o644))

	profile := sandboxProfile(self, work)
	childArgs := []string{"-p", profile, self, "extref-inner", workIn}
	if *plant {
		childArgs = append(childArgs, "--plant")
	}
	start := time.Now()
	cmd := exec.Command("sandbox-exec", childArgs...)
	cmd.Dir = "/" // o runtime faz stat do cwd; "/" está na allowlist
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	must(cmd.Start())
	pid := cmd.Process.Pid // sandbox-exec faz exec: o PID é o do filho
	runErr := cmd.Wait()
	childMs := float64(time.Since(start).Microseconds()) / 1000.0

	// Detecção sem root: o perfil mata o filho com SIGKILL no primeiro read fora
	// da allowlist. O log do sandbox não serve (deny não aparece em `log show`
	// sem root, medido em 2026-11-17); o sinal é síncrono e não depende de log.
	killed := false
	if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() && ws.Signal() == syscall.SIGKILL {
		killed = true
	}
	out := map[string]any{
		"cmd":                 "extref",
		"plant":               *plant,
		"pid":                 pid,
		"child_ms":            childMs,
		"child_exit_err":      errStr(runErr),
		"child_out":           strings.TrimSpace(stdout.String()),
		"child_err_tail":      tail(stderr.String(), 400),
		"killed_by_sandbox":   killed,
		"verdict":             verdict(killed, *plant, strings.TrimSpace(stdout.String()) != ""),
		"sandbox_profile_out": profile,
	}
	emit(out)
}

// verdict: PASS_CLEAN (terminou com saída, sem SIGKILL), VIOLATION (SIGKILL =
// leitura fora da allowlist) ou PLANT_DETECTED / FAIL_plant_not_detected.
func verdict(killed, plant, hasOut bool) string {
	switch {
	case plant && killed:
		return "PLANT_DETECTED(ok)"
	case plant:
		return "FAIL_plant_not_detected"
	case killed:
		return "VIOLATION_DETECTED"
	case hasOut:
		return "PASS_CLEAN"
	}
	return "INVALID_no_output"
}

// extrefInner roda sob sandbox: pdfcpu (parse+validate), PDFium (render pág. 1
// com anotações), pdfcpu AddAnnotationsAsIncrement e (opcional) leitura plantada.
func cmdExtrefInner(args []string) {
	in, rest := splitPos(args)
	plant := len(rest) > 0 && rest[len(rest)-1] == "--plant"
	res := map[string]any{"cmd": "extref-inner"}
	// pdfcpu, por padrão, lê/cria ~/Library/Application Support/pdfcpu/config.yml
	// em NewDefaultConfiguration e dá fault.Fail (panic) se não consegue. Achado
	// A13: é leitura fora da entrada. Em produção o worker deve desligar isso.
	model.ConfigPath = "disable"

	ok, err := parseFull(context.Background(), in)
	res["pdfcpu_ok"] = ok
	res["pdfcpu_err"] = errStr(err)

	pool, inst, doc, err := openPdfium(in)
	if err != nil {
		res["pdfium_err"] = err.Error()
	} else {
		page := requests.Page{ByIndex: &requests.PageByIndex{Document: doc, Index: 0}}
		_, rerr := inst.RenderPageInDPI(&requests.RenderPageInDPI{Page: page, DPI: 72,
			RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT})
		res["pdfium_render_err"] = errStr(rerr)
		pool.Close()
	}

	// pdfcpu escreve incremento sobre a cópia (mesmo diretório permitido).
	out := filepath.Join(filepath.Dir(in), "out.pdf")
	data, rerr := os.ReadFile(in)
	if rerr == nil {
		rerr = os.WriteFile(out, data, 0o644)
	}
	if rerr == nil {
		rws, oerr := os.OpenFile(out, os.O_RDWR, 0)
		if oerr == nil {
			_, _ = rws.Seek(0, io.SeekEnd)
			note := model.NewTextAnnotation(types.Rectangle{LL: types.Point{X: 300, Y: 700}, UR: types.Point{X: 320, Y: 720}},
				0, "nota", "a3", "D:20261117000000Z", model.AnnPrint, &color.SimpleColor{R: 1, G: 1, B: 0}, "t", nil, nil, "", "",
				0, 0, 1, false, "Note")
			oerr = api.AddAnnotationsAsIncrement(context.Background(), rws, []string{"1"}, note, model.NewDefaultConfiguration())
			rws.Close()
		}
		rerr = oerr
	}
	res["pdfcpu_increment_err"] = errStr(rerr)

	if plant {
		// Negativo plantado: leitura proposital fora do allow. Se o sandbox não
		// negar/reportar isto, o gate AC6.8 está quebrado.
		// SIGKILL do perfil mata o processo aqui; a linha seguinte só roda se o sandbox falhar.
		_, perr := os.ReadFile("/etc/hosts")
		res["plant_read_err"] = errStr(perr)
	}
	emit(res)
}

// ------------------------------------------------------------------- main

func main() {
	if len(os.Args) < 2 {
		log.Fatal("uso: probe <annot|worker|child-parse|ctx|extref> ...")
	}
	sub, args := os.Args[1], os.Args[2:]
	switch sub {
	case "annot":
		cmdAnnot(args)
	case "worker":
		cmdWorker(args)
	case "child-parse":
		cmdChildParse(args)
	case "ctx":
		cmdCtx(args)
	case "extref":
		cmdExtref(args)
	case "pdfium-annots":
		// diagnóstico: só o lado PDFium, sem pdfcpu, para isolar o erro "incorrect page"
		c, st, err := pdfiumAnnots(args[0])
		pc := -1
		if pool, inst, doc, oerr := openPdfium(args[0]); oerr == nil {
			if r, perr := inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc}); perr == nil {
				pc = r.PageCount
			}
			pool.Close()
		}
		emit(map[string]any{"cmd": "pdfium-annots", "pages": pc, "count": c, "subtypes": st, "err": errStr(err)})
	case "extref-inner":
		cmdExtrefInner(args)
	default:
		log.Fatalf("subcomando desconhecido: %s", sub)
	}
}

// log é o logger mínimo: stdlib log daria prefixo com timestamp no JSON de saída.
var log = struct {
	Fatal  func(...any)
	Fatalf func(string, ...any)
}{
	Fatal:  func(v ...any) { fmt.Fprintln(os.Stderr, v...); os.Exit(2) },
	Fatalf: func(f string, v ...any) { fmt.Fprintf(os.Stderr, f+"\n", v...); os.Exit(2) },
}

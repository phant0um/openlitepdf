package cli

import (
	"context"
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"openlitepdf/internal/cache"
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine/pdfium"
	"openlitepdf/internal/store"
	"openlitepdf/internal/writer/sandbox"
)

// Caminhos de módulo das duas dependências que o doctor lê do BuildInfo. WHY o caminho do
// módulo e não o nome do pacote: BuildInfo.Deps indexa por módulo.
const (
	pathGoPdfium       = "github.com/klippa-app/go-pdfium"
	pathPdfcpu         = "github.com/pdfcpu/pdfcpu"
	versaoDesconhecida = "desconhecida"
)

// doctorDeps reúne o que o doctor consulta. WHY struct de funções: a produção liga as reais
// (doctorProd) e o teste unitário liga fakes. Assim o teste de motor falhando ou sandbox
// ausente não depende de máquina quebrada.
type doctorDeps struct {
	cacheDir   func() (string, error)
	inspect    func(dir string) cache.Status
	backupRoot func() (string, error)
	sandbox    func() (string, error)
	motor      func(ctx context.Context, cacheDir string, onRecover func(error)) error
	buildInfo  func() (*debug.BuildInfo, bool)
}

// doctorProd liga as dependências reais. Não tem seam de build: o teste de integração usa
// estas mesmas funções, e a troca de comportamento fica só no SetLstatForTest do cache.
func doctorProd() doctorDeps {
	return doctorDeps{
		cacheDir:   cache.DefaultDir,
		inspect:    cache.Inspect,
		backupRoot: store.DefaultRoot,
		sandbox:    sandbox.Available,
		motor:      checkMotor,
		buildInfo:  debug.ReadBuildInfo,
	}
}

// checkMotor sobe o PDFium e fecha sem abrir PDF. cacheDir só vem preenchido quando o cache já
// existe e passou no Inspect (decisão em montaRelatorio): então compilar nele é leitura e
// escrita no cache do app, que o AC7.5 permite, e o checksum inválido aparece de verdade. Sem
// cache, CacheDir vazio: New com cache chamaria Ensure e criaria a pasta, o que o AC7.5 proíbe.
func checkMotor(ctx context.Context, cacheDir string, onRecover func(error)) error {
	eng, err := pdfium.New(ctx, pdfium.Options{CacheDir: cacheDir, OnRecover: onRecover})
	if err != nil {
		return err
	}
	return eng.Close()
}

// doctorJSON é o relatório do --json. Cada campo tem a chave que a spec pede (AC7.1).
type doctorJSON struct {
	App         string      `json:"app"`
	GoPdfium    string      `json:"go_pdfium"`
	Pdfcpu      string      `json:"pdfcpu"`
	WasmLoaded  bool        `json:"wasm_loaded"`
	Cache       cacheJSON   `json:"cache"`
	Backup      backupJSON  `json:"backup"`
	Limits      limitsJSON  `json:"limits"`
	SandboxExec sandboxJSON `json:"sandbox_exec"`
}

type cacheJSON struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	// Perm sai vazio quando a pasta não existe: não há permissão para mostrar.
	Perm    string `json:"perm"`
	OK      bool   `json:"ok"`
	Problem string `json:"problem"`
	// Recovered é true quando o motor achou o cache corrompido, apagou e recompilou (AC7.3).
	// WHY exit 0 nesse caso: o app se recuperou sozinho, e o aviso vai no JSON e no texto.
	Recovered bool `json:"recovered"`
}

type backupJSON struct {
	Path string `json:"path"`
}

// limitsJSON leva os 5 tetos de domain/limits.go que o usuário vê nas mensagens de erro.
// Unidades no nome do campo: quem lê o JSON não precisa adivinhar bytes ou segundos.
type limitsJSON struct {
	MaxFileBytes       int64 `json:"max_file_bytes"`
	MaxPages           int   `json:"max_pages"`
	MaxRenderPixels    int64 `json:"max_render_pixels"`
	PageTimeoutSeconds int64 `json:"page_timeout_seconds"`
	EngineMemoryBytes  int64 `json:"engine_memory_bytes"`
}

type sandboxJSON struct {
	Path    string `json:"path"`
	Present bool   `json:"present"`
}

// doctorCommand monta o subcomando doctor. O relatório sai sempre, mesmo com problema (T040):
// o stdout recebe o JSON ou o texto, e o erro vai para o stderr pelo reportError do despacho.
func doctorCommand(d doctorDeps) Command {
	return Command{
		Name:  "doctor",
		Usage: "estado do sistema: versões, WASM, cache, backup, limites e sandbox-exec",
		Run: func(ctx context.Context, env Env, args []string) error {
			if len(args) != 0 {
				return usageError("doctor", "doctor não recebe argumentos: doctor [--json]")
			}
			rep, problema := montaRelatorio(ctx, d)
			if env.JSON {
				_ = env.WriteJSON(rep)
			} else {
				// WHY WriteOut e não fmt.Fprint: o caminho do cache vem do ambiente e pode
				// trazer caractere de controle; o texto passa pela sanitização como os outros comandos.
				env.WriteOut(relatorioTexto(rep))
			}
			return problema
		},
	}
}

// montaRelatorio junta os blocos e devolve o primeiro problema por prioridade. WHY a ordem
// cache, motor, backup, sandbox: o cache é do app e tem conserto imediato (exit 1); o sandbox
// é dependência do sistema (exit 3). O JSON mostra todos os problemas, só o stderr mostra um.
func montaRelatorio(ctx context.Context, d doctorDeps) (doctorJSON, error) {
	rep := doctorJSON{App: version, Limits: limitesAtuais()}

	bi, ok := d.buildInfo()
	rep.GoPdfium = versaoDe(bi, ok, pathGoPdfium)
	rep.Pdfcpu = versaoDe(bi, ok, pathPdfcpu)

	var cacheErr error
	// usoDir é o cache que o motor pode tocar. Só entra quando ele existe e passou no Inspect.
	// WHY: pasta ausente fica sem cache (não criar nada); pasta insegura não é usada (AC7.2).
	usoDir := ""
	dir, err := d.cacheDir()
	if err != nil {
		rep.Cache = cacheJSON{Problem: err.Error()}
		cacheErr = domain.UserError{
			Code:  "cache_insecure",
			Cause: "camada config: não localizei a pasta de cache: " + err.Error(),
			Next:  "Confira a pasta pessoal do usuário (HOME) e rode de novo.",
			Exit:  domain.ExitFail,
		}
	} else {
		st := d.inspect(dir)
		rep.Cache = cacheDe(st)
		cacheErr = erroDoCache(st)
		if st.Exists && st.Problem == "" {
			usoDir = dir
		}
	}

	// WHY o WASM roda sempre: é o único teste que mostra se o motor sobe nesta máquina.
	rep.WasmLoaded = true
	var recuperou error
	var motorErr error
	if err := d.motor(ctx, usoDir, func(c error) { recuperou = c }); err != nil {
		rep.WasmLoaded = false
		motorErr = domain.UserError{
			Code:  "engine_load",
			Cause: "o motor PDF (WASM) não carregou: " + err.Error(),
			Next:  "Rode de novo; se repetir, reinstale o binário.",
			Exit:  domain.ExitFail,
		}
	}

	// WHY o aviso não vira erro: a recuperação já aconteceu e o cache novo está no lugar. O doctor
	// só aponta o que houve, para o usuário saber que o cache estava corrompido.
	if recuperou != nil {
		rep.Cache.Recovered = true
		rep.Cache.OK = true
		rep.Cache.Problem = "checksum inválido; cache apagado e recompilado"
	}

	var backupErr error
	if raiz, err := d.backupRoot(); err != nil {
		backupErr = domain.UserError{
			Code:  "backup_root",
			Cause: "não localizei a pasta de backup: " + err.Error(),
			Next:  "Confira a pasta pessoal do usuário (HOME) e rode de novo.",
			Exit:  domain.ExitFail,
		}
	} else {
		rep.Backup = backupJSON{Path: raiz}
	}

	// WHY exit 3 e não 1: ADR 0006 (linha 15) manda o doctor mostrar a ausência do sandbox-exec,
	// e o catálogo marca ErrSandboxMissing como ExitDependency.
	var sandboxErr error
	sb, err := d.sandbox()
	rep.SandboxExec = sandboxJSON{Path: sb, Present: err == nil}
	if err != nil {
		sandboxErr = domain.UserError{
			Code:  "sandbox_missing",
			Cause: "dependência ausente: sandbox-exec não encontrado em " + sb + ".",
			Next:  "Leitura e busca continuam; o save precisa dele. Confira se o macOS tem /usr/bin/sandbox-exec.",
			Exit:  domain.ExitDependency,
		}
	}

	for _, e := range []error{cacheErr, motorErr, backupErr, sandboxErr} {
		if e != nil {
			return rep, e
		}
	}
	return rep, nil
}

// cacheDe converte o retrato do pacote cache para o JSON. OK é derivado do problema: pasta
// que não existe não é problema (o primeiro render cria).
func cacheDe(st cache.Status) cacheJSON {
	c := cacheJSON{Path: st.Path, Exists: st.Exists, OK: st.Problem == "", Problem: st.Problem}
	if st.Exists {
		c.Perm = fmt.Sprintf("%04o", st.Perm)
	}
	return c
}

// erroDoCache monta o erro de cache inseguro com a camada e o comando de correção (AC7.2).
// WHY dono antes de permissão: chmod não troca o dono, então dono alheio precisa de rm.
func erroDoCache(st cache.Status) error {
	if st.Problem == "" {
		return nil
	}
	next := fmt.Sprintf("Rode: chmod 700 %s", st.Path)
	if st.Exists && st.Owner != uint32(os.Getuid()) {
		next = fmt.Sprintf("Rode: rm -rf %s (o app recria a pasta com o seu usuário)", st.Path)
	}
	if !st.Exists {
		next = fmt.Sprintf("Confira a pasta %s e rode de novo.", st.Path)
	}
	return domain.UserError{
		Code:  "cache_insecure",
		Cause: "camada config: " + st.Problem + ".",
		Next:  next,
		Exit:  domain.ExitFail,
	}
}

// versaoDe lê a versão de uma dependência do BuildInfo. WHY BuildInfo e não string fixa: a
// constante mente quando o go.mod sobe. Quando o BuildInfo não traz a dependência (go test
// pode não trazer Deps), a resposta é "desconhecida" e não um chute. O teste cobre esse caminho.
func versaoDe(bi *debug.BuildInfo, ok bool, caminho string) string {
	if !ok || bi == nil {
		return versaoDesconhecida
	}
	for _, dep := range bi.Deps {
		if dep.Path != caminho {
			continue
		}
		// Replace troca a versão real (fork ou caminho local); a versão de quem está no go.mod não serve.
		if dep.Replace != nil {
			return dep.Replace.Version
		}
		return dep.Version
	}
	return versaoDesconhecida
}

// limitesAtuais lê os tetos de domain, a mesma fonte que as mensagens de erro usam. WHY os 5
// são os que aparecem nas mensagens ao usuário em domain/errors.go: tamanho, páginas, pixels,
// tempo de página e memória do motor.
func limitesAtuais() limitsJSON {
	return limitsJSON{
		MaxFileBytes:       domain.MaxFileBytes,
		MaxPages:           domain.MaxPages,
		MaxRenderPixels:    domain.MaxRenderPixels,
		PageTimeoutSeconds: int64(domain.PageTimeout / time.Second),
		EngineMemoryBytes:  domain.EngineMemoryBytes,
	}
}

// relatorioTexto monta a saída sem --json. Uma linha por bloco, para ler no terminal.
func relatorioTexto(r doctorJSON) string {
	var b strings.Builder
	fmt.Fprintf(&b, "app: %s\n", r.App)
	fmt.Fprintf(&b, "go-pdfium: %s\n", r.GoPdfium)
	fmt.Fprintf(&b, "pdfcpu: %s\n", r.Pdfcpu)
	fmt.Fprintf(&b, "wasm carregado: %s\n", simNao(r.WasmLoaded))
	fmt.Fprintf(&b, "cache: %s (%s)\n", r.Cache.Path, estadoCache(r.Cache))
	fmt.Fprintf(&b, "backup: %s\n", r.Backup.Path)
	fmt.Fprintf(&b, "limites: arquivo %d bytes, páginas %d, pixels %d, tempo por página %d s, memória do motor %d bytes\n",
		r.Limits.MaxFileBytes, r.Limits.MaxPages, r.Limits.MaxRenderPixels, r.Limits.PageTimeoutSeconds, r.Limits.EngineMemoryBytes)
	fmt.Fprintf(&b, "sandbox-exec: %s (%s)\n", r.SandboxExec.Path, simNao(r.SandboxExec.Present))
	return b.String()
}

func estadoCache(c cacheJSON) string {
	switch {
	case !c.Exists:
		return "ainda não criado"
	case c.Recovered:
		return "recompilado: " + c.Problem
	case c.OK:
		return "ok, permissão " + c.Perm
	default:
		return "problema: " + c.Problem
	}
}

func simNao(b bool) string {
	if b {
		return "sim"
	}
	return "não"
}

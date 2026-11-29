//go:build integration

// Prova de AC6.2: o motor não executa JavaScript. Duas partes.
//
//	(a) Inspeção estática do pdfium.wasm: nenhum export nem nome de função da custom
//	    section "name" traz símbolo de JS (FXJS_), de V8 ou de XFA, salvo os três
//	    FPDF_GetXFAPacket* que só leem o pacote bruto.
//	(b) Execução: abre js-action.pdf (OpenAction em JavaScript) com callbacks de form
//	    fill registrados, dispara as ações de documento e de página e renderiza. O
//	    contador de callbacks tem de ficar em 0.
//
// Adaptação: o plano pedia IPDF_JSPLATFORM (m_pJsPlatform). O go-pdfium v1.21.4 não expõe
// esse campo em FPDF_FORMFILLINFO, então a prova usa os FFI_* de UI (DoURIAction,
// ExecuteNamedAction, SetTextFieldFocus etc.). É isso que um JS dispararia para
// navegar ou alertar, então contar essas chamadas cobre o mesmo efeito observável.
//
// Negativo plantado: (c) roda o mesmo harness num PDF sintético com um campo de texto
// clicado. Se o harness não vir nenhum callback nesse caso, ele é cego e (b) passaria de
// graça. WHY não actions.pdf: sem IPDF_JSPLATFORM o PDFium não executa as ações de
// documento, de página nem de link (URI, GoTo), e o harness mediu 0 callbacks nelas. O
// único caminho que dispara callback sem JS é o widget (FFI_SetTextFieldFocus).
//
// Sob a tag integration porque (a) chama `go list` e (b) sobe o WASM. `make test` não
// deve depender do toolchain completo nem do wasm já baixado no cache do módulo.
package pdfium

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

// wasmReader lê o binário WASM com verificação de limites. WHY próprio e não
// encoding/binary: WASM usa LEB128 sem largura fixa, e a stdlib não tem leitor de LEB128
// sem dependência nova. Cada leitura confere o tamanho para um arquivo truncado virar
// erro e não panic.
type wasmReader struct {
	b []byte
	i int
}

func (r *wasmReader) byte1() (byte, error) {
	if r.i >= len(r.b) {
		return 0, errors.New("wasm truncado")
	}
	v := r.b[r.i]
	r.i++
	return v, nil
}

func (r *wasmReader) uleb() (uint64, error) {
	var v uint64
	var shift uint
	for {
		b, err := r.byte1()
		if err != nil {
			return 0, err
		}
		v |= uint64(b&0x7f) << shift
		if b&0x80 == 0 {
			return v, nil
		}
		shift += 7
		if shift >= 64 {
			return 0, errors.New("LEB128 longo demais")
		}
	}
}

// vec lê um vetor de bytes prefixado pelo tamanho (nome de export, nome de função).
func (r *wasmReader) vec() ([]byte, error) {
	n, err := r.uleb()
	if err != nil {
		return nil, err
	}
	if n > uint64(len(r.b)-r.i) {
		return nil, errors.New("vetor além do fim")
	}
	out := r.b[r.i : r.i+int(n)]
	r.i += int(n)
	return out, nil
}

// wasmSyms são os nomes que a checagem de AC6.2 precisa ver. hasName diz se a custom
// section "name" existe: no pdfium.wasm do go-pdfium v1.21.4 ela não existe (o binário
// vem sem custom sections), então a parte de nomes é vazia e a prova fica nos exports.
type wasmSyms struct {
	exports   []string
	nameFuncs []string
	hasName   bool
}

// readWasmSyms percorre as seções do módulo: id 7 é export, id 0 é custom. Só essas duas
// interessam. As demais seções são puladas pelo tamanho declarado no cabeçalho.
func readWasmSyms(raw []byte) (wasmSyms, error) {
	var s wasmSyms
	if len(raw) < 8 || string(raw[:4]) != "\x00asm" {
		return s, errors.New("não é WASM")
	}
	top := &wasmReader{b: raw, i: 8}
	for top.i < len(raw) {
		id, err := top.byte1()
		if err != nil {
			return s, err
		}
		size, err := top.uleb()
		if err != nil {
			return s, err
		}
		if size > uint64(len(raw)-top.i) {
			return s, errors.New("seção além do fim")
		}
		sec := &wasmReader{b: raw[top.i : top.i+int(size)]}
		top.i += int(size)
		switch id {
		case 7:
			if err := readExports(sec, &s); err != nil {
				return s, err
			}
		case 0:
			if err := readCustom(sec, &s); err != nil {
				return s, err
			}
		}
	}
	return s, nil
}

func readExports(r *wasmReader, s *wasmSyms) error {
	count, err := r.uleb()
	if err != nil {
		return err
	}
	for k := uint64(0); k < count; k++ {
		name, err := r.vec()
		if err != nil {
			return err
		}
		if _, err := r.byte1(); err != nil { // tipo do export (função, tabela, memória, global)
			return err
		}
		if _, err := r.uleb(); err != nil { // índice do item exportado
			return err
		}
		s.exports = append(s.exports, string(name))
	}
	return nil
}

// readCustom só examina a seção "name". Outras custom sections (ex.: debug) não alteram
// o que o motor faz, então ignorá-las não esconde símbolo de JS em código executável.
func readCustom(r *wasmReader, s *wasmSyms) error {
	name, err := r.vec()
	if err != nil {
		return err
	}
	if string(name) != "name" {
		return nil
	}
	s.hasName = true
	// O restante da seção é o payload de subseções da custom "name".
	return readNameSubsections(r, s)
}

// readNameSubsections lê as subseções do custom "name". Subseção 1 é o mapa índice→nome
// das funções; é a única que a prova usa.
func readNameSubsections(r *wasmReader, s *wasmSyms) error {
	for r.i < len(r.b) {
		id, err := r.byte1()
		if err != nil {
			return err
		}
		size, err := r.uleb()
		if err != nil {
			return err
		}
		if size > uint64(len(r.b)-r.i) {
			return errors.New("subseção name além do fim")
		}
		sub := &wasmReader{b: r.b[r.i : r.i+int(size)]}
		r.i += int(size)
		if id != 1 {
			continue
		}
		count, err := sub.uleb()
		if err != nil {
			return err
		}
		for k := uint64(0); k < count; k++ {
			if _, err := sub.uleb(); err != nil { // índice da função
				return err
			}
			name, err := sub.vec()
			if err != nil {
				return err
			}
			s.nameFuncs = append(s.nameFuncs, string(name))
		}
	}
	return nil
}

// xfaPermitidos são os únicos símbolos XFA aceitos. Os três FPDF_GetXFAPacket* só leem o
// pacote XFA bruto que o arquivo já traz; não o processam.
//
// FPDF_LoadXFA entrou por decisão humana de 2026-11-29 (spec AC6.2a): é API pública do
// PDFium e, num build sem PDF_ENABLE_XFA, um stub que devolve false. A exceção só vale com
// a prova de comportamento TestLoadXFAEhStub: se o binário passar a carregar XFA, aquele
// teste reprova e a exceção cai junto.
var xfaPermitidos = map[string]bool{
	"FPDF_GetXFAPacketCount":   true,
	"FPDF_GetXFAPacketName":    true,
	"FPDF_GetXFAPacketContent": true,
	"FPDF_LoadXFA":             true,
}

// tokensDoMotorJS são pedaços de nome de classe C++ que só existem quando o motor de
// JavaScript (FXJS_, CJS_ e o V8) ou o de XFA (CXFA_) foi compilado. WHY procurar nos bytes:
// o pdfium.wasm não tem custom section "name", então a checagem por nome de função não vê
// nada; as strings de RTTI, de log e de asserção ficam na seção de dados e denunciam o
// código mesmo sem símbolo exportado.
var tokensDoMotorJS = []string{"FXJS_", "CJS_", "v8::", "CXFA_"}

// forbiddenStrings devolve os tokens de tokensDoMotorJS que aparecem nos bytes crus.
func forbiddenStrings(raw []byte) []string {
	var bad []string
	for _, tok := range tokensDoMotorJS {
		if bytes.Contains(raw, []byte(tok)) {
			bad = append(bad, tok)
		}
	}
	return bad
}

// forbiddenSymbols devolve os nomes que indicam JavaScript ou XFA. WHY casamento
// case-sensitive e por substring nos prefixos do PDFium: os nomes reais são CamelCase
// (FXJS_, FPDF_*XFA*), e busca case-insensitive pegaria palavras comuns de dado. O
// critério é o do spike (probe `wasm`), que mediu os tokens antes de o teste ser escrito.
func forbiddenSymbols(names []string) []string {
	var bad []string
	for _, n := range names {
		if xfaPermitidos[n] {
			continue
		}
		if strings.Contains(n, "FXJS_") || strings.Contains(n, "XFA") || strings.Contains(n, "v8") {
			bad = append(bad, n)
		}
	}
	return bad
}

// goModDir acha o diretório do go-pdfium no cache de módulos. WHY go list e não
// runtime/debug.ReadBuildInfo: o build info nem sempre traz a versão de dependências do
// binário de teste, e o caminho do pacote internal/ não é importável de fora.
func goModDir(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/klippa-app/go-pdfium").Output()
	if err != nil {
		t.Fatalf("go list -m: %v", err)
	}
	return strings.TrimSpace(string(out))
}

// TestWasmSemSimboloJS é a parte (a) de AC6.2.
func TestWasmSemSimboloJS(t *testing.T) {
	dir := goModDir(t)
	raw, err := os.ReadFile(filepath.Join(dir, "internal", "pdfium_wasm", "pdfium.wasm"))
	if err != nil {
		t.Fatalf("ler pdfium.wasm: %v", err)
	}
	s, err := readWasmSyms(raw)
	if err != nil {
		t.Fatalf("parse wasm: %v", err)
	}
	// Sem esta guarda, um parser que não achasse nada passaria verde: 0 exports, 0 proibidos.
	if len(s.exports) == 0 {
		t.Fatalf("parser não achou exports")
	}
	all := append(append([]string{}, s.exports...), s.nameFuncs...)
	if bad := forbiddenSymbols(all); len(bad) > 0 {
		t.Fatalf("símbolos proibidos no WASM: %v", bad)
	}
	if bad := forbiddenStrings(raw); len(bad) > 0 {
		t.Fatalf("tokens do motor de JS/XFA nos bytes do WASM: %v", bad)
	}
	t.Logf("inspecionados %d exports e %d nomes da custom name (seção name presente: %v); XFA permitidos presentes: %v",
		len(s.exports), len(s.nameFuncs), s.hasName, xfaPresentes(all))
}

// xfaPresentes lista quais dos três XFA permitidos apareceram no WASM (só para o log).
func xfaPresentes(all []string) []string {
	var out []string
	for _, n := range all {
		if xfaPermitidos[n] {
			out = append(out, n)
		}
	}
	return out
}

// TestForbiddenSymbolsPlantado é o negativo plantado de (a): lista sintética com símbolo
// proibido tem de reprovar a checagem. Sem isso, forbiddenSymbols poderia devolver vazio
// sempre e a parte (a) seria verde de graça.
func TestForbiddenSymbolsPlantado(t *testing.T) {
	bad := forbiddenSymbols([]string{"FXJS_Init", "FPDF_XFAInit", "FPDF_LoadXFA", "FPDF_GetXFAPacketCount", "FPDF_RenderPageBitmap"})
	want := "FXJS_Init,FPDF_XFAInit"
	if got := strings.Join(bad, ","); got != want {
		t.Fatalf("forbiddenSymbols plantado = %q, quer %q", got, want)
	}
	// Negativo da varredura de bytes: dado com nomes de classe de motor tem de reprovar.
	sujo := []byte("\x00\x00N2v8::IsolateE\x00CXFA_Node\x00")
	if got := strings.Join(forbiddenStrings(sujo), ","); got != "v8::,CXFA_" {
		t.Fatalf("forbiddenStrings plantado = %q, quer %q", got, "v8::,CXFA_")
	}
}

// xfaPDF carrega um pacote XFA de verdade (/AcroForm /XFA). Sem xref certo; o PDFium
// reconstrói a tabela ao abrir, como em probePDF.
const xfaPDF = "%PDF-1.7\n" +
	"1 0 obj << /Type /Catalog /Pages 2 0 R /AcroForm << /Fields [] /XFA 4 0 R >> /NeedsRendering true >> endobj\n" +
	"2 0 obj << /Type /Pages /Kids [3 0 R] /Count 1 >> endobj\n" +
	"3 0 obj << /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] >> endobj\n" +
	"4 0 obj << /Length 175 >> stream\n" +
	"<xdp:xdp xmlns:xdp=\"http://ns.adobe.com/xdp/\"><template xmlns=\"http://www.xfa.org/schema/xfa-template/3.3/\"><subform name=\"f\"><field name=\"x\"/></subform></template></xdp:xdp>\n" +
	"endstream endobj\n" +
	"trailer << /Root 1 0 R /Size 5 >>\n%%EOF\n"

// TestLoadXFAEhStub é a prova que sustenta a exceção de FPDF_LoadXFA. HOW: abre um
// documento que carrega XFA (o próprio PDFium conta o pacote) e pede para carregar o XFA.
// Num build sem XFA o stub devolve false e o go-pdfium vira isso em erro. WHY o documento
// precisa ter XFA: num PDF sem pacote, até um build com XFA devolveria false, e o teste
// passaria de graça.
func TestLoadXFAEhStub(t *testing.T) {
	e := newEngine(t)
	if err := e.Open(context.Background(), bytes.NewReader([]byte(xfaPDF))); err != nil {
		t.Fatalf("Open: %v", err)
	}
	cnt, err := e.inst.FPDF_GetXFAPacketCount(&requests.FPDF_GetXFAPacketCount{Document: e.doc})
	if err != nil {
		t.Fatalf("GetXFAPacketCount: %v", err)
	}
	if cnt.Count < 1 {
		t.Fatalf("o documento de prova não tem pacote XFA (count=%d): a prova seria cega", cnt.Count)
	}
	if _, err := e.inst.FPDF_LoadXFA(&requests.FPDF_LoadXFA{Document: e.doc}); err == nil {
		t.Fatal("FPDF_LoadXFA carregou o XFA: o binário tem motor XFA, a exceção do AC6.2a não vale")
	}
}

// ffiLog conta chamadas de callback. Mutex e não atomic porque guarda também os nomes,
// e o contador e a lista precisam andar juntos num snapshot.
type ffiLog struct {
	mu    sync.Mutex
	n     int
	names []string
}

func (l *ffiLog) hit(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.n++
	l.names = append(l.names, name)
}

func (l *ffiLog) snapshot() (int, []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.n, append([]string(nil), l.names...)
}

// newFormFillInfo preenche TODOS os callbacks com wrappers que contam. WHY todos: se o
// PDFium chamar um callback que está nil, o go-pdfium trata como "não implementado"; um
// callback nil escondido faria a prova valer por ausência, não por ausência de execução.
// Os que devolvem valor devolvem zero value, que é o que um host sem UI faria.
func newFormFillInfo(l *ffiLog) structs.FPDF_FORMFILLINFO {
	return structs.FPDF_FORMFILLINFO{
		Release: func() { l.hit("Release") },
		FFI_Invalidate: func(references.FPDF_PAGE, float64, float64, float64, float64) {
			l.hit("FFI_Invalidate")
		},
		FFI_OutputSelectedRect: func(references.FPDF_PAGE, float64, float64, float64, float64) {
			l.hit("FFI_OutputSelectedRect")
		},
		FFI_SetCursor: func(enums.FXCT) { l.hit("FFI_SetCursor") },
		FFI_SetTimer: func(int, func(int)) int {
			l.hit("FFI_SetTimer")
			return 0
		},
		FFI_KillTimer: func(int) { l.hit("FFI_KillTimer") },
		FFI_GetLocalTime: func() structs.FPDF_SYSTEMTIME {
			l.hit("FFI_GetLocalTime")
			return structs.FPDF_SYSTEMTIME{}
		},
		FFI_OnChange: func() { l.hit("FFI_OnChange") },
		FFI_GetPage: func(references.FPDF_DOCUMENT, int) *references.FPDF_PAGE {
			l.hit("FFI_GetPage")
			return nil
		},
		FFI_GetCurrentPage: func(references.FPDF_DOCUMENT) *references.FPDF_PAGE {
			l.hit("FFI_GetCurrentPage")
			return nil
		},
		FFI_GetRotation: func(references.FPDF_PAGE) enums.FPDF_PAGE_ROTATION {
			l.hit("FFI_GetRotation")
			return 0
		},
		FFI_ExecuteNamedAction: func(string) { l.hit("FFI_ExecuteNamedAction") },
		FFI_SetTextFieldFocus:  func(string, bool) { l.hit("FFI_SetTextFieldFocus") },
		FFI_DoURIAction:        func(string) { l.hit("FFI_DoURIAction") },
		FFI_DoGoToAction: func(int, enums.FPDF_ZOOM_MODE, []float32) {
			l.hit("FFI_DoGoToAction")
		},
	}
}

// runHarness abre o PDF, registra os callbacks, dispara todas as ações de documento e de
// página, clica no ponto (150,610) e renderiza com formulários. Devolve quantos callbacks
// dispararam e quais. WHY uma função só para (b) e (c): a mesma rota prova os dois lados.
// Se (c) mostrar callback, o harness enxerga; se (b) der 0, o zero é real e não cegueira.
func runHarness(t *testing.T, src io.ReadSeeker) (int, []string) {
	t.Helper()
	e := newEngine(t)
	if err := e.Open(context.Background(), src); err != nil {
		t.Fatalf("Open: %v", err)
	}
	l := &ffiLog{}

	init, err := e.inst.FPDFDOC_InitFormFillEnvironment(&requests.FPDFDOC_InitFormFillEnvironment{
		Document:     e.doc,
		FormFillInfo: newFormFillInfo(l),
	})
	if err != nil {
		t.Fatalf("FPDFDOC_InitFormFillEnvironment: %v", err)
	}
	fh := init.FormHandle
	page := e.pageRef(1)

	must := func(name string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	_, err = e.inst.FORM_OnAfterLoadPage(&requests.FORM_OnAfterLoadPage{FormHandle: fh, Page: page})
	must("FORM_OnAfterLoadPage", err)
	_, err = e.inst.FORM_DoDocumentJSAction(&requests.FORM_DoDocumentJSAction{FormHandle: fh})
	must("FORM_DoDocumentJSAction", err)
	_, err = e.inst.FORM_DoDocumentOpenAction(&requests.FORM_DoDocumentOpenAction{FormHandle: fh})
	must("FORM_DoDocumentOpenAction", err)
	for _, aa := range []enums.FPDFDOC_AACTION{
		enums.FPDFDOC_AACTION_WC, enums.FPDFDOC_AACTION_WS, enums.FPDFDOC_AACTION_DS,
		enums.FPDFDOC_AACTION_WP, enums.FPDFDOC_AACTION_DP,
	} {
		_, err = e.inst.FORM_DoDocumentAAction(&requests.FORM_DoDocumentAAction{FormHandle: fh, AAType: aa})
		must("FORM_DoDocumentAAction", err)
	}
	for _, aa := range []enums.FPDFPAGE_AACTION{enums.FPDFPAGE_AACTION_OPEN, enums.FPDFPAGE_AACTION_CLOSE} {
		_, err = e.inst.FORM_DoPageAAction(&requests.FORM_DoPageAAction{Page: page, FormHandle: fh, AAType: aa})
		must("FORM_DoPageAAction", err)
	}

	// Clique no ponto (150,610): em js-action.pdf não há campo, então não dispara nada; no
	// PDF sintético de (c) cai no campo de texto e dispara FFI_SetTextFieldFocus. WHY erro
	// do clique ignorado: o go-pdfium transforma "nada sob o ponto" (retorno false do
	// PDFium) em erro, e em js-action.pdf isso é o esperado, não falha do harness.
	_, _ = e.inst.FORM_OnFocus(&requests.FORM_OnFocus{FormHandle: fh, Page: page, PageX: 150, PageY: 610})
	_, _ = e.inst.FORM_OnLButtonDown(&requests.FORM_OnLButtonDown{FormHandle: fh, Page: page, PageX: 150, PageY: 610})
	_, _ = e.inst.FORM_OnLButtonUp(&requests.FORM_OnLButtonUp{FormHandle: fh, Page: page, PageX: 150, PageY: 610})

	// Render com formulários: RenderForm faz o go-pdfium chamar FPDF_FFLDraw com o
	// form handle acima. Usar RenderPage do Engine não serviria, porque ele não passa o
	// documento e não desenha formulário.
	doc := e.doc
	_, err = e.inst.RenderPageInPixels(&requests.RenderPageInPixels{
		Page:        page,
		Width:       200,
		Height:      200,
		RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT,
		RenderForm:  true,
		Document:    &doc,
	})
	must("RenderPageInPixels", err)

	// Snapshot antes de fechar: FORM_OnBeforeClosePage e Exit também disparam Release,
	// que não é execução de JS, e não pode contaminar a contagem.
	n, names := l.snapshot()

	_, err = e.inst.FORM_OnBeforeClosePage(&requests.FORM_OnBeforeClosePage{FormHandle: fh, Page: page})
	must("FORM_OnBeforeClosePage", err)
	_, err = e.inst.FPDFDOC_ExitFormFillEnvironment(&requests.FPDFDOC_ExitFormFillEnvironment{FormHandle: fh})
	must("FPDFDOC_ExitFormFillEnvironment", err)
	return n, names
}

// TestMotorNaoExecutaJS é a parte (b) de AC6.2.
func TestMotorNaoExecutaJS(t *testing.T) {
	f, err := os.Open(testdataPath(t, "js-action.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n, names := runHarness(t, f)
	if n != 0 {
		t.Fatalf("callbacks de form fill chamados %d vezes em js-action.pdf: %v", n, names)
	}
}

// probePDF é um campo de texto (widget) no ponto (72..300, 600..620). Sintético e em
// código para não criar fixture novo: o plano pede só testes. Sem xref certo; o PDFium
// reconstrói a tabela ao abrir.
const probePDF = "%PDF-1.7\n" +
	"1 0 obj << /Type /Catalog /Pages 2 0 R /AcroForm << /Fields [5 0 R] >> >> endobj\n" +
	"2 0 obj << /Type /Pages /Kids [3 0 R] /Count 1 >> endobj\n" +
	"3 0 obj << /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Annots [5 0 R] >> endobj\n" +
	"5 0 obj << /Type /Annot /Subtype /Widget /FT /Tx /T (f) /Rect [72 600 300 620] /F 4 /P 3 0 R /DA (/Helv 12 Tf 0 g) >> endobj\n" +
	"trailer << /Root 1 0 R /Size 6 >>\n%%EOF\n"

// TestHarnessVeCallbackClique é a parte (c): negativo plantado real. O clique no campo
// tem de chamar FFI_SetTextFieldFocus. Se o harness não vir nada, (b) é verde de graça.
func TestHarnessVeCallbackClique(t *testing.T) {
	n, names := runHarness(t, bytes.NewReader([]byte(probePDF)))
	if n < 1 {
		t.Fatalf("harness não viu callback no campo clicado (n=%d): a prova de (b) seria cega", n)
	}
	for _, nm := range names {
		if nm == "FFI_SetTextFieldFocus" {
			return
		}
	}
	t.Fatalf("campo clicado chamou %v, mas não FFI_SetTextFieldFocus", names)
}

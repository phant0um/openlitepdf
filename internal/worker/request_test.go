package worker

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"openlitepdf/internal/domain"
)

// quadBasic é o quad do AC4.1 na página 1, dentro do MediaBox de basic.pdf.
var quadBasic = []float64{72, 700, 200, 700, 72, 688, 200, 688}

// pedido monta o JSON com json.Marshal. WHY: escrever o JSON à mão exigiria escapes como
// \u001b no fonte, e a ferramenta de escrita decodifica esses escapes em caractere cru.
func pedido(t *testing.T, v map[string]any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func pedidoValido() map[string]any {
	return map[string]any{
		"page":  1,
		"type":  "highlight",
		"quads": quadBasic,
		"date":  "D:20261117000000Z",
	}
}

func TestDecodeRequest_Valido(t *testing.T) {
	req, err := DecodeRequest(strings.NewReader(pedido(t, pedidoValido())))
	if err != nil {
		t.Fatalf("pedido válido rejeitado: %v", err)
	}
	if req.Page != 1 || req.Type != "highlight" || len(req.Quads) != 8 {
		t.Fatalf("campos decodificados errados: %+v", req)
	}
}

func TestDecodeRequest_Negativos(t *testing.T) {
	// Cada caso altera um campo do pedido válido. O erro é só de forma, sem abrir PDF.
	casos := map[string]func(m map[string]any){
		"tipo desconhecido": func(m map[string]any) { m["type"] = "strike" },
		"pagina zero":       func(m map[string]any) { m["page"] = 0 },
		"pagina negativa":   func(m map[string]any) { m["page"] = -3 },
		"data malformada":   func(m map[string]any) { m["date"] = "2026-11-17" },
		"data inexistente":  func(m map[string]any) { m["date"] = "D:20261340000000Z" },
		"sem quads":         func(m map[string]any) { m["quads"] = []float64{} },
		"highlight com texto": func(m map[string]any) {
			m["text"] = "nao cabe"
		},
		"note sem texto": func(m map[string]any) {
			m["type"] = "note"
			m["text"] = ""
		},
		"note so controle": func(m map[string]any) {
			// ESC e DEL são removidos pelo Sanitize, então sobra texto vazio e a nota é recusada.
			m["type"] = "note"
			m["text"] = "\x1b\x7f"
		},
	}
	for nome, alterar := range casos {
		t.Run(nome, func(t *testing.T) {
			m := pedidoValido()
			alterar(m)
			if _, err := DecodeRequest(strings.NewReader(pedido(t, m))); err == nil {
				t.Fatalf("%s: pedido inválido aceito", nome)
			}
		})
	}
}

func TestDecodeRequest_CampoExtraReprova(t *testing.T) {
	// Um campo "path" que o worker ignorasse daria a impressão de que um caminho foi usado.
	// DisallowUnknownFields torna o contrato explícito: o pedido não tem caminho.
	m := pedidoValido()
	m["path"] = "/etc/hosts"
	_, err := DecodeRequest(strings.NewReader(pedido(t, m)))
	if err == nil || !strings.Contains(err.Error(), "path") {
		t.Fatalf("campo extra: esperado erro citando 'path', got %v", err)
	}
}

func TestDecodeRequest_DadosDepoisDoObjetoReprova(t *testing.T) {
	// Um segundo objeto colado depois do primeiro seria ignorado pelo Decode. O Token confere.
	entrada := pedido(t, pedidoValido()) + `{"page":2}`
	if _, err := DecodeRequest(strings.NewReader(entrada)); err == nil {
		t.Fatal("dados depois do objeto: pedido aceito")
	}
}

func TestDecodeRequest_AcimaDeUmMiBReprova(t *testing.T) {
	// Espaço em branco no começo empurra o JSON para além do teto sem mudar o pedido.
	entrada := strings.Repeat(" ", maxRequestBytes) + pedido(t, pedidoValido())
	if _, err := DecodeRequest(strings.NewReader(entrada)); !errors.Is(err, ErrRequestTooLarge) {
		t.Fatalf("stdin > 1 MiB: esperado ErrRequestTooLarge, got %v", err)
	}
}

func TestDecodeRequest_TextoSanitizadoNaNota(t *testing.T) {
	// ESC é removido e o resto do texto fica. Teste de contrato: o texto que vai para o PDF
	// é o sanitizado, nunca o cru do pai.
	m := map[string]any{
		"page":  1,
		"type":  "note",
		"quads": quadBasic,
		"text":  "a\x1bb",
		"date":  "D:20261117000000Z",
	}
	req, err := DecodeRequest(strings.NewReader(pedido(t, m)))
	if err != nil {
		t.Fatalf("nota com controle rejeitada: %v", err)
	}
	if req.Text != "ab" {
		t.Fatalf("texto da nota: got %q, want %q", req.Text, "ab")
	}
}

func TestNormalize_TipoDoDominio(t *testing.T) {
	// O tipo que sai da validação é o do domínio, não a string crua do pedido.
	_, typ, err := Request{Page: 1, Type: "underline", Quads: quadBasic, Date: "D:20261117000000Z"}.normalize()
	if err != nil || typ != domain.Underline {
		t.Fatalf("underline: typ=%v err=%v", typ, err)
	}
	if got := domain.PDFSubtype(typ); got != "Underline" {
		t.Fatalf("subtipo PDF de underline: got %q", got)
	}
}

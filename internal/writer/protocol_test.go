package writer

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/worker"
)

const nonceTeste = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// respostaJSON monta a resposta com json.Marshal e não com texto escrito à mão. WHY: o
// encoder escapa controle (ESC vira a forma \u001b) sozinho, e o teste não precisa escrever escape.
func respostaJSON(t *testing.T, r workerResponse) []byte {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCheckResponse(t *testing.T) {
	casos := []struct {
		nome   string
		raw    []byte
		exit   int
		quer   error // sentinela esperado; nil quer sucesso
		msgTem string
	}{
		{nome: "ok", raw: []byte(`{"ok":true,"nonce":"` + nonceTeste + `"}` + "\n"), exit: 0},
		{nome: "nonce diferente", raw: []byte(`{"ok":true,"nonce":"ffff"}`), exit: 0, quer: domain.ErrWorkerProtocol},
		{nome: "exit 0 com ok=false", raw: []byte(`{"ok":false,"nonce":"` + nonceTeste + `"}`), exit: 0, quer: domain.ErrWorkerProtocol},
		{nome: "exit 1 com ok=true", raw: []byte(`{"ok":true,"nonce":"` + nonceTeste + `"}`), exit: 1, quer: domain.ErrWorkerProtocol},
		{nome: "JSON inválido", raw: []byte(`{"ok":tr`), exit: 0, quer: domain.ErrWorkerProtocol},
		{nome: "resposta vazia", raw: nil, exit: 1, quer: domain.ErrWorkerProtocol},
		{nome: "exit 2 é handshake", raw: nil, exit: 2, quer: worker.ErrHandshake},
		{nome: "exit fora de 0,1,2", raw: nil, exit: 3, quer: domain.ErrWorkerProtocol},
		{nome: "exit 1 sem causa", raw: []byte(`{"ok":false,"nonce":"` + nonceTeste + `"}`), exit: 1, quer: domain.ErrWorkerProtocol},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			_, err := checkResponse(c.raw, nonceTeste, c.exit)
			if c.quer == nil {
				if err != nil {
					t.Fatalf("quer nil, veio %v", err)
				}
				return
			}
			if !errors.Is(err, c.quer) {
				t.Fatalf("quer %v, veio %v", c.quer, err)
			}
		})
	}
}

// TestCheckResponse_MensagemSanitizada prova que a mensagem do worker não leva ESC ao
// terminal: parser hostil pode mandar controle dentro do texto do erro.
func TestCheckResponse_MensagemSanitizada(t *testing.T) {
	raw := respostaJSON(t, workerResponse{OK: false, Nonce: nonceTeste, Error: "pedido\x1b[31m ruim"})
	_, err := checkResponse(raw, nonceTeste, 1)
	if err == nil {
		t.Fatal("quer erro com a mensagem do worker, veio nil")
	}
	if strings.Contains(err.Error(), "\x1b") {
		t.Fatalf("mensagem ainda tem ESC: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "pedido") {
		t.Fatalf("mensagem perdeu o texto útil: %q", err.Error())
	}
}

func TestWorkerEnv_UmSoGOMEMLIMIT(t *testing.T) {
	base := []string{"PATH=/bin", "GOMEMLIMIT=1GiB", "HOME=/u"}
	got := workerEnv(base)
	conta := 0
	for _, kv := range got {
		if strings.HasPrefix(kv, "GOMEMLIMIT=") {
			conta++
			if kv != "GOMEMLIMIT=768MiB" {
				t.Fatalf("GOMEMLIMIT = %q; quer 768MiB", kv)
			}
		}
	}
	if conta != 1 {
		t.Fatalf("GOMEMLIMIT aparece %d vezes; quer 1", conta)
	}
	if !contem(got, "PATH=/bin") || !contem(got, "HOME=/u") {
		t.Fatalf("workerEnv perdeu variáveis de base: %v", got)
	}
}

func contem(xs []string, alvo string) bool {
	for _, x := range xs {
		if x == alvo {
			return true
		}
	}
	return false
}

// TestBoundedBuf_DescartaExcesso prova o teto de captura: além de max, nada é guardado e a
// escrita nunca devolve erro, para o filho não morrer por EPIPE.
func TestBoundedBuf_DescartaExcesso(t *testing.T) {
	b := &boundedBuf{max: 4}
	n, err := b.Write([]byte("abcdefgh"))
	if err != nil || n != 8 {
		t.Fatalf("Write = (%d, %v); quer (8, nil)", n, err)
	}
	if got := string(b.Bytes()); got != "abcd" {
		t.Fatalf("guardou %q; quer \"abcd\"", got)
	}
}

// TestCheckResponse_CodigoConhecidoViraSentinela prova a ponte do protocolo: o código que o
// worker manda é traduzido de volta pelo catálogo, e o errors.Is do chamador acha o sentinela.
// Sem isso todo erro do filho cairia em "internal" (achado da T031).
func TestCheckResponse_CodigoConhecidoViraSentinela(t *testing.T) {
	raw := respostaJSON(t, workerResponse{OK: false, Nonce: nonceTeste, Error: "versão do PDF abaixo de 1.4: versão do PDF abaixo de 1.4", Code: "need_rewrite"})
	_, err := checkResponse(raw, nonceTeste, 1)
	if !errors.Is(err, domain.ErrNeedRewrite) {
		t.Fatalf("código need_rewrite: errors.Is falhou, veio %v", err)
	}
	if got := domain.Classify(err).Code; got != "need_rewrite" {
		t.Fatalf("Classify: código %q, quer need_rewrite", got)
	}
}

// Detalhe depois do sentinela vira a causa, sem repetir a frase do sentinela.
func TestCheckResponse_CodigoComDetalhe(t *testing.T) {
	raw := respostaJSON(t, workerResponse{OK: false, Nonce: nonceTeste, Error: domain.ErrPageRange.Error() + ": página 5 de 2", Code: "page_range"})
	_, err := checkResponse(raw, nonceTeste, 1)
	if !errors.Is(err, domain.ErrPageRange) {
		t.Fatalf("errors.Is(ErrPageRange) falhou: %v", err)
	}
	if strings.Count(err.Error(), domain.ErrPageRange.Error()) != 1 {
		t.Fatalf("frase repetida na mensagem: %q", err.Error())
	}
}

// Código desconhecido segue o caminho antigo: não vira sentinela, e a mensagem é a do filho.
func TestCheckResponse_CodigoDesconhecidoCaminhoAntigo(t *testing.T) {
	raw := respostaJSON(t, workerResponse{OK: false, Nonce: nonceTeste, Error: "coisa estranha", Code: "codigo_inventado"})
	_, err := checkResponse(raw, nonceTeste, 1)
	if err == nil || !strings.Contains(err.Error(), "coisa estranha") {
		t.Fatalf("caminho antigo: veio %v", err)
	}
	if errors.Is(err, domain.ErrWorkerProtocol) {
		t.Fatalf("código desconhecido não deve virar protocolo por si só: %v", err)
	}
}

// Código de sucesso é ignorado: exit 0 devolve nil mesmo com code preenchido.
func TestCheckResponse_CodigoEmSucessoIgnorado(t *testing.T) {
	raw := respostaJSON(t, workerResponse{OK: true, Nonce: nonceTeste, Code: "need_rewrite"})
	out, err := checkResponse(raw, nonceTeste, 0)
	if err != nil || out.Rewritten {
		t.Fatalf("sucesso com code: err=%v rewritten=%v", err, out.Rewritten)
	}
}

// Rewritten vem no sucesso e chega ao Outcome. Negativo plantado: sem o campo no protocolo, o
// store nunca veria a reescrita, e a checagem de consentimento seria letra morta.
func TestCheckResponse_RewrittenChegaAoOutcome(t *testing.T) {
	raw := respostaJSON(t, workerResponse{OK: true, Nonce: nonceTeste, Rewritten: true})
	out, err := checkResponse(raw, nonceTeste, 0)
	if err != nil || !out.Rewritten {
		t.Fatalf("Rewritten perdido: err=%v out=%+v", err, out)
	}
}

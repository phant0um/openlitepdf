package writer

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

// F-20: o worker pode devolver 64 KiB de texto no erro. O detalhe que chega ao usuário é cortado
// em maxDetalheRunes runas, e o corte não quebra UTF-8.
func TestChecaResposta_DetalheTruncado(t *testing.T) {
	longo := strings.Repeat("é", 64<<10) // 2 bytes por runa: corte em byte quebraria isto
	raw, _ := json.Marshal(workerResponse{Nonce: "n", Error: longo})
	_, err := checkResponse(raw, "n", 1)
	if err == nil {
		t.Fatal("quer erro, veio nil")
	}
	msg := err.Error()
	if !utf8.ValidString(msg) {
		t.Fatal("corte quebrou UTF-8 no meio")
	}
	if n := utf8.RuneCountInString(msg); n > maxDetalheRunes+64 {
		t.Fatalf("mensagem com %d runas; o detalhe devia ter no máximo %d", n, maxDetalheRunes)
	}
	if !strings.HasSuffix(msg, "…") {
		t.Fatalf("truncamento sem marca de corte: %q", msg[len(msg)-10:])
	}
}

// Negativo plantado: texto curto passa inteiro, sem a marca de corte.
func TestTruncaDetalhe_CurtoPassaInteiro(t *testing.T) {
	if got := truncaDetalhe("página 5 de 2"); got != "página 5 de 2" {
		t.Fatalf("truncaDetalhe alterou texto curto: %q", got)
	}
}

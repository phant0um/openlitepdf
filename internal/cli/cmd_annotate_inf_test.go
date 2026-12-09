package cli

import (
	"strings"
	"testing"
)

// TestAnnotateInfNaoChamaSave cobre o caso Inf da regra AC4.9 na borda da CLI. O +Inf e o -Inf
// passam o strconv.ParseFloat, então quem os recusa é a finitude do domínio, e a CLI precisa
// sair com 2 sem chamar o Save.
//
// WHY checar a causa no stderr: ±Inf também está fora da MediaBox, então o teste só com exit 2
// passaria mesmo sem a checagem de finitude (Inf cai no "fora do MediaBox"). Por isso o teste
// exige a mensagem de ErrQuadNonFinite. Negativo plantado: remover math.IsInf de checkQuads faz
// a causa virar "fora do MediaBox" e este teste reprova.
func TestAnnotateInfNaoChamaSave(t *testing.T) {
	casos := map[string]string{
		"+Inf no primeiro valor": "+Inf,700,200,700,72,688,200,688",
		"-Inf no primeiro valor": "-Inf,700,200,700,72,688,200,688",
		"+Inf no meio":           "72,700,200,700,+Inf,688,200,688",
		"-Inf no meio":           "72,700,200,700,72,-Inf,200,688",
	}
	for nome, quads := range casos {
		t.Run(nome, func(t *testing.T) {
			w := &fakeWriter{}
			code, out, errb := runAnotacao(anotaDeps(t, w), pdfTemp(t),
				"--type", "highlight", "--quads", quads)
			if code != 2 {
				t.Fatalf("exit %d, esperado 2", code)
			}
			if w.calls != 0 {
				t.Fatalf("writer chamado %d vez(es) com Inf: nada pode ser gravado", w.calls)
			}
			if out != "" {
				t.Fatalf("stdout com erro de uso: %q", out)
			}
			if !strings.Contains(errb, "não é número finito") {
				t.Fatalf("stderr sem a causa de finitude (Inf caiu em outra regra?): %q", errb)
			}
		})
	}
}

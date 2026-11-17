package cli

import (
	"bytes"
	"testing"
)

// Tabela em vez de um teste por caso: os três casos compartilham o mesmo
// esqueleto (rodar Run, checar exit code e saída), e a tabela deixa o próximo
// subcomando ser só mais uma linha.
func TestRun(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout bool // true = stdout não pode ser vazio
	}{
		{name: "sem args é uso inválido", args: []string{}, wantCode: 2},
		{name: "subcomando desconhecido é uso inválido", args: []string{"bogus"}, wantCode: 2},
		{name: "--version imprime versão em stdout", args: []string{"--version"}, wantCode: 0, wantStdout: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, &stdout, &stderr)

			if code != tc.wantCode {
				t.Fatalf("exit code = %d, quero %d (stderr=%q)", code, tc.wantCode, stderr.String())
			}
			if tc.wantStdout && stdout.Len() == 0 {
				t.Fatalf("stdout vazio, quero versão")
			}
		})
	}
}

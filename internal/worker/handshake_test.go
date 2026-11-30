package worker

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// nonceValido é um nonce de 64 hex minúsculos, como o pai gera.
const nonceValido = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// pipeCom cria um pipe, escreve o conteúdo no lado de escrita e fecha esse lado. O fechamento
// é o que faz o read terminar: sem ele a leitura esperaria o prazo de 2 s.
func pipeCom(t *testing.T, conteudo string) *os.File {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	if _, err := w.WriteString(conteudo); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestReadNonce_PipeValido(t *testing.T) {
	// O caso feliz aceita o \n final e devolve só os 64 hex, sem o terminador.
	got, err := ReadNonce(pipeCom(t, nonceValido+"\n"))
	if err != nil {
		t.Fatalf("nonce válido rejeitado: %v", err)
	}
	if got != nonceValido {
		t.Fatalf("eco do nonce: got %q, want %q", got, nonceValido)
	}
}

func TestReadNonce_SemNewlineAceita(t *testing.T) {
	// O \n é opcional: o pai pode mandar só os 64 hex e fechar.
	if _, err := ReadNonce(pipeCom(t, nonceValido)); err != nil {
		t.Fatalf("nonce sem \\n rejeitado: %v", err)
	}
}

func TestReadNonce_Negativos(t *testing.T) {
	casos := map[string]string{
		"curto":         nonceValido[:63] + "\n",
		"longo":         nonceValido + "0\n",
		"maiuscula":     strings.ToUpper(nonceValido) + "\n",
		"nao hex":       "g" + nonceValido[1:] + "\n",
		"pipe vazio":    "",
		"espaco no fim": nonceValido + " \n",
	}
	for nome, conteudo := range casos {
		t.Run(nome, func(t *testing.T) {
			if _, err := ReadNonce(pipeCom(t, conteudo)); err != ErrHandshake {
				t.Fatalf("esperado ErrHandshake, got %v", err)
			}
		})
	}
}

func TestReadNonce_ArquivoRegularReprova(t *testing.T) {
	// Arquivo regular com nonce válido ainda é reprovado: o pai só entrega pipe, e aceitar
	// arquivo abriria caminho para um nonce plantado em disco. O fstat roda antes do read.
	f, err := os.Create(filepath.Join(t.TempDir(), "nonce"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(nonceValido + "\n"); err != nil {
		t.Fatal(err)
	}
	// Volta ao início: sem isto o cursor fica no fim do que foi escrito, a leitura do nonce
	// devolve vazio e o teste reprova pelo formato, não pelo fstat (negativo cego, achado na
	// mutação que desliga o teste de FIFO).
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadNonce(f); err != ErrHandshake {
		t.Fatalf("arquivo regular: esperado ErrHandshake, got %v", err)
	}
}

func TestReadNonce_FdNilReprova(t *testing.T) {
	if _, err := ReadNonce(nil); err != ErrHandshake {
		t.Fatalf("nil: esperado ErrHandshake, got %v", err)
	}
}

func TestReadNonce_PrazoEstourado(t *testing.T) {
	// Pipe com nonce mas sem fechamento: o read não termina sozinho, e o prazo tem de cortar.
	// O teste custa os 2 s do prazo; é o preço de provar que o filho não fica preso.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	defer func() { _ = w.Close() }()
	if _, err := w.WriteString(nonceValido); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadNonce(r); err != ErrHandshake {
		t.Fatalf("pipe aberto sem fechar: esperado ErrHandshake pelo prazo, got %v", err)
	}
}

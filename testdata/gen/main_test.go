package main

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// checkEstrutura faz o que um leitor real faz: startxref aponta para a tabela xref, cada
// entrada 'n' aponta para "N 0 obj" no offset exato, e o trailer tem /Root. Não é um parser
// PDF completo; é o suficiente para pegar offset errado ou xref quebrado.
func checkEstrutura(data []byte) error {
	const marca = "startxref\n"
	i := bytes.LastIndex(data, []byte(marca))
	if i < 0 {
		return errors.New("sem startxref")
	}
	campos := strings.Fields(string(data[i+len(marca):]))
	if len(campos) == 0 {
		return errors.New("startxref sem offset")
	}
	xref, err := strconv.Atoi(campos[0])
	if err != nil {
		return fmt.Errorf("offset de startxref inválido: %w", err)
	}
	if xref < 0 || xref >= len(data) || !bytes.HasPrefix(data[xref:], []byte("xref\n")) {
		return errors.New("startxref não aponta para 'xref'")
	}

	// cab[0] é "xref", cab[1] é "0 N" (primeiro número e quantidade de entradas).
	cab := bytes.SplitN(data[xref:], []byte("\n"), 3)
	var primeiro, total int
	if _, err := fmt.Sscanf(string(cab[1]), "%d %d", &primeiro, &total); err != nil {
		return fmt.Errorf("subseção xref ilegível: %w", err)
	}
	pos := xref + len(cab[0]) + 1 + len(cab[1]) + 1
	for k := 0; k < total; k++ {
		ini := pos + 20*k
		if ini+20 > len(data) {
			return fmt.Errorf("xref termina antes da entrada %d", k)
		}
		entrada := data[ini : ini+20]
		if entrada[19] != '\n' {
			return fmt.Errorf("entrada %d não tem 20 bytes", k)
		}
		f := strings.Fields(string(entrada))
		if len(f) != 3 {
			return fmt.Errorf("entrada %d mal formada: %q", k, entrada)
		}
		if f[2] == "f" {
			continue // entrada 0 é livre; não aponta para objeto
		}
		off, err := strconv.Atoi(f[0])
		if err != nil {
			return fmt.Errorf("offset da entrada %d inválido: %w", k, err)
		}
		n := primeiro + k
		cabecalho := fmt.Sprintf("%d 0 obj\n", n)
		if off < 0 || off >= len(data) || !bytes.HasPrefix(data[off:], []byte(cabecalho)) {
			return fmt.Errorf("xref do objeto %d aponta para offset %d, que não começa com %q", n, off, cabecalho)
		}
	}

	tr := bytes.Index(data[xref:], []byte("trailer\n"))
	if tr < 0 {
		return errors.New("sem trailer depois da xref")
	}
	if !bytes.Contains(data[xref+tr:], []byte("/Root ")) {
		return errors.New("trailer sem /Root")
	}
	return nil
}

// porNome gera uma fixture pelo nome. Falha o teste se o nome não existir.
func porNome(t *testing.T, nome string) []byte {
	t.Helper()
	for _, f := range fixtures {
		if f.name == nome {
			return f.build()
		}
	}
	t.Fatalf("fixture %s não existe", nome)
	return nil
}

// Cada fixture tem que abrir pela xref sem chutar offset. Um PDF que só "parece" PDF não serve
// para testar o parser do motor.
func TestFixturesTemEstruturaValida(t *testing.T) {
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			if err := checkEstrutura(f.build()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Negativo plantado: um offset deslocado em 1 byte tem que reprovar. Se este teste passar sem
// erro, o checker de estrutura é cego e o verde dos fixtures não vale nada.
func TestEstruturaReprovaOffsetDeslocado(t *testing.T) {
	data := porNome(t, "basic.pdf")
	// A entrada 0 (livre) começa com 0000000000; a entrada 1 vem logo depois, 20 bytes à frente.
	j := bytes.Index(data, []byte("0000000000 65535 f \n"))
	if j < 0 {
		t.Fatal("entrada livre da xref não encontrada")
	}
	e := j + 20 + 9 // último dígito do offset do objeto 1
	if data[e] == '9' {
		data[e]--
	} else {
		data[e]++
	}
	if err := checkEstrutura(data); err == nil {
		t.Fatal("checker aceitou offset deslocado em 1 byte: o gate é cego")
	}
}

// A bomba só serve se o zlib dela for válido e expandir de verdade. Se não expandir, o teste de
// limite do motor passa sem testar nada. Confere também a razão de compressão.
func TestBombaExpandeDeVerdade(t *testing.T) {
	comprimido := flateZeros(bombaCopias)
	r, err := zlib.NewReader(bytes.NewReader(comprimido))
	if err != nil {
		t.Fatalf("zlib inválido: %v", err)
	}
	n, err := io.Copy(io.Discard, r)
	if err != nil {
		t.Fatalf("descompressão falhou (adler ou deflate errado): %v", err)
	}
	if want := int64(1 + 258*bombaCopias); n != want {
		t.Fatalf("expandiu %d bytes, esperado %d", n, want)
	}
	if int64(len(comprimido))*100 > n {
		t.Fatalf("razão abaixo de 100x: %d bytes comprimidos para %d", len(comprimido), n)
	}
}

// Os limites do AC6.1 que cabem no repo têm que estar do lado certo do limite.
func TestLimitesDoAC61(t *testing.T) {
	giant := string(porNome(t, "hostile-giant-page.pdf"))
	if !strings.Contains(giant, "/MediaBox [0 0 10000 10000]") {
		t.Fatal("página gigante não tem MediaBox de 10000x10000 pt (100 MP > 64 MP)")
	}
	many := string(porNome(t, "hostile-many-pages.pdf"))
	m := regexp.MustCompile(`/Count (\d+)`).FindStringSubmatch(many)
	if m == nil {
		t.Fatal("árvore de páginas sem /Count")
	}
	if n, _ := strconv.Atoi(m[1]); n <= 10000 {
		t.Fatalf("/Count = %d, precisa ser > 10000", n)
	}
	circ := string(porNome(t, "hostile-circular.pdf"))
	if !strings.Contains(circ, "/Kids [2 0 R ") {
		t.Fatal("fixture circular não lista a raiz como filho de si mesma")
	}
}

// Mesmo código, mesmos bytes. Sem isto o gate de fixtures-check vira ruído.
func TestDeterminismo(t *testing.T) {
	for _, f := range fixtures {
		if !bytes.Equal(f.build(), f.build()) {
			t.Errorf("%s muda entre duas gerações", f.name)
		}
	}
}

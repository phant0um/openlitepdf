package main

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"os"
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

// A bomba só serve se as duas camadas forem zlib válido e a interna passar do teto de memória
// do motor (1 GiB, domain.EngineMemoryBytes no módulo principal). Se não passar, o teste de
// limite do motor fica verde sem testar nada (foi o que aconteceu com a bomba de 16,9 MB).
func TestBombaExpandeDeVerdade(t *testing.T) {
	interna := flateZeros(bombaCopias)
	externa := flatePeriodico(interna, bombaPeriodo)

	r, err := zlib.NewReader(bytes.NewReader(externa))
	if err != nil {
		t.Fatalf("camada externa não é zlib: %v", err)
	}
	decodificada, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("camada externa falhou (adler ou deflate errado): %v", err)
	}
	if !bytes.Equal(decodificada, interna) {
		t.Fatal("camada externa não devolve a interna byte a byte")
	}

	r, err = zlib.NewReader(bytes.NewReader(interna))
	if err != nil {
		t.Fatalf("camada interna não é zlib: %v", err)
	}
	n, err := io.Copy(io.Discard, r)
	if err != nil {
		t.Fatalf("camada interna falhou: %v", err)
	}
	if want := int64(1 + 258*bombaCopias); n != want {
		t.Fatalf("expandiu %d bytes, esperado %d", n, want)
	}
	const tetoMotor = 1 << 30
	if n <= tetoMotor {
		t.Fatalf("expande %d bytes, não passa do teto do motor (%d)", n, tetoMotor)
	}
	if len(externa) > 200<<10 {
		t.Fatalf("arquivo da bomba com %d bytes: a camada externa não comprimiu", len(externa))
	}
}

// Negativo plantado do compressor periódico: dado sem período sai só em literais, e mesmo assim
// decodifica igual. Se flatePeriodico emitisse cópia sem conferir o período, este dado sairia
// corrompido.
func TestFlatePeriodicoDadoSemPeriodo(t *testing.T) {
	data := []byte("abcdefghijklmnopqrstuvwxyz0123456789 nada se repete a 13 bytes aqui \xff")
	data = append(data, 200, 250, 144, 143, 0)
	r, err := zlib.NewReader(bytes.NewReader(flatePeriodico(data, bombaPeriodo)))
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("decodificou %q (err %v); quero %q", got, err, data)
	}
}

// A tabela de distâncias confere com a RFC 1951 nas bordas de cada faixa.
func TestCodigoDistancia(t *testing.T) {
	for _, c := range []struct{ d, code, extra int }{{1, 0, 0}, {4, 3, 0}, {5, 4, 0}, {6, 4, 1}, {8, 5, 1}, {9, 6, 0}, {13, 7, 0}, {16, 7, 3}, {17, 8, 0}, {32, 9, 7}} {
		code, extra, _ := codigoDistancia(c.d)
		if code != c.code || extra != c.extra {
			t.Fatalf("d=%d: code %d extra %d; quero %d %d", c.d, code, extra, c.code, c.extra)
		}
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
// versaoEfetiva devolve a versão que um leitor usa: o maior entre o cabeçalho %PDF-x.y e o /Version
// do catálogo (regra da spec; o pdfcpu faz igual em XRefTable.Version). Lê /Version com regex no
// arquivo inteiro: basta para estes fixtures, que têm um catálogo só.
func versaoEfetiva(data []byte) (float64, error) {
	cab := regexp.MustCompile(`^%PDF-(\d+\.\d+)`).FindSubmatch(data)
	if cab == nil {
		return 0, errors.New("sem cabeçalho %PDF-x.y")
	}
	v, err := strconv.ParseFloat(string(cab[1]), 64)
	if err != nil {
		return 0, err
	}
	if m := regexp.MustCompile(`/Version\s*/(\d+\.\d+)`).FindSubmatch(data); m != nil {
		c, err := strconv.ParseFloat(string(m[1]), 64)
		if err != nil {
			return 0, err
		}
		if c > v {
			v = c
		}
	}
	return v, nil
}

// v13.pdf prova a regra da versão efetiva no caso sem elevação: cabeçalho 1.3, /Version em lugar
// nenhum do arquivo, uma página e MediaBox igual à do basic.pdf (595x842).
func TestV13VersaoEfetiva13(t *testing.T) {
	data := porNome(t, "v13.pdf")
	if !bytes.HasPrefix(data, []byte("%PDF-1.3")) {
		t.Fatal("cabeçalho não começa com %PDF-1.3")
	}
	if bytes.Contains(data, []byte("/Version")) {
		t.Fatal("v13.pdf tem /Version: a versão efetiva deixaria de ser 1.3")
	}
	if !strings.Contains(string(data), "/MediaBox [0 0 595 842]") {
		t.Fatal("MediaBox diferente da do basic.pdf")
	}
	if !strings.Contains(string(data), "/Count 1 ") {
		t.Fatal("v13.pdf não tem exatamente 1 página")
	}
	v, err := versaoEfetiva(data)
	if err != nil {
		t.Fatal(err)
	}
	if v != 1.3 {
		t.Fatalf("versão efetiva = %v, esperada 1.3", v)
	}
}

// Negativo plantado: o mesmo v13.pdf com /Version 1.5 no catálogo tem que dar 1.5. Se a função
// ignorasse o catálogo, o teste acima passaria de graça e a regra da versão efetiva não seria provada.
func TestVersaoEfetivaReprovaCatalogoElevado(t *testing.T) {
	data := porNome(t, "v13.pdf")
	planted := bytes.Replace(data, []byte("/Type /Catalog /Pages"), []byte("/Type /Catalog /Version /1.5 /Pages"), 1)
	if bytes.Equal(planted, data) {
		t.Fatal("trecho do catálogo não encontrado para plantar /Version")
	}
	v, err := versaoEfetiva(planted)
	if err != nil {
		t.Fatal(err)
	}
	if v != 1.5 {
		t.Fatalf("versaoEfetiva ignorou /Version 1.5 do catálogo (deu %v): o gate seria cego", v)
	}
}

// signed-v13-strict.pdf é gravado pelo testdata/gen/signed, não por este gerador (a assinatura não é
// determinística). Aqui prova-se só o que se vê no arquivo gravado: cabeçalho 1.3, nenhum /Version,
// /SigFlags 3 e campo de assinatura com /V. A assinatura está quebrada de propósito (ver PROVENANCE),
// então o ByteRange não é verificado aqui.
func TestSignedV13StrictVersaoEfetiva13(t *testing.T) {
	data, err := os.ReadFile("../signed-v13-strict.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-1.3")) {
		t.Fatal("cabeçalho não começa com %PDF-1.3")
	}
	if bytes.Contains(data, []byte("/Version")) {
		t.Fatal("signed-v13-strict.pdf tem /Version: a versão efetiva deixaria de ser 1.3")
	}
	if !bytes.Contains(data, []byte("/SigFlags 3")) {
		t.Fatal("sem /SigFlags 3")
	}
	if !regexp.MustCompile(`/V \d+ 0 R`).Match(data) {
		t.Fatal("campo de assinatura sem /V")
	}
	v, err := versaoEfetiva(data)
	if err != nil {
		t.Fatal(err)
	}
	if v != 1.3 {
		t.Fatalf("versão efetiva = %v, esperada 1.3", v)
	}
}

func TestDeterminismo(t *testing.T) {
	for _, f := range fixtures {
		if !bytes.Equal(f.build(), f.build()) {
			t.Errorf("%s muda entre duas gerações", f.name)
		}
	}
}

package main

import (
	"bytes"
	"fmt"
	"hash/adler32"
	"strings"
)

// doc monta um PDF à mão. Cada objeto recebe número na ordem de alloc e é gravado nessa
// ordem: o mesmo código sempre emite os mesmos bytes. Não há data, ID aleatório nem map.
type doc struct {
	bodies [][]byte
	// cabecalho é a primeira linha do arquivo. Fica no doc e não fixo no render porque a versão do
	// cabeçalho é escolha do fixture: o v13.pdf precisa de %PDF-1.3 e os outros mantêm 1.7.
	cabecalho string
}

// Cabeçalhos com a versão do arquivo. A segunda linha (bytes binários) é igual nas duas versões,
// então só a versão muda entre os fixtures.
const (
	cabecalhoV17 = "%PDF-1.7\n%\xe2\xe3\xcf\xd3\n"
	cabecalhoV13 = "%PDF-1.3\n%\xe2\xe3\xcf\xd3\n"
)

// alloc reserva um número de objeto. Reservar antes de preencher permite referência para
// frente (uma página aponta para um conteúdo que só é escrito depois).
func (d *doc) alloc() int {
	d.bodies = append(d.bodies, nil)
	return len(d.bodies)
}

// set grava o corpo de um objeto já alocado.
func (d *doc) set(n int, body string) {
	d.bodies[n-1] = []byte(body)
}

// setStream grava um stream. /Length é o tamanho exato dos dados: o leitor usa esse número
// para pular o binário, e um valor errado faz o parser sair do stream.
func (d *doc) setStream(n int, dict string, data []byte) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "<< /Length %d %s >>\nstream\n", len(data), dict)
	b.Write(data)
	b.WriteString("\nendstream")
	d.bodies[n-1] = b.Bytes()
}

// render escreve o arquivo com xref e trailer. O offset de cada objeto é medido no próprio
// buffer ANTES de escrever o objeto: é isso que faz a tabela xref apontar para o lugar certo.
func (d *doc) render(root int) []byte {
	var b bytes.Buffer
	// Os bytes não-ASCII no cabeçalho avisam ferramentas de transferência de que isto é binário
	// e não deve passar por conversão de texto (quebra de linha, encoding).
	b.WriteString(d.cabecalho)
	offsets := make([]int, len(d.bodies))
	for i, body := range d.bodies {
		if body == nil {
			panic(fmt.Sprintf("objeto %d alocado e nunca preenchido", i+1))
		}
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n", i+1)
		b.Write(body)
		b.WriteString("\nendobj\n")
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n", len(d.bodies)+1)
	// Cada entrada xref tem 20 bytes exatos (10 dígitos, espaço, 5 dígitos, espaço, tipo, espaço,
	// \n). Largura fixa é o que deixa um leitor pular direto para o objeto N sem varrer o arquivo.
	b.WriteString("0000000000 65535 f \n")
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	// Sem /ID no trailer de propósito: um ID aleatório quebraria o determinismo do arquivo.
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(d.bodies)+1, root, xref)
	return b.Bytes()
}

// newPDF reserva três objetos fixos: 1 catálogo, 2 árvore de páginas, 3 fonte. A fonte é
// Helvetica padrão (Type1 não embutida): sem fonte de terceiros, sem licença a conferir.
func newPDF() *doc {
	d := &doc{cabecalho: cabecalhoV17}
	d.alloc()
	d.alloc()
	d.alloc()
	d.set(3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	return d
}

// newPDFV13 é o newPDF com cabeçalho 1.3. O catálogo não ganha /Version: a versão efetiva é 1.3
// porque nada no arquivo a eleva, e é isso que o teste do v13.pdf prova.
func newPDFV13() *doc {
	d := newPDF()
	d.cabecalho = cabecalhoV13
	return d
}

// addPage cria o objeto de conteúdo e a página. extra entra no dict da página (/Annots, /AA).
func (d *doc) addPage(w, h int, content []byte, extra string) int {
	c := d.alloc()
	d.setStream(c, "", content)
	return d.pageWith(w, h, c, extra)
}

// pageWith cria a página apontando para um conteúdo já existente.
func (d *doc) pageWith(w, h, contents int, extra string) int {
	p := d.alloc()
	d.set(p, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] /Contents %d 0 R /Resources << /Font << /F1 3 0 R >> >> %s >>", w, h, contents, extra))
	return p
}

// finish grava catálogo e árvore de páginas e devolve o arquivo. O /Count sai da lista real de
// páginas, que é o que o gate de contagem (AC6.1, > 10.000) lê.
func (d *doc) finish(kids []int, catalogExtra, pagesExtra string) []byte {
	var refs strings.Builder
	for _, k := range kids {
		fmt.Fprintf(&refs, "%d 0 R ", k)
	}
	d.set(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d %s >>", refs.String(), len(kids), pagesExtra))
	d.set(1, fmt.Sprintf("<< /Type /Catalog /Pages 2 0 R %s >>", catalogExtra))
	return d.render(1)
}

// textContent desenha texto Helvetica 12 pt no ponto (x, y). Mesmo padrão do spike F3.
func textContent(s string, x, y int) []byte {
	return []byte(fmt.Sprintf("BT /F1 12 Tf %d %d Td (%s) Tj ET", x, y, s))
}

// flateZeros devolve um stream zlib (formato do /FlateDecode) que expande para 1 + 258*k bytes zero.
// Escrito à mão com Huffman fixo (BTYPE=01) em vez de compress/flate: a saída do stdlib não tem
// garantia de ser igual entre versões do Go, e o determinismo é requisito deste gerador.
// Sequência: um literal 0 e k cópias de (comprimento 258, distância 1). Cada cópia custa 13 bits
// para 258 bytes, por isso a razão de compressão fica em ~160x.
func flateZeros(k int) []byte {
	w := &bitWriter{}
	w.bits(1, 1)    // BFINAL = 1: é o último bloco
	w.bits(1, 2)    // BTYPE = 01: Huffman fixo, sem tabela no arquivo
	w.code(0x30, 8) // literal 0: códigos 0-143 têm 8 bits, 00110000 + valor
	for i := 0; i < k; i++ {
		w.code(0xC5, 8) // símbolo 285 = comprimento 258, sem bits extras (códigos 280-287: 8 bits)
		w.code(0, 5)    // código de distância 0 = distância 1, sem bits extras
	}
	w.code(0, 7) // símbolo 256 = fim do bloco (7 bits)
	w.flush()

	// O checksum Adler-32 do trailer cobre os bytes DESCOMPRIMIDOS. Calcula-se sobre zeros reais
	// para não depender de fórmula escrita à mão. HOW em blocos de 1 MiB: com a bomba de 2 GiB,
	// um make do tamanho inteiro alocaria 2 GiB só para o checksum.
	h := adler32.New()
	bloco := make([]byte, 1<<20)
	for falta := 1 + 258*k; falta > 0; {
		n := min(falta, len(bloco))
		h.Write(bloco[:n])
		falta -= n
	}
	return zlibEnvelope(w.out, h.Sum32())
}

// zlibEnvelope põe cabeçalho e trailer zlib em volta de um bloco DEFLATE já pronto.
func zlibEnvelope(deflate []byte, sum uint32) []byte {
	out := []byte{0x78, 0x01} // cabeçalho zlib: CM=8 (deflate), janela 32 KB, FCHECK válido
	out = append(out, deflate...)
	return append(out, byte(sum>>24), byte(sum>>16), byte(sum>>8), byte(sum))
}

// bombaPeriodo: o fluxo de flateZeros repete a cada 13 bytes. Cada cópia custa 13 bits, e
// 8 cópias = 104 bits = 13 bytes exatos; a partir do 3º byte o padrão de bytes se repete.
const bombaPeriodo = 13

// flatePeriodico comprime data com Huffman fixo usando só duas peças: literal e cópia de 258
// bytes à distância fixa periodo. WHY um compressor tão limitado: ele só precisa servir dado
// periódico (a camada interna da bomba), e escrito à mão continua determinístico entre versões
// do Go, como flateZeros. HOW: em cada posição, se os próximos 258 bytes repetem os de
// periodo bytes atrás, emite uma cópia; senão, um literal. Entrada não periódica sai inteira
// em literais: maior, mas ainda correta.
func flatePeriodico(data []byte, periodo int) []byte {
	dist, extra, nExtra := codigoDistancia(periodo)
	w := &bitWriter{}
	w.bits(1, 1) // BFINAL = 1
	w.bits(1, 2) // BTYPE = 01, Huffman fixo
	for i := 0; i < len(data); {
		if i >= periodo && i+258 <= len(data) && bytes.Equal(data[i:i+258], data[i-periodo:i-periodo+258]) {
			w.code(0xC5, 8) // símbolo 285 = comprimento 258
			w.code(uint32(dist), 5)
			w.bits(uint32(extra), nExtra)
			i += 258
			continue
		}
		literal(w, data[i])
		i++
	}
	w.code(0, 7) // fim do bloco
	w.flush()
	return zlibEnvelope(w.out, adler32.Checksum(data))
}

// literal escreve um byte com o código fixo do DEFLATE: 0-143 em 8 bits a partir de 0x30,
// 144-255 em 9 bits a partir de 0x190 (RFC 1951, 3.2.6).
func literal(w *bitWriter, b byte) {
	if b < 144 {
		w.code(0x30+uint32(b), 8)
		return
	}
	w.code(0x190+uint32(b-144), 9)
}

// codigoDistancia devolve código, valor dos bits extras e quantos bits extras para uma
// distância de 1 a 32 (tabela da RFC 1951, 3.2.5). O gerador só precisa de distâncias curtas.
func codigoDistancia(d int) (code, extra int, nExtra uint) {
	switch {
	case d >= 1 && d <= 4:
		return d - 1, 0, 0
	case d <= 8:
		base := 5 + 2*((d-5)/2)
		return 4 + (d-5)/2, d - base, 1
	case d <= 16:
		base := 9 + 4*((d-9)/4)
		return 6 + (d-9)/4, d - base, 2
	case d <= 32:
		base := 17 + 8*((d-17)/8)
		return 8 + (d-17)/8, d - base, 3
	}
	panic(fmt.Sprintf("distância %d fora da tabela do gerador", d))
}

// bitWriter escreve bits na ordem do DEFLATE (RFC 1951): do menos significativo para o mais
// significativo dentro de cada byte.
type bitWriter struct {
	out []byte
	acc byte
	n   uint
}

func (w *bitWriter) bit(b uint8) {
	w.acc |= b << w.n
	w.n++
	if w.n == 8 {
		w.out = append(w.out, w.acc)
		w.acc, w.n = 0, 0
	}
}

// bits escreve v com n bits, o menos significativo primeiro (campos do cabeçalho do bloco).
func (w *bitWriter) bits(v uint32, n uint) {
	for i := uint(0); i < n; i++ {
		w.bit(uint8(v>>i) & 1)
	}
}

// code escreve um código de Huffman com o bit mais significativo primeiro. O DEFLATE exige essa
// ordem para códigos, ao contrário dos campos de cabeçalho acima.
func (w *bitWriter) code(c uint32, n uint) {
	for i := int(n) - 1; i >= 0; i-- {
		w.bit(uint8(c>>uint(i)) & 1)
	}
}

func (w *bitWriter) flush() {
	if w.n > 0 {
		w.out = append(w.out, w.acc)
		w.acc, w.n = 0, 0
	}
}

// genhostile escreve, à mão, os PDFs hostis do spike F3 (pdfcpu).
// Descartável: os bytes são montados em Go porque o objetivo é controlar
// exatamente a estrutura (ciclo, bomba, muitos objetos, referência externa),
// algo que um gerador de PDF "bonito" esconderia.
//
// Uso: go run ./cmd/genhostile <dir-de-saida>
package main

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// writePDF monta um arquivo com xref correto. objs[i] é o corpo do objeto i+1;
// o objeto 1 é sempre o Catalog (Root). O xref real evita que o pdfcpu caia no
// caminho de reconstrução, que mudaria o que o fixture está testando.
func writePDF(objs [][]byte) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	offs := make([]int, len(objs)+1)
	for i, body := range objs {
		offs[i+1] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n", i+1)
		b.Write(body)
		b.WriteString("\nendobj\n")
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for i := 1; i <= len(objs); i++ {
		fmt.Fprintf(&b, "%010d 00000 n \n", offs[i])
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

func stream(dict string, data []byte) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "<< %s /Length %d >>\nstream\n", dict, len(data))
	b.Write(data)
	b.WriteString("\nendstream")
	return b.Bytes()
}

// circular: /Pages com /Kids apontando para si mesmo.
func circular() []byte {
	return writePDF([][]byte{
		[]byte("<< /Type /Catalog /Pages 2 0 R >>"),
		[]byte("<< /Type /Pages /Kids [2 0 R] /Count 1 >>"),
	})
}

// circular2: ciclo de 2 nós de /Pages (2 -> 3 -> 2).
func circular2() []byte {
	return writePDF([][]byte{
		[]byte("<< /Type /Catalog /Pages 2 0 R >>"),
		[]byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
		[]byte("<< /Type /Pages /Kids [2 0 R] /Count 1 >>"),
	})
}

// bomb: uma página cujo conteúdo é um FlateDecode que expande para 2 GiB de zeros.
// Zeros comprimem ~1000:1 em deflate, então o arquivo fica perto de 2 MB. O
// zlib escreve em streaming: nunca existe a versão descomprimida inteira em RAM.
func bomb() []byte {
	const total = 2 << 30
	const chunk = 1 << 20
	var comp bytes.Buffer
	zw, err := zlib.NewWriterLevel(&comp, zlib.BestCompression)
	if err != nil {
		log.Fatal(err)
	}
	zeros := make([]byte, chunk)
	for n := 0; n < total; n += chunk {
		if _, err := zw.Write(zeros); err != nil {
			log.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		log.Fatal(err)
	}
	return writePDF([][]byte{
		[]byte("<< /Type /Catalog /Pages 2 0 R >>"),
		[]byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
		[]byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R >>"),
		stream("/Filter /FlateDecode", comp.Bytes()),
	})
}

// bigParse: 1 página com 20.000 anotações Text reachable pelo /Annots. Objetos
// alcançáveis forçam o parser a ler todos (objetos órfãos podem ser pulados).
func bigParse() []byte {
	const n = 20000
	objs := make([][]byte, 0, n+3)
	objs = append(objs,
		[]byte("<< /Type /Catalog /Pages 2 0 R >>"),
		[]byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
	)
	var annots strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&annots, "%d 0 R ", i+5)
	}
	objs = append(objs, []byte(fmt.Sprintf(
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Annots [%s] >>", annots.String())))
	for i := 0; i < n; i++ {
		objs = append(objs, []byte(fmt.Sprintf(
			"<< /Type /Annot /Subtype /Text /Rect [0 0 10 10] /Contents (n%d) >>", i)))
	}
	return writePDF(objs)
}

// extref: quatro referências externas + fonte não embutida.
//
//	4: GoToR para /tmp/olp-extref-target.pdf
//	5: Launch para /usr/bin/true
//	6: URI file:///etc/hosts
//	8/9: fonte ArialMT sem FontFile (o renderer tenta fallback de sistema)
func extref() []byte {
	return writePDF([][]byte{
		[]byte("<< /Type /Catalog /Pages 2 0 R >>"),
		[]byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
		[]byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Annots [4 0 R 5 0 R 6 0 R] /Resources << /Font << /F1 8 0 R >> >> /Contents 7 0 R >>"),
		[]byte("<< /Type /Annot /Subtype /Link /Rect [72 700 200 720] /Border [0 0 0] /A << /S /GoToR /F (/tmp/olp-extref-target.pdf) /D [0 /Fit] >> >>"),
		[]byte("<< /Type /Annot /Subtype /Link /Rect [72 670 200 690] /Border [0 0 0] /A << /S /Launch /F << /F (/usr/bin/true) /UF (/usr/bin/true) >> >> >>"),
		[]byte("<< /Type /Annot /Subtype /Link /Rect [72 640 200 660] /Border [0 0 0] /A << /S /URI /URI (file:///etc/hosts) >> >>"),
		stream("", []byte("BT /F1 24 Tf 72 500 Td (olp extref) Tj ET")),
		[]byte("<< /Type /Font /Subtype /TrueType /BaseFont /ArialMT /Encoding /WinAnsiEncoding /FontDescriptor 9 0 R >>"),
		[]byte("<< /Type /FontDescriptor /FontName /ArialMT /Flags 32 /ItalicAngle 0 /Ascent 900 /Descent -200 /CapHeight 700 /StemV 80 /FontBBox [0 -200 1000 900] >>"),
	})
}

// bombObjStm: a bomba do pdfcpu mirada no caminho de Object Stream. Catálogo,
// /Pages e a página ficam DENTRO de um ObjStm (/Type /ObjStm) com FlateDecode.
// O conteúdo descomprimido tem ~1,5 GiB: cabeçalho com os 3 objetos válidos,
// seguido de espaços. A xref é uma xref stream sem filtro, então o pdfcpu não
// acha os objetos 1..3 sem inflar o ObjStm inteiro. Espaços comprimem ~1000:1,
// por isso o arquivo fica perto de 1,5 MB.
func bombObjStm() []byte {
	const total = 3 << 29 // 1,5 GiB descomprimidos
	bodies := [][]byte{
		[]byte("<< /Type /Catalog /Pages 2 0 R >>"),
		[]byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
		[]byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>"),
	}
	// Cabeçalho do ObjStm: pares "num offset" relativos a /First. O pdfcpu usa
	// esta tabela para localizar cada objeto dentro do stream descomprimido.
	var hdr bytes.Buffer
	off := 0
	for i, b := range bodies {
		fmt.Fprintf(&hdr, "%d %d ", i+1, off)
		off += len(b) + 1
	}
	first := hdr.Len()
	var objstm bytes.Buffer
	zw, err := zlib.NewWriterLevel(&objstm, zlib.BestCompression)
	if err != nil {
		log.Fatal(err)
	}
	zw.Write(hdr.Bytes())
	for _, b := range bodies {
		zw.Write(b)
		zw.Write([]byte(" "))
	}
	pad := make([]byte, 1<<20)
	for i := range pad {
		pad[i] = ' '
	}
	for n := first + off; n < total; n += len(pad) {
		chunk := pad
		if rest := total - n; rest < len(pad) {
			chunk = pad[:rest]
		}
		if _, err := zw.Write(chunk); err != nil {
			log.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		log.Fatal(err)
	}

	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	off10 := out.Len()
	fmt.Fprintf(&out, "10 0 obj\n<< /Type /ObjStm /N 3 /First %d /Filter /FlateDecode /Length %d >>\nstream\n", first, objstm.Len())
	out.Write(objstm.Bytes())
	out.WriteString("\nendstream\nendobj\n")

	// Xref stream (obj 11): /W [1 4 2]. Linhas: 0=livre, 1=offset no arquivo,
	// 2=dentro do ObjStm (número do ObjStm, índice no stream).
	row := func(t byte, f2 uint32, f3 uint16) []byte {
		r := []byte{t, 0, 0, 0, 0, 0, 0}
		r[1], r[2], r[3], r[4] = byte(f2>>24), byte(f2>>16), byte(f2>>8), byte(f2)
		r[5], r[6] = byte(f3>>8), byte(f3)
		return r
	}
	// Uma linha por número de objeto 0..11 (/Index implícito [0 12]). Linha
	// faltando desloca tudo: foi o bug desta versão, o pdfcpu lia o obj 10 como 4.
	off11 := out.Len()
	var rows bytes.Buffer
	for n := 0; n <= 11; n++ {
		switch {
		case n == 0:
			rows.Write(row(0, 0, 65535))
		case n <= 3:
			rows.Write(row(2, 10, uint16(n-1)))
		case n == 10:
			rows.Write(row(1, uint32(off10), 0))
		case n == 11:
			rows.Write(row(1, uint32(off11), 0))
		default:
			rows.Write(row(0, 0, 0)) // livre
		}
	}
	fmt.Fprintf(&out, "11 0 obj\n<< /Type /XRef /Size 12 /W [1 4 2] /Root 1 0 R /Length %d >>\nstream\n", rows.Len())
	out.Write(rows.Bytes())
	fmt.Fprintf(&out, "\nendstream\nendobj\nstartxref\n%d\n%%%%EOF\n", off11)
	return out.Bytes()
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("uso: genhostile <dir-de-saida>")
	}
	dir := os.Args[1]
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Fatal(err)
	}
	files := map[string][]byte{
		"circular.pdf":    circular(),
		"circular-2.pdf":  circular2(),
		"big-parse.pdf":   bigParse(),
		"extref.pdf":      extref(),
		"bomb.pdf":        bomb(),
		"bomb-objstm.pdf": bombObjStm(),
	}
	for name, data := range files {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s %d bytes\n", p, len(data))
	}
}

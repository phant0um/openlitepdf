package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// fixture é um arquivo gerado. A lista abaixo é a ordem de escrita. Não usa map: Go randomiza a
// ordem de iteração de map de propósito, e isso quebraria o determinismo.
type fixture struct {
	name  string
	build func() []byte
}

// bombaCopias: cópias de 258 bytes zero na camada interna da bomba. 8.323.073 cópias dão
// 2 GiB + 259 bytes descomprimidos, o dobro do teto de memória do motor (1 GiB). WHY o dobro:
// a primeira versão expandia só ~16,9 MB, o motor renderizava sem esforço e o AC6.1 (exit 1)
// nunca era exercitado; uma bomba que não passa do teto não testa o teto.
const bombaCopias = (2<<30)/258 + 1

// muitasPaginas: AC6.1 pede mais de 10.000. São 10.001, o mínimo que cruza o limite.
const muitasPaginas = 10001

var fixtures = []fixture{
	{"basic.pdf", buildBasic},
	{"v13.pdf", buildV13},
	{"outline.pdf", buildOutline},
	{"js-action.pdf", buildJSAction},
	{"hostile-hidden-dup.pdf", buildHostileHiddenDup},
	{"hidden-dup-oc.pdf", buildHiddenDupOC},
	{"hidden-dup-ap.pdf", buildHiddenDupAP},
	{"actions.pdf", buildActions},
	{"external-refs.pdf", buildExternalRefs},
	{"hostile-bomb.pdf", buildBomb},
	{"hostile-circular.pdf", buildCircular},
	{"hostile-giant-page.pdf", buildGiantPage},
	{"hostile-many-pages.pdf", buildManyPages},
	{"perf-300p.pdf", buildPerf300P},
	{"acentos.pdf", buildAcentos},
}

// chaveDe calcula a chave de duplicata do ADR 0005 (página|subtipo|geometria|texto). Aqui
// o texto é vazio e tudo é ASCII, então NFC e arredondamento não mudam nada. A fonte da verdade
// é a T011: se ela mudar a forma canônica, o /NM destes fixtures vira só um rótulo errado, e a
// decisão de duplicata continua sendo campo a campo.
func chaveDe(pagina int, subtipo string, quad [8]float64) string {
	geom := make([]string, len(quad))
	for i, v := range quad {
		geom[i] = fmt.Sprintf("%.2f", v)
	}
	canon := fmt.Sprintf("%d|%s|%s|", pagina, subtipo, strings.Join(geom, ","))
	soma := sha256.Sum256([]byte(canon))
	return hex.EncodeToString(soma[:])[:32]
}

// chaveDuplicata é o highlight de referência do AC4.1 (quads 72,700,200,700,72,688,200,688).
// WHY "Highlight" (e não "highlight"): é o /Subtype real que o worker grava e que o domínio
// usa em PDFSubtype. Com a minúscula o /NM plantado era um rótulo que o app nunca gera, e o
// negativo (a) passava sem exercitar a colisão (ADR 0005, Emenda 3). Este módulo não importa
// internal/domain (é outro go.mod), então a conta fica aqui; o gate do store prova que bate
// com domain.NMLabel.
var chaveDuplicata = chaveDe(1, "Highlight", [8]float64{72, 700, 200, 700, 72, 688, 200, 688})

// highlightAnnot monta o highlight de referência. flags vai para /F e extra entra no dict.
// /NM leva a chave calculada, mas o ADR diz que /NM é só rótulo: o fixture só ganha força
// porque os campos reais também batem.
func highlightAnnot(flags int, extra string) string {
	return fmt.Sprintf("<< /Type /Annot /Subtype /Highlight /Rect [72 688 200 700] /QuadPoints [72 700 200 700 72 688 200 688] /C [1 1 0] /CA 1 /F %d /NM (olp-%s) %s >>", flags, chaveDuplicata, extra)
}

func buildBasic() []byte {
	d := newPDF()
	kids := []int{
		d.addPage(595, 842, textContent("pagina 1", 72, 760), ""),
		d.addPage(595, 842, textContent("termo-conhecido na pagina 2", 72, 760), ""),
		d.addPage(595, 842, textContent("pagina 3", 72, 760), ""),
	}
	return d.finish(kids, "", "")
}

// buildV13: PDF NÃO assinado com versão efetiva 1.3 (cabeçalho %PDF-1.3, catálogo sem /Version).
// Mesma MediaBox do basic.pdf e uma página. Serve para provar que a versão efetiva segue o cabeçalho
// quando nada no arquivo o eleva.
func buildV13() []byte {
	d := newPDFV13()
	p := d.addPage(595, 842, textContent("versao 1.3", 72, 760), "")
	return d.finish([]int{p}, "", "")
}

// buildOutline: os nós de bookmark são reservados antes das páginas. O corpo vem depois,
// quando já se conhece o número da página de destino.
func buildOutline() []byte {
	d := newPDF()
	raiz, cap1, cap2 := d.alloc(), d.alloc(), d.alloc()
	kids := []int{
		d.addPage(595, 842, textContent("capitulo 1", 72, 760), ""),
		d.addPage(595, 842, textContent("capitulo 2", 72, 760), ""),
	}
	d.set(raiz, fmt.Sprintf("<< /Type /Outlines /First %d 0 R /Last %d 0 R /Count 2 >>", cap1, cap2))
	d.set(cap1, fmt.Sprintf("<< /Title (Capitulo 1) /Parent %d 0 R /Next %d 0 R /Dest [%d 0 R /XYZ 0 842 0] >>", raiz, cap2, kids[0]))
	d.set(cap2, fmt.Sprintf("<< /Title (Capitulo 2) /Parent %d 0 R /Prev %d 0 R /Dest [%d 0 R /XYZ 0 842 0] >>", raiz, cap1, kids[1]))
	return d.finish(kids, fmt.Sprintf("/Outlines %d 0 R /PageMode /UseOutlines", raiz), "")
}

// buildJSAction: /OpenAction com JavaScript. O AC6.2 exige que o motor NÃO execute isto
// ao renderizar; o contador de callback fica em 0.
func buildJSAction() []byte {
	d := newPDF()
	kids := []int{d.addPage(595, 842, textContent("js", 72, 760), "")}
	return d.finish(kids, `/OpenAction << /S /JavaScript /JS (app.alert\(1\);) >>`, "")
}

// buildHostileHiddenDup: highlight com os mesmos campos da marca de referência, mas oculto
// (flag 2 = Hidden). ADR 0005: invisível nunca conta como duplicata, então a marca visível
// tem que ser gravada mesmo com este PDF hostil pré-plantado.
func buildHostileHiddenDup() []byte {
	d := newPDF()
	an := d.alloc()
	d.set(an, highlightAnnot(2, ""))
	p := d.addPage(595, 842, textContent("pagina 1", 72, 760), fmt.Sprintf("/Annots [%d 0 R]", an))
	return d.finish([]int{p}, "", "")
}

// buildHiddenDupOC: highlight visível (flag 4 = Print) com os mesmos campos, mas com /OC
// apontando para uma camada desligada em /OFF. Emenda 1: presença de /OC torna a marca invisível.
// Tem /AP com conteúdo desenhável de propósito: assim a única causa de invisibilidade é a camada,
// e o teste não passa por outro motivo.
func buildHiddenDupOC() []byte {
	d := newPDF()
	ocg := d.alloc()
	d.set(ocg, "<< /Type /OCG /Name (Camada) >>")
	ap := d.alloc()
	d.setStream(ap, "/Type /XObject /Subtype /Form /BBox [0 0 600 850]", []byte("1 1 0 rg 72 688 128 12 re f"))
	an := d.alloc()
	d.set(an, highlightAnnot(4, fmt.Sprintf("/OC %d 0 R /AP << /N %d 0 R >>", ocg, ap)))
	p := d.addPage(595, 842, textContent("pagina 1", 72, 760), fmt.Sprintf("/Annots [%d 0 R]", an))
	return d.finish([]int{p}, fmt.Sprintf("/OCProperties << /OCGs [%d 0 R] /D << /OFF [%d 0 R] >> >>", ocg, ocg), "")
}

// buildHiddenDupAP: highlight visível com /AP cujo stream não tem operador nenhum. Emenda 1:
// /AP sem conteúdo desenhável torna a marca invisível. Sem /OC e com flags 4, a causa isolada é o AP vazio.
func buildHiddenDupAP() []byte {
	d := newPDF()
	ap := d.alloc()
	d.setStream(ap, "/Type /XObject /Subtype /Form /BBox [0 0 600 850]", nil)
	an := d.alloc()
	d.set(an, highlightAnnot(4, fmt.Sprintf("/AP << /N %d 0 R >>", ap)))
	p := d.addPage(595, 842, textContent("pagina 1", 72, 760), fmt.Sprintf("/Annots [%d 0 R]", an))
	return d.finish([]int{p}, "", "")
}

// buildActions: um Link por ação do AC6.6. Só GoTo interno e URI https são acionáveis; as
// outras (e /OpenAction e /AA, que são URI) têm que sair com ignored: true. Um URI em /OpenAction
// não pode abrir nada: o teste confere isso.
func buildActions() []byte {
	d := newPDF()
	links := make([]int, 9)
	refs := ""
	for i := range links {
		links[i] = d.alloc()
		refs += fmt.Sprintf("%d 0 R ", links[i])
	}
	p1 := d.addPage(595, 842, textContent("acoes", 72, 760),
		fmt.Sprintf("/Annots [%s] /AA << /O << /S /URI /URI (https://example.com/pagina) >> >>", refs))
	p2 := d.addPage(595, 842, textContent("destino", 72, 760), "")
	acoes := []string{
		fmt.Sprintf("/S /GoTo /D [%d 0 R /Fit]", p2),
		"/S /URI /URI (https://example.com/ajuda)",
		"/S /Launch /F (exemplo.app)",
		"/S /GoToR /F (outro.pdf) /D [0 /Fit]",
		"/S /ImportData /F (dados.fdf)",
		"/S /SubmitForm /F (https://example.com/enviar)",
		"/S /JavaScript /JS (app.alert\\(1\\);)",
		"/S /GoToE /D [0 /Fit]",
		"/S /Named /N /NextPage",
	}
	for i, a := range acoes {
		y := 600 + 30*i // Retângulos separados para o teste poder ver cada link isolado
		d.set(links[i], fmt.Sprintf("<< /Type /Annot /Subtype /Link /Rect [72 %d 300 %d] /Border [0 0 0] /A << %s >> >>", y, y+20, a))
	}
	return d.finish([]int{p1, p2}, "/OpenAction << /S /URI /URI (https://example.com/abrir) >>", "")
}

// buildExternalRefs: referências a outros arquivos e a rede que NÃO podem ser resolvidas.
// /etc/hosts entra de propósito: o gate de sandbox (AC6.8) usa o mesmo nome como negativo
// plantado, e o caso limpo tem que passar sem SIGKILL. Só o caminho de leitura é testado: nada é aberto.
func buildExternalRefs() []byte {
	d := newPDF()
	a1, a2, a3 := d.alloc(), d.alloc(), d.alloc()
	p := d.addPage(595, 842, textContent("referencias externas", 72, 760),
		fmt.Sprintf("/Annots [%d 0 R %d 0 R %d 0 R]", a1, a2, a3))
	d.set(a1, `<< /Type /Annot /Subtype /Link /Rect [72 600 300 620] /Border [0 0 0] /A << /S /GoToR /F (/etc/hosts) /D [0 /Fit] >> >>`)
	d.set(a2, `<< /Type /Annot /Subtype /Link /Rect [72 630 300 650] /Border [0 0 0] /A << /S /URI /URI (http://127.0.0.1:9/nao-buscar) >> >>`)
	d.set(a3, `<< /Type /Annot /Subtype /FileAttachment /Rect [72 660 90 678] /FS << /Type /Filespec /F (/etc/hosts) >> /Name /PushPin >>`)
	return d.finish([]int{p}, "", "")
}

// buildBomb: bomba de compressão em duas camadas Flate. O AC6.1 exige que o motor recuse ou
// corte, sem travar. HOW: a camada interna (flateZeros) expande para 2 GiB de zeros e ocupa
// ~13,5 MB; a externa (flatePeriodico) comprime essa interna, que repete a cada 13 bytes, para
// ~85 KB. /Filter [/FlateDecode /FlateDecode] manda o leitor decodificar a externa e depois a
// interna, então o arquivo pequeno pede 2 GiB ao motor.
func buildBomb() []byte {
	d := newPDF()
	c := d.alloc()
	d.setStream(c, "/Filter [/FlateDecode /FlateDecode]", flatePeriodico(flateZeros(bombaCopias), bombaPeriodo))
	p := d.pageWith(595, 842, c, "")
	return d.finish([]int{p}, "", "")
}

// buildCircular: a árvore de páginas lista a própria raiz (2 0 R) como filho. Um leitor que segue
// /Kids sem marcar visitados entra em loop. Isto é o caso que a AC4.11 usa para SIGKILL no meio do save.
func buildCircular() []byte {
	d := newPDF()
	p := d.addPage(595, 842, textContent("ciclo", 72, 760), "")
	return d.finish([]int{2, p}, "", "")
}

// buildGiantPage: 10000 x 10000 pt = 100 MP em 72 dpi. Passa de 64 MP (AC2.4 e AC6.1).
func buildGiantPage() []byte {
	d := newPDF()
	p := d.addPage(10000, 10000, textContent("pagina gigante 10000x10000 pt", 100, 9900), "")
	return d.finish([]int{p}, "", "")
}

// buildManyPages: 10.001 páginas sem conteúdo. MediaBox fica na raiz da árvore e as páginas herdam
// (1x1 pt). Assim cada objeto fica em ~50 bytes e o arquivo não cresce além do necessário.
// paginasPerf: 300 páginas com texto, o fixture do AC1.3/AC1.4 (perf). Mesmo número de páginas
// do PDF do spike F3, mas gerado aqui: o gerador é o dono dos fixtures, não o spike.
const paginasPerf = 300

// buildPerf300P: uma página por texto "pagina N". Pequeno em bytes de propósito: o custo medido
// tem que vir do motor e da renderização, não de parsear um arquivo grande.
// WHY texto por página: página vazia pode ser pulada pelo motor; com texto o render exercita
// o caminho de fonte e de conteúdo que um PDF real usaria.
func buildPerf300P() []byte {
	d := newPDF()
	kids := make([]int, 0, paginasPerf)
	for i := 1; i <= paginasPerf; i++ {
		kids = append(kids, d.addPage(595, 842, textContent(fmt.Sprintf("pagina %d", i), 72, 760), ""))
	}
	return d.finish(kids, "", "")
}

func buildManyPages() []byte {
	d := newPDF()
	kids := make([]int, 0, muitasPaginas)
	for i := 0; i < muitasPaginas; i++ {
		p := d.alloc()
		d.set(p, "<< /Type /Page /Parent 2 0 R >>")
		kids = append(kids, p)
	}
	return d.finish(kids, "", "/MediaBox [0 0 1 1]")
}

// buildAcentos: uma página com acento, hífen de fim de linha e aspas curvas, para a busca
// tolerante (spec 006, AC25.3). WHY /WinAnsiEncoding: sem /Encoding, a Helvetica padrão usa o
// StandardEncoding, que não tem "ç" e "ã" num byte só. No WinAnsi, 0xE7 é "ç", 0xE3 é "ã", 0x93 e
// 0x94 são as aspas duplas curvas. HOW os bytes vão escapados (\x..) porque o stream é Latin-1 e
// o fonte Go é UTF-8; textContent escreveria o UTF-8 do Go, que o PDF leria errado.
// WHY T* e TL: cada linha vira uma linha de texto de verdade, então o PDFium vê o "proto-" no fim
// de uma linha e o "tipo" no começo da outra, e troca o hífen por U+FFFE.
func buildAcentos() []byte {
	d := newPDF()
	d.set(3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	linhas := []string{"a a\xe7\xe3o comeca aqui", "proto-", "tipo de papel", "\x93aspas\x94 e fim"}
	var c strings.Builder
	c.WriteString("BT /F1 14 Tf 72 760 Td 18 TL\n")
	for _, l := range linhas {
		fmt.Fprintf(&c, "(%s) Tj T*\n", l)
	}
	c.WriteString("ET")
	kids := []int{d.addPage(595, 842, []byte(c.String()), "")}
	return d.finish(kids, "", "")
}

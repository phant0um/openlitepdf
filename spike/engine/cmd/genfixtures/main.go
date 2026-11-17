// genfixtures gera os PDFs de teste do spike F3 com a API de criação do próprio
// go-pdfium (WASM). Gera, não baixa: a fixture é reprodutível e não traz licença de terceiros.
//
// Uso: go run ./cmd/genfixtures -out testdata
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
)

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// newInstance usa FSConfig vazio de propósito: a geração não precisa de disco,
// e salvar com FileWriter evita que o WASM toque o FS.
func newInstance() (pdfium.Pool, pdfium.Pdfium) {
	pool, err := webassembly.Init(webassembly.Config{
		MinIdle:  1,
		MaxIdle:  1,
		MaxTotal: 1,
		FSConfig: wazero.NewFSConfig(),
	})
	must(err)
	inst, err := pool.GetInstance(0)
	must(err)
	return pool, inst
}

// addText posiciona texto com a fonte padrão Helvetica no ponto (x, y).
func addText(inst pdfium.Pdfium, doc references.FPDF_DOCUMENT, page requests.Page, s string, x, y float64) {
	t, err := inst.FPDFPageObj_NewTextObj(&requests.FPDFPageObj_NewTextObj{Document: doc, Font: "Helvetica", FontSize: 12})
	must(err)
	_, err = inst.FPDFText_SetText(&requests.FPDFText_SetText{PageObject: t.PageObject, Text: s})
	must(err)
	_, err = inst.FPDFPageObj_Transform(&requests.FPDFPageObj_Transform{
		PageObject: t.PageObject,
		Transform:  structs.FPDF_FS_MATRIX{A: 1, B: 0, C: 0, D: 1, E: float32(x), F: float32(y)},
	})
	must(err)
	_, err = inst.FPDFPage_InsertObject(&requests.FPDFPage_InsertObject{Page: page, PageObject: t.PageObject})
	must(err)
}

// addImage insere um bitmap sólido de 200x200 px ocupando um quadrado de w x h pt.
// Bitmap sólido é suficiente: o alvo do spike é o custo de decodificar/desenhar imagem,
// não a qualidade da imagem.
func addImage(inst pdfium.Pdfium, doc references.FPDF_DOCUMENT, page requests.Page, w, h, x, y float64) {
	bm, err := inst.FPDFBitmap_Create(&requests.FPDFBitmap_Create{Width: 200, Height: 200, Alpha: 0})
	must(err)
	_, err = inst.FPDFBitmap_FillRect(&requests.FPDFBitmap_FillRect{
		Bitmap: bm.Bitmap, Left: 0, Top: 0, Width: 200, Height: 200, Color: 0xFF3366CC,
	})
	must(err)
	img, err := inst.FPDFPageObj_NewImageObj(&requests.FPDFPageObj_NewImageObj{Document: doc})
	must(err)
	_, err = inst.FPDFImageObj_SetBitmap(&requests.FPDFImageObj_SetBitmap{ImageObject: img.PageObject, Bitmap: bm.Bitmap})
	must(err)
	_, err = inst.FPDFImageObj_SetMatrix(&requests.FPDFImageObj_SetMatrix{
		ImageObject: img.PageObject,
		Transform:   structs.FPDF_FS_MATRIX{A: float32(w), B: 0, C: 0, D: float32(h), E: float32(x), F: float32(y)},
	})
	must(err)
	_, err = inst.FPDFPage_InsertObject(&requests.FPDFPage_InsertObject{Page: page, PageObject: img.PageObject})
	must(err)
	_, err = inst.FPDFBitmap_Destroy(&requests.FPDFBitmap_Destroy{Bitmap: bm.Bitmap})
	must(err)
}

// newPage cria página e devolve o handle; o chamador passa requests.Page por referência.
func newPage(inst pdfium.Pdfium, doc references.FPDF_DOCUMENT, index int, w, h float64) references.FPDF_PAGE {
	p, err := inst.FPDFPage_New(&requests.FPDFPage_New{Document: doc, PageIndex: index, Width: w, Height: h})
	must(err)
	return p.Page
}

func save(inst pdfium.Pdfium, doc references.FPDF_DOCUMENT, path string) {
	f, err := os.Create(path)
	must(err)
	defer f.Close()
	_, err = inst.FPDF_SaveAsCopy(&requests.FPDF_SaveAsCopy{
		Flags: requests.SaveFlagNoIncremental, Document: doc, FileWriter: f,
	})
	must(err)
	must(f.Close())
}

func genBasic(inst pdfium.Pdfium, out string) {
	doc, err := inst.FPDF_CreateNewDocument(&requests.FPDF_CreateNewDocument{})
	must(err)
	for i := 0; i < 3; i++ {
		ref := newPage(inst, doc.Document, i, 595, 842)
		pg := requests.Page{ByReference: &ref}
		s := fmt.Sprintf("pagina %d", i+1)
		if i == 1 {
			s = "termo-conhecido na pagina 2"
		}
		addText(inst, doc.Document, pg, s, 72, 760)
		_, err = inst.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: pg})
		must(err)
	}
	save(inst, doc.Document, filepath.Join(out, "basic.pdf"))
	_, err = inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	must(err)
}

func genPerf(inst pdfium.Pdfium, out string) {
	doc, err := inst.FPDF_CreateNewDocument(&requests.FPDF_CreateNewDocument{})
	must(err)
	for i := 0; i < 300; i++ {
		ref := newPage(inst, doc.Document, i, 595, 842)
		pg := requests.Page{ByReference: &ref}
		addText(inst, doc.Document, pg, fmt.Sprintf("Pagina %d de carga: texto de benchmark do spike F3 lorem ipsum dolor sit amet", i+1), 72, 760)
		addImage(inst, doc.Document, pg, 300, 300, 72, 300)
		_, err = inst.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: pg})
		must(err)
	}
	save(inst, doc.Document, filepath.Join(out, "perf-300p.pdf"))
	_, err = inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	must(err)
}

func genGiant(inst pdfium.Pdfium, out string) {
	doc, err := inst.FPDF_CreateNewDocument(&requests.FPDF_CreateNewDocument{})
	must(err)
	ref := newPage(inst, doc.Document, 0, 20000, 20000)
	pg := requests.Page{ByReference: &ref}
	addText(inst, doc.Document, pg, "pagina gigante 20000x20000 pt", 100, 19900)
	_, err = inst.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: pg})
	must(err)
	save(inst, doc.Document, filepath.Join(out, "giant-page.pdf"))
	_, err = inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	must(err)
}

func main() {
	outDir := flag.String("out", "testdata", "diretório de saída das fixtures")
	flag.Parse()
	must(os.MkdirAll(*outDir, 0o755))

	pool, inst := newInstance()
	defer pool.Close()
	defer inst.Close()

	genBasic(inst, *outDir)
	genPerf(inst, *outDir)
	genGiant(inst, *outDir)

	for _, n := range []string{"basic.pdf", "perf-300p.pdf", "giant-page.pdf"} {
		st, err := os.Stat(filepath.Join(*outDir, n))
		must(err)
		fmt.Printf("%s %d bytes\n", n, st.Size())
	}
}

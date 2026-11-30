package store

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/worker"
)

// dupMedia é a MediaBox da página de teste. Basta cobrir as coordenadas dos quads usados.
var dupMedia = domain.Rect{X0: 0, Y0: 0, X1: 595, Y1: 842}

// dupQuad é o highlight de referência do AC4.1, o mesmo do gerador de fixtures (chaveDuplicata).
var dupQuad = []float64{72, 700, 200, 700, 72, 688, 200, 688}

// dupPedido é o pedido do usuário: highlight na página 1 do quad de referência.
func dupPedido() worker.Request {
	return worker.Request{Page: 1, Type: "highlight", Quads: dupQuad, Date: "D:20261117000000Z"}
}

// dupMarca é a anotação que o PDF já tem: visível, com os campos do pedido, e /AP ausente
// (o caso do pdfcpu que a Emenda 2 aceita para Highlight).
func dupMarca(quad []float64) engine.AnnotInfo {
	var q domain.Quad
	copy(q[:], quad)
	return engine.AnnotInfo{
		Page: 1, Subtype: "Highlight", CA: 1,
		Rect:  domain.Rect{X0: 72, Y0: 688, X1: 200, Y1: 700},
		Quads: []domain.Quad{q},
	}
}

// fakeLister faz o papel do pdfium: devolve as anotações e a MediaBox. erro substitui a leitura.
type fakeLister struct {
	anots  []engine.AnnotInfo
	erro   error
	media  domain.Rect
	pageEr error
}

func (f fakeLister) Annotations(page int) ([]engine.AnnotInfo, error) {
	return f.anots, f.erro
}

func (f fakeLister) PageInfo(page int) (engine.PageInfo, error) {
	return engine.PageInfo{MediaBox: f.media}, f.pageEr
}

// dupInspector devolve o fake e um fechamento que pode falhar.
func dupInspector(l fakeLister, fechaErr error, abreErr error) Inspector {
	return func(ctx context.Context, r io.ReadSeeker) (AnnotLister, func() error, error) {
		if abreErr != nil {
			return nil, nil, abreErr
		}
		return l, func() error { return fechaErr }, nil
	}
}

// dupAmbiente cria o Documento, o Saver com Inspector e a raiz de backup. Devolve o sha de
// abertura, que é o que o Save confere.
func dupAmbiente(t *testing.T, w *svWriter, insp Inspector, allow bool) (Saver, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "backups")
	doc := svDoc(t, dir, "doc.pdf", svOriginal)
	sha, err := FileSHA256(doc)
	if err != nil {
		t.Fatal(err)
	}
	s := svSaver(t, root, w)
	s.Inspect = insp
	s.AllowDuplicate = allow
	return s, doc, sha, root
}

// semTmp confere que não sobrou temporário .openlitepdf-*.tmp na pasta do documento.
func semTmp(t *testing.T, doc string) {
	t.Helper()
	casos, err := filepath.Glob(filepath.Join(filepath.Dir(doc), ".openlitepdf-*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(casos) != 0 {
		t.Fatalf("sobrou temporário: %v", casos)
	}
}

// semBackup confere que a raiz de backup não ganhou nenhum arquivo.
func semBackup(t *testing.T, root string) {
	t.Helper()
	ents, err := os.ReadDir(root)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(ents) != 0 {
		t.Fatalf("backup criado sem necessidade: %d entradas", len(ents))
	}
}

// Duplicata visível: nada muda no disco, o sha volta igual, sem backup, sem tmp, sem worker.
// O Writer conta as chamadas: zero prova que o worker nem chegou a rodar (não basta o arquivo
// ficar igual, porque um worker que grava o mesmo conteúdo também deixaria o arquivo igual).
func TestDuplicataVisivelNaoGrava(t *testing.T) {
	w := &svWriter{cuida: svIncremento([]byte("%%EOF\n"))}
	insp := dupInspector(fakeLister{anots: []engine.AnnotInfo{dupMarca(dupQuad)}, media: dupMedia}, nil, nil)
	s, doc, sha, root := dupAmbiente(t, w, insp, false)

	res, err := s.Save(context.Background(), doc, sha, dupPedido())
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !res.Duplicate {
		t.Fatal("Duplicate = false, quer true")
	}
	if res.SHA256 != sha {
		t.Fatalf("SHA256 = %s, quer o da abertura %s", res.SHA256, sha)
	}
	if res.Backup != "" {
		t.Fatalf("Backup = %q, quer vazio", res.Backup)
	}
	if w.chamadas != 0 {
		t.Fatalf("Writer chamado %d vezes, quer 0", w.chamadas)
	}
	got, _ := os.ReadFile(doc)
	if string(got) != string(svOriginal) {
		t.Fatal("o original mudou mesmo com duplicata")
	}
	semTmp(t, doc)
	semBackup(t, root)
}

// Com AllowDuplicate o mesmo pedido grava: o usuário pediu explicitamente.
func TestAllowDuplicateGravaMesmoComDuplicataVisivel(t *testing.T) {
	w := &svWriter{cuida: svIncremento([]byte("%%EOF\n"))}
	insp := dupInspector(fakeLister{anots: []engine.AnnotInfo{dupMarca(dupQuad)}, media: dupMedia}, nil, nil)
	s, doc, sha, _ := dupAmbiente(t, w, insp, true)

	res, err := s.Save(context.Background(), doc, sha, dupPedido())
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if res.Duplicate || w.chamadas != 1 {
		t.Fatalf("Duplicate=%v chamadas=%d, quer gravação com 1 chamada", res.Duplicate, w.chamadas)
	}
}

// Negativo plantado: marca igual mas oculta (Hidden) não conta como duplicata, então grava.
func TestAnotacaoOcultaNaoEhDuplicata(t *testing.T) {
	oculta := dupMarca(dupQuad)
	oculta.Flags = engine.FlagHidden
	w := &svWriter{cuida: svIncremento([]byte("%%EOF\n"))}
	insp := dupInspector(fakeLister{anots: []engine.AnnotInfo{oculta}, media: dupMedia}, nil, nil)
	s, doc, sha, _ := dupAmbiente(t, w, insp, false)

	res, err := s.Save(context.Background(), doc, sha, dupPedido())
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if res.Duplicate || w.chamadas != 1 {
		t.Fatalf("anotação oculta suprimiu a gravação: Duplicate=%v chamadas=%d", res.Duplicate, w.chamadas)
	}
}

// Negativo plantado: mesmos campos na página 2 não são duplicata do pedido da página 1.
func TestMesmosCamposOutraPaginaGrava(t *testing.T) {
	outra := dupMarca(dupQuad)
	outra.Page = 2
	w := &svWriter{cuida: svIncremento([]byte("%%EOF\n"))}
	insp := dupInspector(fakeLister{anots: []engine.AnnotInfo{outra}, media: dupMedia}, nil, nil)
	s, doc, sha, _ := dupAmbiente(t, w, insp, false)

	res, err := s.Save(context.Background(), doc, sha, dupPedido())
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if res.Duplicate || w.chamadas != 1 {
		t.Fatalf("página diferente suprimiu a gravação: Duplicate=%v", res.Duplicate)
	}
}

// Diferença de 0,02 pt (dois centésimos) na geometria NÃO é duplicata: ADR 0005 diz que
// duplicata quase igual (≥ 0,02 pt) grava de novo.
func TestQuadDiferenteEmDoisCentesimosGrava(t *testing.T) {
	deslocada := append([]float64(nil), dupQuad...)
	deslocada[0] += 0.02
	w := &svWriter{cuida: svIncremento([]byte("%%EOF\n"))}
	insp := dupInspector(fakeLister{anots: []engine.AnnotInfo{dupMarca(deslocada)}, media: dupMedia}, nil, nil)
	s, doc, sha, _ := dupAmbiente(t, w, insp, false)

	res, err := s.Save(context.Background(), doc, sha, dupPedido())
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if res.Duplicate || w.chamadas != 1 {
		t.Fatalf("diferença de 0,02 pt suprimiu a gravação")
	}
}

// Erro de leitura das anotações propaga e não grava: "não consegui ler" não pode virar "não é
// duplicata", porque aí a marca seria gravada por cima de um possível duplicado.
func TestErroDeLeituraDeAnotacoesNaoGrava(t *testing.T) {
	w := &svWriter{cuida: svIncremento([]byte("%%EOF\n"))}
	insp := dupInspector(fakeLister{erro: errors.New("anotação corrompida"), media: dupMedia}, nil, nil)
	s, doc, sha, root := dupAmbiente(t, w, insp, false)

	_, err := s.Save(context.Background(), doc, sha, dupPedido())
	if err == nil {
		t.Fatal("erro de leitura virou sucesso")
	}
	if w.chamadas != 0 {
		t.Fatalf("Writer chamado com erro de leitura: %d", w.chamadas)
	}
	semTmp(t, doc)
	semBackup(t, root)
}

// Erro ao abrir o documento para a conferência também barra o save, sem gravação.
func TestErroAoAbrirParaConferirNaoGrava(t *testing.T) {
	w := &svWriter{cuida: svIncremento([]byte("%%EOF\n"))}
	insp := dupInspector(fakeLister{}, nil, errors.New("pdfium falhou"))
	s, doc, sha, root := dupAmbiente(t, w, insp, false)

	if _, err := s.Save(context.Background(), doc, sha, dupPedido()); err == nil {
		t.Fatal("erro do Inspector virou sucesso")
	}
	if w.chamadas != 0 {
		t.Fatalf("Writer chamado: %d", w.chamadas)
	}
	semTmp(t, doc)
	semBackup(t, root)
}

// Erro no fechamento só vale quando a leitura deu certo, mas precisa aparecer (não some).
func TestErroAoFecharPropaga(t *testing.T) {
	w := &svWriter{cuida: svIncremento([]byte("%%EOF\n"))}
	insp := dupInspector(fakeLister{media: dupMedia}, errors.New("fechar falhou"), nil)
	s, doc, sha, _ := dupAmbiente(t, w, insp, false)

	if _, err := s.Save(context.Background(), doc, sha, dupPedido()); err == nil {
		t.Fatal("erro de fechamento foi engolido")
	}
}

// Sem Inspector o save grava sempre: o nil é a opção documentada de desligar a checagem.
func TestSemInspectorGrava(t *testing.T) {
	w := &svWriter{cuida: svIncremento([]byte("%%EOF\n"))}
	s, doc, sha, _ := dupAmbiente(t, w, nil, false)

	res, err := s.Save(context.Background(), doc, sha, dupPedido())
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if res.Duplicate || w.chamadas != 1 {
		t.Fatal("sem Inspector, a duplicata foi decidida")
	}
}

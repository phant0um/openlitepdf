package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"openlitepdf/internal/domain"
)

// despacha escolhe a operação do pedido: exclusão quando Excluir está marcado, gravação no caso
// normal. WHY um ponto só: o Main chama uma função, e o ramo de cada operação fica aqui.
func despacha(in io.Reader, out io.ReadWriteSeeker, req Request) (Outcome, error) {
	if req.Excluir {
		return Excluir(in, out, req)
	}
	return Annotate(in, out, req)
}

// alvoExclusao são os números de objeto que a exclusão remove: a anotação e o Popup dela. Popup
// é zero quando a anotação não tem um Popup próprio (o caso das criadas pelo app).
type alvoExclusao struct {
	anotacao int
	popup    *types.IndirectRef
}

// Excluir copia o PDF de in para out, acha a anotação pela chave do pedido e grava um incremento
// que a remove de /Annots junto com o Popup filho. Chave sem correspondência ou ambígua não grava
// nada: o erro sai e o temporário é descartado pelo store.
//
// WHY a chave e não o índice em /Annots: o índice muda quando outra anotação sai antes (AC19.6). A
// chave é a mesma que o worker grava no /NM quando cria a anotação, então o que se acha é o que
// o app criou.
func Excluir(in io.Reader, out io.ReadWriteSeeker, req Request) (Outcome, error) {
	req, typ, err := req.normalize()
	if err != nil {
		return Outcome{}, err
	}

	ctx := context.Background()
	conf := model.NewDefaultConfiguration()
	rc, err := copiaEAbre(ctx, in, out, conf)
	if err != nil {
		return Outcome{}, err
	}
	// WHY antes de procurar: a exclusão incremental não existe antes de 1.4, e recusar cedo deixa
	// a causa clara em vez de cair num erro genérico da biblioteca.
	if rc.XRefTable.Version() < model.V14 {
		return Outcome{}, domain.ErrExcluirVersao
	}
	if req.Page > rc.PageCount {
		return Outcome{}, fmt.Errorf("%w: página %d de %d", domain.ErrPageRange, req.Page, rc.PageCount)
	}

	media, err := mediaDaPagina(ctx, rc, req.Page)
	if err != nil {
		return Outcome{}, err
	}
	quads, err := domain.ParseQuads(req.Quads, media)
	if err != nil {
		return Outcome{}, err
	}

	alvo, err := achaAnotacao(ctx, rc, req.Page, domain.AnnotKeyFields(req.Page, typ, quads, req.Text))
	if err != nil {
		return Outcome{}, err
	}

	// WHY pdfcpu.RemoveAnnotations e não api.RemoveAnnotationsAsIncrement: a remoção recebe a lista de
	// números (alvos) e tira de /Annots as entradas que casam com ela. Só entra na lista o Popup que está
	// em /Annots (achaAnotacao confere). Um Popup fora de /Annots nunca é passado: o pdfcpu não o acha
	// pelo array e cairia no fallback por /NM, que pode remover outra anotação (T407-3).
	// WHY contar antes e depois: o PDFium conta o Popup como anotação, e o pai precisa saber quantas
	// entradas saíram de /Annots (1 ou 2) para o delta da conferência. Contar o array é a verdade.
	antes, err := contaAnnots(ctx, rc, req.Page)
	if err != nil {
		return Outcome{}, err
	}

	// WHY os dois números na mesma remoção: o Popup aparece em /Annots no PDF real, e o pdfcpu só
	// tira o que está no array. Passando os dois, a referência do Popup sai junto com a da anotação.
	alvos := []int{alvo.anotacao}
	if alvo.popup != nil {
		alvos = append(alvos, alvo.popup.ObjectNumber.Value())
	}
	ok, err := pdfcpu.RemoveAnnotations(ctx, rc, types.IntSet{req.Page: true}, nil, alvos, true)
	if err != nil {
		return Outcome{}, fmt.Errorf("remover anotação: %w", err)
	}
	if !ok {
		return Outcome{}, errors.New("nenhuma anotação removida")
	}
	// WHY sem DeleteObject nem FreeObject no Popup: a remoção acima já tira a referência dele de /Annots,
	// e a anotação deixa de apontar para ele. O objeto do Popup fica no arquivo como órfão, aceito de
	// propósito: em incremento o original já está no arquivo como prefixo, então o órfão não mostra nada
	// a mais, e nenhum leitor o alcança. Tentar liberar a entrada no xref não teve efeito (o escritor de
	// incremento do pdfcpu não a emite), e código sem efeito engana quem lê.
	depois, err := contaAnnots(ctx, rc, req.Page)
	if err != nil {
		return Outcome{}, err
	}
	removidas := antes - depois
	if removidas < 1 {
		return Outcome{}, errors.New("a exclusão não tirou nenhuma entrada de /Annots")
	}

	// WHY Seek ao fim antes de escrever: a leitura deixou o cursor no meio do arquivo, e o incremento
	// tem de ser acrescentado, não escrito por cima do original. Mesmo cuidado da gravação.
	if _, err := out.Seek(0, io.SeekEnd); err != nil {
		return Outcome{}, fmt.Errorf("ir ao fim: %w", err)
	}
	if err := api.WriteIncr(ctx, rc, out, conf); err != nil {
		return Outcome{}, fmt.Errorf("gravar exclusão: %w", err)
	}
	return Outcome{Removidas: removidas}, nil
}

// achaAnotacao procura em /Annots as anotações que têm os mesmos campos do pedido, pela regra de
// duplicata (domain.SameFields, ADR 0005 Emenda 1). Devolve a única; zero é ErrAnotacaoNaoEncontrada
// e mais de uma é ErrChaveAmbigua, que não exclui nada (a chave vem do arquivo, que é entrada hostil).
//
// WHY os campos e não o /NM: o /NM é o rótulo que o app grava, mas um PDF de outro app traz /NM de
// outro formato (UUID, por exemplo). Com o casamento por /NM, essas anotações nunca seriam excluíveis
// (AC19.6). Os campos são os mesmos que o worker usou para montar a chave da criação.
func achaAnotacao(ctx context.Context, rc *model.Context, page int, want domain.KeyFields) (alvoExclusao, error) {
	d, _, _, err := rc.PageDict(ctx, page, false)
	if err != nil {
		return alvoExclusao{}, fmt.Errorf("página %d: %w", page, err)
	}
	o, ok := d["Annots"]
	if !ok {
		return alvoExclusao{}, domain.ErrAnotacaoNaoEncontrada
	}
	arr, err := rc.DereferenceArray(o)
	if err != nil {
		return alvoExclusao{}, fmt.Errorf("página %d Annots: %w", page, err)
	}

	var achados []alvoExclusao
	for i, item := range arr {
		ad, err := rc.DereferenceDict(item)
		if err != nil {
			return alvoExclusao{}, fmt.Errorf("annotation array[%d]: %w", i, err)
		}
		sub := ad.NameEntry("Subtype")
		if sub == nil || *sub != want.Subtype {
			continue
		}
		// WHY pular e não recusar: uma anotação de campos ilegíveis não casa com a chave. Recusar a
		// página inteira deixaria um PDF com lixo numa anotação sem poder excluir nenhuma outra.
		campos, ok := campoDaAnotacao(rc, ad, page, want.Subtype)
		if !ok || !domain.SameFields(campos, want) {
			continue
		}
		ir, ok := item.(types.IndirectRef)
		if !ok {
			// WHY recusa: uma anotação escrita dentro do array não tem número de objeto que a remoção
			// do pdfcpu aceite. Excluir por outro caminho seria inventar uma remoção nova.
			return alvoExclusao{}, fmt.Errorf("página %d: anotação sem objeto próprio, não dá para excluir", page)
		}
		// WHY o Popup só entra se estiver em /Annots: o pdfcpu acha o que remover pelo array, e um Popup
		// fora dele cai no fallback por /NM, que pode acertar outra anotação (T407-3).
		pop := popupDaAnotacao(rc, ad, ir)
		if pop != nil && !emAnnots(arr, pop.ObjectNumber.Value()) {
			pop = nil
		}
		achados = append(achados, alvoExclusao{anotacao: ir.ObjectNumber.Value(), popup: pop})
	}

	switch len(achados) {
	case 0:
		return alvoExclusao{}, domain.ErrAnotacaoNaoEncontrada
	case 1:
		return achados[0], nil
	}
	return alvoExclusao{}, fmt.Errorf("%w: %d anotações na página %d", domain.ErrChaveAmbigua, len(achados), page)
}

// campoDaAnotacao monta os KeyFields de uma anotação do PDF, na mesma forma de domain.AnnotKeyFields:
// QuadPoints para realce e sublinhado, Rect para nota, e /Contents como texto. Devolve ok=false quando
// algum campo não está no formato esperado; a anotação então simplesmente não casa.
func campoDaAnotacao(rc *model.Context, ad types.Dict, page int, subtipo string) (domain.KeyFields, bool) {
	f := domain.KeyFields{Page: page, Subtype: subtipo}
	if c, _, err := rc.DereferenceStringEntry(ad, "Contents"); err == nil && c != nil {
		f.Text = decodificaTexto(*c)
	}
	var nomes []types.Object
	switch subtipo {
	case "Highlight", "Underline":
		qp, err := rc.DereferenceArray(ad["QuadPoints"])
		if err != nil {
			return domain.KeyFields{}, false
		}
		nomes = qp
	case "Text":
		r, err := rc.DereferenceArray(ad["Rect"])
		if err != nil {
			return domain.KeyFields{}, false
		}
		nomes = r
	default:
		return domain.KeyFields{}, false
	}
	for _, o := range nomes {
		n, err := rc.DereferenceNumber(o)
		if err != nil {
			return domain.KeyFields{}, false
		}
		f.Coords = append(f.Coords, n)
	}
	// WHY Rect de nota tem 4 valores: a nota ocupa um retângulo (domain.NoteRect), e um Rect com outro
	// tamanho não é uma nota do app. Realce e sublinhado usam 8 por quad, então a conta é de múltiplo.
	if subtipo == "Text" && len(f.Coords) != 4 {
		return domain.KeyFields{}, false
	}
	if (subtipo == "Highlight" || subtipo == "Underline") && (len(f.Coords) == 0 || len(f.Coords)%8 != 0) {
		return domain.KeyFields{}, false
	}
	return f, true
}

// decodificaTexto desfaz a codificação de texto do PDF. WHY: com BOM FE FF o texto é UTF-16BE, que é
// como o pdfcpu grava /Contents com acento; sem esta volta a comparação de texto falharia por bytes.
func decodificaTexto(s string) string {
	if !strings.HasPrefix(s, "\xfe\xff") {
		return s
	}
	b := []byte(s[2:])
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		units = append(units, uint16(b[i])<<8|uint16(b[i+1]))
	}
	return string(utf16.Decode(units))
}

// popupDaAnotacao devolve a referência do Popup filho da anotação, ou nil quando não há um. O Popup só
// entra na remoção se for /Subtype /Popup e o /Parent dele aponta para a própria anotação: um Popup de outra anotação, que
// um arquivo hostil tenha apontado para cá, não pode ser apagado junto.
func popupDaAnotacao(rc *model.Context, ad types.Dict, anotacao types.IndirectRef) *types.IndirectRef {
	pr := ad.IndirectRefEntry("Popup")
	if pr == nil {
		return nil
	}
	pd, err := rc.DereferenceDict(*pr)
	if err != nil {
		return nil
	}
	// WHY /Subtype /Popup também: um /Popup que aponta para um realce (com /Parent de volta para a
	// anotação) passaria só pelo /Parent, e a exclusão levaria o realce junto. O subtipo diz o que o
	// objeto é; o /Parent só diz de quem ele é filho.
	if sub := pd.NameEntry("Subtype"); sub == nil || *sub != "Popup" {
		return nil
	}
	parent := pd.IndirectRefEntry("Parent")
	if parent == nil || parent.ObjectNumber.Value() != anotacao.ObjectNumber.Value() {
		return nil
	}
	return pr
}

// contaAnnots devolve quantas entradas /Annots tem a página. Página sem /Annots conta zero.
func contaAnnots(ctx context.Context, rc *model.Context, page int) (int, error) {
	d, _, _, err := rc.PageDict(ctx, page, false)
	if err != nil {
		return 0, fmt.Errorf("página %d: %w", page, err)
	}
	o, ok := d["Annots"]
	if !ok {
		return 0, nil
	}
	arr, err := rc.DereferenceArray(o)
	if err != nil {
		return 0, fmt.Errorf("página %d Annots: %w", page, err)
	}
	return len(arr), nil
}

// emAnnots diz se o número de objeto nr é uma das referências do array /Annots da página.
// WHY conferir o array e não só o /Popup: o /Popup de uma anotação pode apontar para qualquer objeto;
// só o que está em /Annots é entrada da página que a remoção do pdfcpu enxerga.
func emAnnots(arr []types.Object, nr int) bool {
	for _, item := range arr {
		if ir, ok := item.(types.IndirectRef); ok && ir.ObjectNumber.Value() == nr {
			return true
		}
	}
	return false
}

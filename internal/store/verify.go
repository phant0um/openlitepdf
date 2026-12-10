package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/worker"
)

// ErrVerificacaoTemporario diz que o temporário do worker não passou na conferência do PDFium
// antes do rename. O original fica intacto e o temporário sai pelo defer de Save.
var ErrVerificacaoTemporario = errors.New("arquivo gravado não passou na verificação")

// contagem é o que a conferência compara entre o original e o temporário: páginas do documento e
// anotações visíveis na página do pedido.
type contagem struct {
	paginas   int
	anotacoes int
}

// verificaTemporario abre o original e o temporário com o PDFium (pelo mesmo Inspector da
// checagem de duplicata) e exige que o temporário tenha as mesmas páginas e exatamente uma
// anotação a mais na página do pedido.
//
// WHY o PDFium e não o pdfcpu: o pdfcpu roda só no worker, que é o parser hostil. A conferência
// precisa de um leitor independente do que gravou o arquivo; senão o worker se aprova sozinho.
//
// WHY +1 exato e não "contém a anotação": o worker pode ter perdido ou duplicado outra anotação
// da página, e um contador igual ao antes com outra forma passaria. Contar +1 pega perda e
// duplicação de uma vez.
//
// WHY erro de leitura reprova (fail closed): se o motor não conseguiu contar, não há prova de
// nada. Lista truncada (ErrAnnotsTruncated) também reprova, porque a diferença de contagem
// perderia o sentido no teto.
func verificaTemporario(ctx context.Context, insp Inspector, orig io.ReadSeeker, tmpPath string, req worker.Request, delta int) error {
	// WHY Seek: a checagem de duplicata e o backup já moveram o cursor do original.
	if _, err := orig.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("voltar original para verificação: %w", err)
	}
	antes, err := contaDocumento(ctx, insp, orig, req.Page)
	if err != nil {
		return fmt.Errorf("%w: original: %w", ErrVerificacaoTemporario, err)
	}

	// WHY segundo fd no caminho: o temporário ainda não virou o original, e o PDFium precisa
	// ler o conteúdo já fechado e sincronizado, não o cursor de escrita.
	f, err := os.Open(tmpPath)
	if err != nil {
		return fmt.Errorf("abrir temporário para verificação: %w", err)
	}
	defer func() { _ = f.Close() }()
	depois, err := contaDocumento(ctx, insp, f, req.Page)
	if err != nil {
		return fmt.Errorf("%w: temporário: %w", ErrVerificacaoTemporario, err)
	}

	if depois.paginas != antes.paginas {
		return fmt.Errorf("%w: páginas %d no original e %d no temporário", ErrVerificacaoTemporario, antes.paginas, depois.paginas)
	}
	// WHY o delta chega de fora: gravação espera +1; exclusão espera -N, com N as entradas de /Annots que
	// o worker tirou (1, ou 2 com o Popup, que o PDFium também conta). Um -1 fixo reprovaria a exclusão
	// de anotação com Popup, e um +1 deixaria passar um worker que não excluiu nada.
	if depois.anotacoes != antes.anotacoes+delta {
		return fmt.Errorf("%w: anotações na página %d foram de %d para %d (esperado %+d)",
			ErrVerificacaoTemporario, req.Page, antes.anotacoes, depois.anotacoes, delta)
	}
	return nil
}

// contaDocumento abre r pelo Inspector e lê a contagem. O fechamento roda sempre; erro dele só
// vale se a leitura deu certo, para não esconder a causa real.
func contaDocumento(ctx context.Context, insp Inspector, r io.ReadSeeker, pagina int) (contagem, error) {
	lista, fecha, err := insp(ctx, r)
	if err != nil {
		return contagem{}, fmt.Errorf("abrir documento: %w", err)
	}
	c, err := leContagem(lista, pagina)
	if cerr := fecha(); cerr != nil && err == nil {
		err = fmt.Errorf("fechar documento da verificação: %w", cerr)
	}
	return c, err
}

// leContagem lê páginas e anotações da página pedida. A contagem de páginas é checada por
// interface opcional: o AnnotLister não a exige, para não quebrar quem já o implementa, mas o
// motor de produção a tem, e um lister sem ela reprova a verificação em vez de passar.
func leContagem(lista AnnotLister, pagina int) (contagem, error) {
	pc, ok := lista.(interface{ PageCount() (int, error) })
	if !ok {
		return contagem{}, errors.New("motor sem contagem de páginas")
	}
	n, err := pc.PageCount()
	if err != nil {
		return contagem{}, fmt.Errorf("contar páginas: %w", err)
	}
	anots, err := lista.Annotations(pagina)
	if err != nil {
		return contagem{}, fmt.Errorf("ler anotações da página %d: %w", pagina, err)
	}
	return contagem{paginas: n, anotacoes: len(anots)}, nil
}

// verificaChavesExclusao confere QUAL anotação saiu, não só quantas. Achado T407-1: com a contagem
// sozinha, um temporário que tira a nota errada e declara Removidas=1 passa, porque 2 -> 1 bate.
// Esta checagem roda só na exclusão e compara as chaves canônicas das anotações da página no original
// e no temporário (domain.Canonical de KeyFields, o mesmo que o ADR 0005 fixa).
//
// WHY a chave do pedido vem de worker.DedupFields e não do que o worker declarou: o worker é o
// processo que a conferência fiscaliza, então quem diz qual anotação é a pedida é o pedido + a MediaBox
// lida pelo PDFium, nunca o relato do worker.
func verificaChavesExclusao(ctx context.Context, insp Inspector, orig io.ReadSeeker, tmpPath string, req worker.Request) error {
	if _, err := orig.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("voltar original para verificação de chaves: %w", err)
	}
	listaOrig, fechaOrig, err := insp(ctx, orig)
	if err != nil {
		return fmt.Errorf("%w: abrir original: %w", ErrVerificacaoTemporario, err)
	}
	antes, pi, err := leAnotacoes(listaOrig, req.Page)
	if cerr := fechaOrig(); cerr != nil && err == nil {
		err = fmt.Errorf("fechar original da verificação: %w", cerr)
	}
	if err != nil {
		return fmt.Errorf("%w: original: %w", ErrVerificacaoTemporario, err)
	}
	alvo, err := worker.DedupFields(req, pi.MediaBox)
	if err != nil {
		return fmt.Errorf("%w: chave do pedido: %w", ErrVerificacaoTemporario, err)
	}

	f, err := os.Open(tmpPath)
	if err != nil {
		return fmt.Errorf("abrir temporário para verificação de chaves: %w", err)
	}
	defer func() { _ = f.Close() }()
	listaTmp, fechaTmp, err := insp(ctx, f)
	if err != nil {
		return fmt.Errorf("%w: abrir temporário: %w", ErrVerificacaoTemporario, err)
	}
	depois, _, err := leAnotacoes(listaTmp, req.Page)
	if cerr := fechaTmp(); cerr != nil && err == nil {
		err = fmt.Errorf("fechar temporário da verificação: %w", cerr)
	}
	if err != nil {
		return fmt.Errorf("%w: temporário: %w", ErrVerificacaoTemporario, err)
	}
	return confereChavesExclusao(antes, depois, alvo)
}

// leAnotacoes lê as anotações da página e a MediaBox. Erro (inclusive lista truncada) reprova: sem a
// lista inteira não há prova de qual anotação saiu.
func leAnotacoes(lista AnnotLister, page int) ([]engine.AnnotInfo, engine.PageInfo, error) {
	pi, err := lista.PageInfo(page)
	if err != nil {
		return nil, engine.PageInfo{}, fmt.Errorf("página %d: %w", page, err)
	}
	anots, err := lista.Annotations(page)
	if err != nil {
		return nil, engine.PageInfo{}, fmt.Errorf("ler anotações da página %d: %w", page, err)
	}
	return anots, pi, nil
}

// confereChavesExclusao decide, pelas chaves, se a diferença entre antes e depois é só a exclusão
// pedida. Regras:
//   - nenhuma chave nova no temporário (multiconjunto: o que sobra em depois é erro);
//   - do original sai exatamente uma anotação com a chave do pedido (SameFields);
//   - pode sair, no máximo, uma anotação de subtipo Popup (o filho que o pai leva junto);
//   - qualquer outra saída é erro.
//
// WHY multiconjunto e não conjunto: duas notas idênticas na página são duas entradas. Com conjunto, a
// perda de uma das duas ficaria escondida pela outra.
//
// WHY o Popup não é casado com o pai: o engine não expõe /Parent. A regra fica no subtipo, e o que
// sai de fora do subtipo Popup já é reprovado.
func confereChavesExclusao(antes, depois []engine.AnnotInfo, alvo domain.KeyFields) error {
	naTmp := map[string]int{}
	for _, a := range depois {
		naTmp[domain.Canonical(a.KeyFields())]++
	}
	var saiu []engine.AnnotInfo
	for _, a := range antes {
		c := domain.Canonical(a.KeyFields())
		if naTmp[c] > 0 {
			naTmp[c]--
			continue
		}
		saiu = append(saiu, a)
	}
	for c, n := range naTmp {
		if n > 0 {
			return fmt.Errorf("%w: anotação nova no temporário (%s)", ErrVerificacaoTemporario, c)
		}
	}

	pedida, popups := 0, 0
	for _, a := range saiu {
		switch {
		case a.Subtype == "Popup":
			popups++
		case domain.SameFields(a.KeyFields(), alvo):
			pedida++
		default:
			return fmt.Errorf("%w: a exclusão tirou anotação que não é a pedida (%s)", ErrVerificacaoTemporario, a.Subtype)
		}
	}
	if pedida != 1 || popups > 1 {
		return fmt.Errorf("%w: exclusão tirou %d da chave pedida e %d Popup (esperado 1 e no máximo 1)",
			ErrVerificacaoTemporario, pedida, popups)
	}
	return nil
}

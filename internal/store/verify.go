package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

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

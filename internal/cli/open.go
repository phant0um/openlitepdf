package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"

	"openlitepdf/internal/cache"
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
	"openlitepdf/internal/engine/pdfium"
)

// openFunc abre um PDF e devolve o motor com o documento carregado. Os comandos recebem
// esta função por parâmetro: em produção é openDocument (PDFium real, WASM); nos testes
// unitários é um fake. WHY: o teste unitário da CLI não pode pagar o WASM.
type openFunc func(ctx context.Context, path string) (engine.Engine, error)

// openDocument é o caminho de produção. Confere que o caminho é arquivo comum antes de
// tocar no motor, sobe o PDFium com o cache de compilação do wazero e carrega o PDF.
func openDocument(ctx context.Context, path string) (engine.Engine, error) {
	f, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	// WHY fechar logo após Open: o adapter copia o PDF inteiro para a memória dentro de
	// Open (AC4.14), então o descritor não precisa ficar aberto durante o render.
	defer func() { _ = f.Close() }()

	// WHY cache de produção: sem ele cada processo recompila o PDFium (~1,2 s); com ele o
	// init cai para ~40 ms (T021, spike A4). O mesmo diretório vale para a UI e a CLI.
	dir, err := cache.DefaultDir()
	if err != nil {
		return nil, err
	}
	eng, err := pdfium.New(ctx, pdfium.Options{CacheDir: dir})
	if err != nil {
		return nil, err
	}
	if err := eng.Open(ctx, f); err != nil {
		_ = eng.Close()
		return nil, err
	}
	return eng, nil
}

// openRegular abre o caminho como arquivo comum. Segue o padrão de store.abreRegular
// (save.go): O_NONBLOCK para um FIFO não travar o open esperando um escritor, e Fstat
// para recusar pasta, FIFO ou dispositivo. Esse trabalho fica aqui e não no store porque
// a CLI não grava nada: o store só entra no doctor por store.DefaultRoot, que devolve o caminho
// do backup e não toca disco.
//
// WHY O_NONBLOCK antes de Fstat: abrir um FIFO sem O_NONBLOCK bloqueia até alguém escrever.
// Com a flag, o open volta na hora e o Fstat recusa o FIFO com erro, sem travar o processo.
func openRegular(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, domain.UserError{
				Code:  "file_not_found",
				Cause: "O arquivo não existe.",
				Next:  "Confira o caminho do PDF.",
				Exit:  domain.ExitUsage,
			}
		}
		return nil, fmt.Errorf("abrir %s: %w", path, err)
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("verificar %s: %w", path, err)
	}
	if !fi.Mode().IsRegular() {
		_ = f.Close()
		// WHY uso: passar pasta ou FIFO é entrada errada, não falha do motor, então sai com 2.
		return nil, domain.UserError{
			Code:  "not_regular",
			Cause: "O caminho não é um arquivo comum (é pasta, FIFO ou dispositivo).",
			Next:  "Informe o caminho de um arquivo PDF.",
			Exit:  domain.ExitUsage,
		}
	}
	return f, nil
}

// OpenDocument deixa a UI abrir um PDF pelo mesmo caminho de produção da CLI: o PDFium com
// o cache de compilação e a checagem de arquivo comum. WHY uma função exportada e não
// duplicar openDocument: a regra de abertura (FIFO, pasta, cache) mora num lugar só.
func OpenDocument(ctx context.Context, path string) (engine.Engine, error) {
	return openDocument(ctx, path)
}

package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"openlitepdf/internal/cache"
	"openlitepdf/internal/engine/pdfium"
	"openlitepdf/internal/store"
	"openlitepdf/internal/writer"
)

// ProductionSaver monta o Saver real: o writer é o Supervisor (worker como processo filho sob
// sandbox) e a checagem de duplicata usa o pdfium. A raiz de backup é a pasta pessoal do usuário.
//
// WHY Exe é o próprio binário: o subcomando __worker existe só no binário, então o filho tem
// de ser ele mesmo. O Supervisor com Exe vazio faria o mesmo, mas explícito fica mais fácil de testar.
func ProductionSaver(allowDuplicate bool) (store.Saver, error) {
	root, err := store.DefaultRoot()
	if err != nil {
		return store.Saver{}, err
	}
	exe, err := os.Executable()
	if err != nil {
		return store.Saver{}, fmt.Errorf("localizar binário: %w", err)
	}
	return store.Saver{
		Writer:         writer.Supervisor{Exe: exe},
		Root:           root,
		Now:            time.Now,
		Inspect:        pdfiumInspector,
		Verify:         pdfiumInspector,
		AllowDuplicate: allowDuplicate,
	}, nil
}

// pdfiumInspector é o Inspector de produção: abre o documento pelo pdfium sobre o fd que o Save
// já tem aberto. O fechamento devolvido só libera o motor, porque o fd ainda serve ao backup e ao
// worker (o contrato do store diz o mesmo).
//
// WHY o mesmo cache do render: sem ele cada processo recompila o PDFium (~1,2 s), e o render
// já usa este diretório, então a CLI compartilha o cache e não cria um segundo.
// O store não pode importar o pdfium, por isso o adapter mora na CLI.
func pdfiumInspector(ctx context.Context, r io.ReadSeeker) (store.AnnotLister, func() error, error) {
	dir, err := cache.DefaultDir()
	if err != nil {
		return nil, nil, err
	}
	e, err := pdfium.New(ctx, pdfium.Options{CacheDir: dir})
	if err != nil {
		return nil, nil, err
	}
	if err := e.Open(ctx, r); err != nil {
		_ = e.Close()
		return nil, nil, err
	}
	return e, e.Close, nil
}

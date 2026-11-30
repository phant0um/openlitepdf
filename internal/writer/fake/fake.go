// Package fake é o AnnotWriter de teste para o store: grava bytes fixos no temporário ou
// devolve erro configurado, sem subir processo. WHY existir: os testes do store precisam
// simular sucesso e falha do save sem depender do worker real.
package fake

import (
	"context"
	"os"

	"openlitepdf/internal/worker"
	"openlitepdf/internal/writer"
)

// Writer implementa writer.AnnotWriter. Err tem prioridade: com erro configurado, nada é
// gravado, como o worker real faz quando falha antes do fim.
type Writer struct {
	Bytes   []byte         // gravado no temporário quando Err é nil
	Err     error          // devolvido sem gravar nada
	Outcome worker.Outcome // devolvido junto com os bytes; Rewritten simula reescrita de PDF antigo
	Calls   int            // quantas vezes Write foi chamado
}

// Compilação falha se Writer deixar de cumprir a interface.
var _ writer.AnnotWriter = (*Writer)(nil)

// Write conta a chamada e respeita ctx como o real: contexto cancelado devolve ctx.Err().
func (w *Writer) Write(ctx context.Context, in, tmp *os.File, req worker.Request) (worker.Outcome, error) {
	w.Calls++
	if err := ctx.Err(); err != nil {
		return worker.Outcome{}, err
	}
	if w.Err != nil {
		return worker.Outcome{}, w.Err
	}
	_, err := tmp.Write(w.Bytes)
	return w.Outcome, err
}

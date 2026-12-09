package ui

import "sync/atomic"

// alternaPainel inverte o valor do painel de anotações (AC18.1). WHY CompareAndSwap num laço e não
// Load + Store: o toggle pode chegar de duas goroutines ao mesmo tempo (o atalho pelo laço de teclas e o
// item de menu por go e.dispara). Com Load e Store, as duas leriam true e gravariam false, e o clique
// seria perdido. O CAS só grava se ninguém mexeu desde a leitura; senão relê e tenta de novo.
func alternaPainel(b *atomic.Bool) {
	for {
		v := b.Load()
		if b.CompareAndSwap(v, !v) {
			return
		}
	}
}

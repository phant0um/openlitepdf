package writer

import (
	"os"
	"testing"
)

// F-21: o ps é chamado pelo caminho absoluto. Um ps de PATH trocado não pode medir RSS do worker.
func TestPsBinarioEAbsoluto(t *testing.T) {
	if psBinario != "/bin/ps" {
		t.Fatalf("psBinario = %q; quer /bin/ps", psBinario)
	}
	if _, err := os.Stat(psBinario); err != nil {
		t.Skipf("sem /bin/ps neste sistema: %v", err)
	}
	if _, ok := readRSSKB(os.Getpid()); !ok {
		t.Fatal("readRSSKB do próprio processo falhou com /bin/ps")
	}
}

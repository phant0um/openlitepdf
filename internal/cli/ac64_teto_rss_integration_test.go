//go:build integration

package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"openlitepdf/internal/store"
)

// AC6.4 no nível do CLI: worker acima do teto de RSS é morto pelo amostrador do pai e o
// app devolve exit 1 com a mensagem do catálogo, sem stack trace e sem tocar o original.
// WHY env e não seam de pacote: o teste roda o binário real; o teto do pai é lido de
// OLP_TEST_RSS_CAP_MB (writer/config_integration.go) e a alocação do worker de
// OLP_TEST_WORKER_ALLOC_MB (worker/testhook_integration.go).
func TestIntegAC64RSSEstouradoDevolveExit1ComMensagem(t *testing.T) {
	bin, home := anConstroiBin(t), t.TempDir()
	doc := anCopia(t, "basic.pdf")
	sha, _ := store.FileSHA256(doc)
	extra := []string{
		"OLP_TEST_RSS_CAP_MB=64",
		"OLP_TEST_WORKER_ALLOC_MB=256",
		"OLP_TEST_WORKER_PAUSE_MS=2000",
	}
	code, out, errb := anRoda(t, bin, home, extra, "annotate", doc, "--page", "1", "--type", "highlight", "--quads", anQuads)
	if code != 1 {
		t.Fatalf("AC6.4: exit %d, quer 1; stdout %q stderr %q", code, out, errb)
	}
	// Mensagem do catálogo para ErrWorkerRSS. WHY o texto e não o sentinela: o usuário lê o texto.
	if !strings.Contains(errb, "passou de 1 GiB de memória residente") {
		t.Fatalf("AC6.4: stderr sem a mensagem do catálogo: %q", errb)
	}
	if strings.Contains(errb, "goroutine") || strings.Contains(errb, "panic") {
		t.Fatalf("AC6.4: stderr com stack trace: %q", errb)
	}
	if s2, _ := store.FileSHA256(doc); s2 != sha {
		t.Fatal("AC6.4: original alterado depois do kill")
	}
	tmps, _ := filepath.Glob(filepath.Join(filepath.Dir(doc), "*.tmp"))
	if len(tmps) != 0 {
		t.Fatalf("AC6.4: temporários sobraram: %v", tmps)
	}
}

// AC6.4 negativo plantado: sem o teto reduzido e sem alocação, o mesmo annotate sai com 0.
// Prova que é o teto de 64 MiB, e não outra coisa, que faz o teste acima reprovar.
func TestIntegAC64SemTetoReduzidoSaiZero(t *testing.T) {
	bin, home := anConstroiBin(t), t.TempDir()
	doc := anCopia(t, "basic.pdf")
	code, _, errb := anRoda(t, bin, home, nil, "annotate", doc, "--page", "1", "--type", "highlight", "--quads", anQuads)
	if code != 0 {
		t.Fatalf("negativo: exit %d, quer 0; stderr %q", code, errb)
	}
}

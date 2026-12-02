package domain

import (
	"strings"
	"testing"
)

// TestURIAllowedTetoDeTamanho fixa o teto de 2048 bytes (F-08). WHY o teste é nos dois lados: a
// URI exatamente no limite passa, e a de um byte a mais é recusada; sem o lado de cima, um teto
// mais apertado que o combinado passaria verde.
func TestURIAllowedTetoDeTamanho(t *testing.T) {
	base := "https://exemplo.com/"
	no := base + strings.Repeat("a", maxURIBytes-len(base))
	if len(no) != maxURIBytes {
		t.Fatalf("fixture: len=%d, quer %d", len(no), maxURIBytes)
	}
	if !URIAllowed(no) {
		t.Errorf("URI de %d bytes recusada; o limite é inclusivo", len(no))
	}
	if URIAllowed(no + "a") {
		t.Errorf("URI de %d bytes aceita; passa do teto", len(no)+1)
	}
}

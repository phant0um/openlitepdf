package pdfium

import (
	"errors"
	"strings"
	"testing"

	"openlitepdf/internal/domain"
)

// validQuery é pura: testa a recusa sem subir o motor. O negativo de bidi usa U+202E montado
// com string(rune(...)) para o caractere não sumir na leitura do código.
func TestValidQuery(t *testing.T) {
	bidi := "termo" + string(rune(0x202E)) + "txt"
	casos := []struct {
		nome  string
		query string
		quer  error
	}{
		{"termo comum", "termo-conhecido", nil},
		{"maiúsculas aceitas", "TERMO", nil},
		{"vazia", "", domain.ErrSearchQuery},
		{"só espaço", "   ", domain.ErrSearchQuery},
		{"257 runes", strings.Repeat("a", 257), domain.ErrSearchQuery},
		{"256 runes passa", strings.Repeat("a", 256), nil},
		{"bidi U+202E", bidi, domain.ErrSearchQuery},
		{"quebra de linha", "termo\nlinha", domain.ErrSearchQuery},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			err := validQuery(c.query)
			// errors.Is(nil, nil) é true, então o caso válido (quer nil) passa pela mesma linha.
			if !errors.Is(err, c.quer) {
				t.Fatalf("validQuery = %v, quer %v", err, c.quer)
			}
		})
	}
}

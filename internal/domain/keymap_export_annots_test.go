package domain

import "testing"

// AC11.7: ActExportAnnots é só de menu. O nome é contrato (String vira texto em log e erro), e sem
// binding o teclado nunca o dispara; a contagem de ações com tecla do keymap_test continua a mesma.
func TestExportAnnotsSemBindingENomeEstavel(t *testing.T) {
	if got := ActExportAnnots.String(); got != "export_annots" {
		t.Fatalf("String() = %q; quer export_annots", got)
	}
	for _, b := range DefaultKeymap() {
		if b.Action == ActExportAnnots {
			t.Fatal("ActExportAnnots tem binding no DefaultKeymap; devia ser só de menu")
		}
	}
	for _, a := range requiredActions {
		if a == ActExportAnnots {
			t.Fatal("ActExportAnnots entrou em requiredActions; sem tecla isso reprovaria o keymap")
		}
	}
}

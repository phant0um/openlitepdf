package pdfium

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// F-22: o pin do pdfium.wasm roda só sob -tags integration (golden_integration_test.go). Este
// arquivo é o mesmo teste sem tag, para o pin ser conferido também no `go test` comum.
//
// WHY não reusa checkWasmPin: aquela função mora no arquivo com a tag, e um arquivo sem tag não
// enxerga símbolo de arquivo com tag. A conferência é pequena, então repete a lógica aqui e o
// teste negativo abaixo prova que ela reprova.
//
// WHY skip e não falha quando o módulo não está no cache: o binário vem do módulo go-pdfium; sem
// ele no cache o teste não tem o que conferir. Isso é ambiente, não divergência do pin.
func TestWasmPinSemTag(t *testing.T) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/klippa-app/go-pdfium").Output()
	if err != nil {
		t.Skipf("módulo go-pdfium indisponível no cache (%v): pin não conferido", err)
	}
	dir := strings.TrimSpace(string(out))
	raw, err := os.ReadFile(filepath.Join(dir, "internal", "pdfium_wasm", "pdfium.wasm"))
	if err != nil {
		t.Skipf("pdfium.wasm não encontrado no módulo: %v", err)
	}
	pin, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "golden", "pdfium-wasm.sha256"))
	if err != nil {
		t.Fatalf("ler pin do wasm: %v", err)
	}
	sum := sha256.Sum256(raw)
	if err := conferePinWasm(hex.EncodeToString(sum[:]), pin); err != nil {
		t.Fatalf("pdfium.wasm diverge do pin: %v", err)
	}
}

// conferePinWasm compara o hash calculado com a primeira linha do pin ("<hex>  pdfium.wasm").
func conferePinWasm(gotHex string, pinFile []byte) error {
	linha, _, _ := bytes.Cut(pinFile, []byte("\n"))
	campos := strings.Fields(string(linha))
	if len(campos) != 2 || campos[1] != "pdfium.wasm" {
		return fmt.Errorf("pin malformado: %q", string(linha))
	}
	want := strings.ToLower(campos[0])
	if len(want) != 64 {
		return fmt.Errorf("pin malformado: %d caracteres, quer 64", len(want))
	}
	if strings.ToLower(gotHex) != want {
		return fmt.Errorf("fixado %s, calculado %s", want, gotHex)
	}
	return nil
}

// Negativo plantado: um hash trocado tem de reprovar. Sem isto o teste acima poderia ser verde
// por ter uma comparação que nunca falha.
func TestWasmPinSemTag_NegativoReprova(t *testing.T) {
	pin := []byte("e6f77e01dce34de05ad62515114152da580b64c23871e3e3e2afef3f7bb88ade  pdfium.wasm\n")
	if err := conferePinWasm("0000000000000000000000000000000000000000000000000000000000000000", pin); err == nil {
		t.Fatal("hash divergente passou na conferência")
	}
	if err := conferePinWasm("e6f77e01dce34de05ad62515114152da580b64c23871e3e3e2afef3f7bb88ade", pin); err != nil {
		t.Fatalf("hash igual ao pin reprovou: %v", err)
	}
}

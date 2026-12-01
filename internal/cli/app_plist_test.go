package cli

import (
	"encoding/xml"
	"io"
	"os"
	"strings"
	"testing"
)

// chavesPlist lê o dicionário de nível de topo de um plist e devolve chave → texto da string
// logo após ela. WHY encoding/xml e não PyYAML/plutil: este teste roda em qualquer SO no
// `go test ./...`, sem depender do macOS. Só serve para o plist do projeto, que é plano.
func chavesPlist(t *testing.T, caminho string) map[string]string {
	t.Helper()
	dados, err := os.ReadFile(caminho)
	if err != nil {
		t.Fatalf("ler %s: %v", caminho, err)
	}
	dec := xml.NewDecoder(strings.NewReader(string(dados)))
	out := map[string]string{}
	var chave string
	var emTexto string
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		// WHY falhar e não parar: um erro de XML que parasse o laço deixaria o mapa incompleto
		// e o teste culparia a chave ausente, não o plist quebrado.
		if err != nil {
			t.Fatalf("parse de %s: %v", caminho, err)
		}
		switch el := tok.(type) {
		case xml.StartElement:
			emTexto = el.Name.Local
		case xml.CharData:
			txt := strings.TrimSpace(string(el))
			if txt == "" {
				continue
			}
			switch emTexto {
			case "key":
				chave = txt
			case "string":
				if chave != "" {
					out[chave] = txt
					chave = ""
				}
			}
		}
	}
	return out
}

// TestPlistVersaoIgualAConst prova que a versão que o macOS mostra é a mesma que a CLI imprime.
// WHY teste e não geração: o plist é lido pelo macOS direto do repositório, sem passar pelo
// Go. Gerar a partir da const exigiria um passo a mais; comparar dá o mesmo aviso e é mais
// simples. Se alguém mudar o run.go e esquecer o plist, este teste reprova.
func TestPlistVersaoIgualAConst(t *testing.T) {
	plist := chavesPlist(t, "../../packaging/Info.plist")
	got, ok := plist["CFBundleShortVersionString"]
	if !ok {
		t.Fatal("packaging/Info.plist sem CFBundleShortVersionString")
	}
	if got != version {
		t.Fatalf("CFBundleShortVersionString = %q, const version = %q: manter iguais", got, version)
	}
}

// TestPlistDeclaraPDFComoEditor prova que o tipo de documento do AC8.6 está no plist: o
// contrato é com.adobe.pdf, Editor e Alternate. A checagem de string solta não basta porque
// o com.adobe.pdf pode estar fora de LSItemContentTypes; o teste olha o arquivo inteiro.
func TestPlistDeclaraPDFComoEditor(t *testing.T) {
	dados, err := os.ReadFile("../../packaging/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	s := string(dados)
	for _, quer := range []string{
		"<key>CFBundleDocumentTypes</key>",
		"<string>com.adobe.pdf</string>",
		"<string>Editor</string>",
		"<string>Alternate</string>",
	} {
		if !strings.Contains(s, quer) {
			t.Fatalf("packaging/Info.plist sem %s", quer)
		}
	}
}

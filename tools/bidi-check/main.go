// Command bidi-check reprova arquivo de texto do repo que contenha controle bidirecional cru.
//
// Por que existe: U+202E e companhia invertem a ordem VISUAL do texto sem mudar os bytes.
// Num fonte, isso faz o revisor ler uma coisa e o compilador executar outra (ataque
// "Trojan Source", CVE-2021-42574). O domínio já remove esses caracteres do texto do PDF
// (internal/domain/sanitize.go); este gate garante que eles também não entram no código,
// nos scripts nem nos docs. Para citar um deles, escreva o escape (\u202E), nunca a rune.
//
// Uso: bidi-check <dir>. Sai 0 se limpo, 1 com achado (lista arquivo:linha:coluna), 2 em erro.
// Módulo próprio em tools/ (ADR 0007) e só stdlib, então não entra no grafo do produto.
package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// isBidiControl repete a lista de internal/domain/sanitize.go de propósito: o domínio é
// outro módulo e importá-lo daqui puxaria o go.mod do produto para dentro da ferramenta.
// O teste deste pacote percorre a mesma lista, e a divergência apareceria como caso faltando.
func isBidiControl(r rune) bool {
	switch {
	case r == 0x061C, r == 0x200E, r == 0x200F:
		return true
	case r >= 0x202A && r <= 0x202E:
		return true
	case r >= 0x2066 && r <= 0x2069:
		return true
	}
	return false
}

// skipExt são formatos binários do repo. O PDF hostil de fixture pode conter bidi de
// propósito (é entrada de teste do sanitizador), então não é texto que alguém revisa.
var skipExt = map[string]bool{".pdf": true, ".png": true, ".wasm": true, ".ico": true}

// Finding é um controle bidi achado. Coluna em runes, base 1, que é o que o editor mostra.
type Finding struct {
	Path      string
	Line, Col int
	Rune      rune
}

// scanBytes acha bidi num conteúdo já lido. Separado de scan para o teste não tocar disco.
func scanBytes(path string, data []byte) []Finding {
	// NUL nos primeiros 8 KiB é a mesma heurística do git para "arquivo binário".
	// Binário não é revisado como texto e pode conter qualquer byte; pular evita falso positivo.
	head := data
	if len(head) > 8192 {
		head = head[:8192]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return nil
	}
	var out []Finding
	line, col := 1, 0
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		data = data[size:]
		col++
		if r == '\n' {
			line, col = line+1, 0
			continue
		}
		// Byte inválido decodifica como RuneError e não é bidi; segue sem reprovar,
		// porque o gate é sobre controle bidi, não sobre codificação.
		if isBidiControl(r) {
			out = append(out, Finding{path, line, col, r})
		}
	}
	return out
}

// scan percorre root. .git fica fora: objetos do git são comprimidos e o histórico não é
// o que vai ser revisado agora.
func scan(root string) ([]Finding, error) {
	var out []Finding
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		// Só arquivo regular: symlink pode apontar para fora do repo.
		if !d.Type().IsRegular() || skipExt[strings.ToLower(filepath.Ext(p))] {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out = append(out, scanBytes(p, data)...)
		return nil
	})
	return out, err
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "uso: bidi-check <dir>")
		os.Exit(2)
	}
	found, err := scan(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "bidi-check: erro:", err)
		os.Exit(2)
	}
	for _, f := range found {
		// %U imprime U+202E: o achado aparece como texto, sem reproduzir o caractere no terminal.
		fmt.Printf("%s:%d:%d: controle bidi %U\n", f.Path, f.Line, f.Col, f.Rune)
	}
	if len(found) > 0 {
		fmt.Println("bidi-check: FALHA, controle bidi cru no repo (troque pelo escape \\uXXXX)")
		os.Exit(1)
	}
	fmt.Printf("bidi-check: ok (sem controle bidi em %s)\n", os.Args[1])
}

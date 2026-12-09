package vault

import (
	"os"
	"path/filepath"
	"testing"
)

// tempReal devolve um diretório temporário já resolvido. No macOS o t.TempDir() cai
// sob /var, que é link para /private/var; se o teste compara sem resolver, a
// igualdade falha por causa do sistema de arquivos, não do código sob teste.
func tempReal(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolver TempDir: %v", err)
	}
	return d
}

// escreve cria o arquivo e os diretórios pais; o teste fica legível com caminhos
// longos sem repetir MkdirAll em cada caso.
func escreve(t *testing.T, caminho string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(caminho), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(caminho, []byte("x"), 0o644); err != nil {
		t.Fatalf("escrever: %v", err)
	}
	return caminho
}

func diretorio(t *testing.T, caminho string) string {
	t.Helper()
	if err := os.MkdirAll(caminho, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	return caminho
}

// link cria um link simbólico; é o único jeito de provar que Acha resolve o
// destino real e não o caminho que o usuário clicou.
func link(t *testing.T, alvo, nome string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(nome), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Symlink(alvo, nome); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	return nome
}

func TestAcha(t *testing.T) {
	t.Run("pdf dentro do vault", func(t *testing.T) {
		base := tempReal(t)
		vault := diretorio(t, filepath.Join(base, "v"))
		diretorio(t, filepath.Join(vault, ".obsidian"))
		pdf := escreve(t, filepath.Join(vault, "a.pdf"))

		raiz, ok := Acha(pdf)
		if !ok || raiz != vault {
			t.Fatalf("Acha = (%q, %v); quer (%q, true)", raiz, ok, vault)
		}
	})

	t.Run("pdf em subpasta funda", func(t *testing.T) {
		base := tempReal(t)
		vault := diretorio(t, filepath.Join(base, "v"))
		diretorio(t, filepath.Join(vault, ".obsidian"))
		pdf := escreve(t, filepath.Join(vault, "a", "b", "c", "d", "e", "f", "doc.pdf"))

		raiz, ok := Acha(pdf)
		if !ok || raiz != vault {
			t.Fatalf("Acha = (%q, %v); quer (%q, true)", raiz, ok, vault)
		}
	})

	t.Run("pdf fora de qualquer vault", func(t *testing.T) {
		base := tempReal(t)
		pdf := escreve(t, filepath.Join(base, "fora", "doc.pdf"))

		if raiz, ok := Acha(pdf); ok {
			t.Fatalf("Acha = (%q, true); PDF sem .obsidian não pode achar vault", raiz)
		}
	})

	t.Run(".obsidian como arquivo não conta", func(t *testing.T) {
		base := tempReal(t)
		vault := diretorio(t, filepath.Join(base, "v"))
		escreve(t, filepath.Join(vault, ".obsidian"))
		pdf := escreve(t, filepath.Join(vault, "doc.pdf"))

		if raiz, ok := Acha(pdf); ok {
			t.Fatalf("Acha = (%q, true); .obsidian arquivo não é vault", raiz)
		}
	})

	t.Run(".obsidian arquivo no nível de perto é ignorado e sobe", func(t *testing.T) {
		base := tempReal(t)
		vault := diretorio(t, filepath.Join(base, "v"))
		diretorio(t, filepath.Join(vault, ".obsidian"))
		inner := diretorio(t, filepath.Join(vault, "inner"))
		escreve(t, filepath.Join(inner, ".obsidian"))
		pdf := escreve(t, filepath.Join(inner, "doc.pdf"))

		raiz, ok := Acha(pdf)
		if !ok || raiz != vault {
			t.Fatalf("Acha = (%q, %v); quer subir até (%q, true)", raiz, ok, vault)
		}
	})

	t.Run("vault aninhado vence o mais próximo", func(t *testing.T) {
		base := tempReal(t)
		outer := diretorio(t, filepath.Join(base, "outer"))
		diretorio(t, filepath.Join(outer, ".obsidian"))
		inner := diretorio(t, filepath.Join(outer, "inner"))
		diretorio(t, filepath.Join(inner, ".obsidian"))
		pdf := escreve(t, filepath.Join(inner, "doc.pdf"))

		raiz, ok := Acha(pdf)
		if !ok || raiz != inner {
			t.Fatalf("Acha = (%q, %v); quer (%q, true)", raiz, ok, inner)
		}
	})

	t.Run("link de dentro do vault apontando para pdf fora não conta", func(t *testing.T) {
		base := tempReal(t)
		vault := diretorio(t, filepath.Join(base, "v"))
		diretorio(t, filepath.Join(vault, ".obsidian"))
		fora := escreve(t, filepath.Join(base, "fora", "doc.pdf"))
		atalho := link(t, fora, filepath.Join(vault, "atalho.pdf"))

		if raiz, ok := Acha(atalho); ok {
			t.Fatalf("Acha = (%q, true); o real está fora, o link não pode contar como dentro", raiz)
		}
	})

	t.Run("link de fora apontando para pdf dentro conta", func(t *testing.T) {
		base := tempReal(t)
		vault := diretorio(t, filepath.Join(base, "v"))
		diretorio(t, filepath.Join(vault, ".obsidian"))
		dentro := escreve(t, filepath.Join(vault, "sub", "doc.pdf"))
		atalho := link(t, dentro, filepath.Join(base, "fora", "atalho.pdf"))

		raiz, ok := Acha(atalho)
		if !ok || raiz != vault {
			t.Fatalf("Acha = (%q, %v); o real está dentro, quer (%q, true)", raiz, ok, vault)
		}
	})

	t.Run("nome com espaço e acento", func(t *testing.T) {
		base := tempReal(t)
		vault := diretorio(t, filepath.Join(base, "Minhas Notas"))
		diretorio(t, filepath.Join(vault, ".obsidian"))
		pdf := escreve(t, filepath.Join(vault, "Estágio", "Ação e Reação — rev 2.pdf"))

		raiz, ok := Acha(pdf)
		if !ok || raiz != vault {
			t.Fatalf("Acha = (%q, %v); quer (%q, true)", raiz, ok, vault)
		}
	})

	t.Run("arquivo inexistente é erro de I/O", func(t *testing.T) {
		base := tempReal(t)
		if raiz, ok := Acha(filepath.Join(base, "nao-existe.pdf")); ok {
			t.Fatalf("Acha = (%q, true) para arquivo inexistente", raiz)
		}
	})
}

func TestRelativo(t *testing.T) {
	t.Run("pdf dentro usa barra", func(t *testing.T) {
		base := tempReal(t)
		vault := diretorio(t, filepath.Join(base, "v"))
		pdf := escreve(t, filepath.Join(vault, "sub", "a b é.pdf"))

		rel, ok := Relativo(vault, pdf)
		if !ok || rel != "sub/a b é.pdf" {
			t.Fatalf("Relativo = (%q, %v); quer (%q, true)", rel, ok, "sub/a b é.pdf")
		}
	})

	t.Run("pdf fora da raiz", func(t *testing.T) {
		base := tempReal(t)
		vault := diretorio(t, filepath.Join(base, "v"))
		pdf := escreve(t, filepath.Join(base, "fora", "doc.pdf"))

		if rel, ok := Relativo(vault, pdf); ok {
			t.Fatalf("Relativo = (%q, true); PDF fora não tem caminho relativo", rel)
		}
	})

	t.Run("irmão com prefixo igual ao da raiz não conta como dentro", func(t *testing.T) {
		base := tempReal(t)
		vault := diretorio(t, filepath.Join(base, "v"))
		pdf := escreve(t, filepath.Join(base, "v2", "doc.pdf"))

		if rel, ok := Relativo(vault, pdf); ok {
			t.Fatalf("Relativo = (%q, true); 'v2' não está dentro de 'v'", rel)
		}
	})

	t.Run("nome que começa com .. continua dentro", func(t *testing.T) {
		base := tempReal(t)
		vault := diretorio(t, filepath.Join(base, "v"))
		pdf := escreve(t, filepath.Join(vault, "..nota.pdf"))

		rel, ok := Relativo(vault, pdf)
		if !ok || rel != "..nota.pdf" {
			t.Fatalf("Relativo = (%q, %v); quer (%q, true)", rel, ok, "..nota.pdf")
		}
	})

	t.Run("link de dentro para fora não conta", func(t *testing.T) {
		base := tempReal(t)
		vault := diretorio(t, filepath.Join(base, "v"))
		fora := escreve(t, filepath.Join(base, "fora", "doc.pdf"))
		atalho := link(t, fora, filepath.Join(vault, "atalho.pdf"))

		if rel, ok := Relativo(vault, atalho); ok {
			t.Fatalf("Relativo = (%q, true); o real está fora", rel)
		}
	})

	t.Run("link de fora para dentro conta", func(t *testing.T) {
		base := tempReal(t)
		vault := diretorio(t, filepath.Join(base, "v"))
		dentro := escreve(t, filepath.Join(vault, "sub", "doc.pdf"))
		atalho := link(t, dentro, filepath.Join(base, "fora", "atalho.pdf"))

		rel, ok := Relativo(vault, atalho)
		if !ok || rel != "sub/doc.pdf" {
			t.Fatalf("Relativo = (%q, %v); quer (%q, true)", rel, ok, "sub/doc.pdf")
		}
	})
}

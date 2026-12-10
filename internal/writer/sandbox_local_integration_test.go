//go:build integration

package writer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"openlitepdf/internal/domain"
)

// TestSandbox_BinarioForaDaPastaTemporaria prova que o save funciona com o binário onde ele mora
// de verdade: solto numa pasta qualquer (CLI) ou dentro de um .app (app). WHY: buildBinario põe o
// binário em t.TempDir(), que fica sob /private/var/folders, pasta que o perfil libera inteira.
// Ali a partida do processo pode ler o que quiser perto do executável, e o teste passava enquanto
// o save real morria com SIGKILL (2026-12-09): a descoberta do bundle principal lia a pasta do
// executável, OpenLitePDF.app, Contents e Info.plist, e o getpwuid caía em /etc/passwd porque o
// mach-lookup do opendirectoryd é negado.
//
// HOW: copia o binário para uma pasta sob /private/tmp (fora da allowlist), monta também o layout
// de .app, e roda o caso feliz com a pasta atual nessa mesma pasta (fora da allowlist também).
// O que a partida lê depende do estado do macOS (filtro de log ligado ou não), então numa máquina
// sem esse estado o teste passa mesmo sem a correção; nesta ele reprovou antes dela.
func TestSandbox_BinarioForaDaPastaTemporaria(t *testing.T) {
	bin := buildBinario(t)
	dir, err := os.MkdirTemp("/private/tmp", "olp-sbx-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })

	solto := filepath.Join(dir, "openlitepdf")
	copia(t, bin, solto)

	app := filepath.Join(dir, "OpenLitePDF.app", "Contents")
	if err := os.MkdirAll(filepath.Join(app, "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Info.plist mínimo: o CoreFoundation só reconhece o bundle se o arquivo existir.
	plist := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>` +
		`<key>CFBundleIdentifier</key><string>dev.openlitepdf.teste</string>` +
		`<key>CFBundleExecutable</key><string>OpenLitePDF</string></dict></plist>`
	if err := os.WriteFile(filepath.Join(app, "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	noApp := filepath.Join(app, "MacOS", "OpenLitePDF")
	copia(t, bin, noApp)

	pdf := basicPDFAbs(t)
	t.Chdir(dir)
	for nome, exe := range map[string]string{"solto": solto, "app": noApp} {
		t.Run(nome, func(t *testing.T) {
			_, err := Supervisor{Exe: exe}.Write(context.Background(), abreOriginal(t, pdf), tmpVazio(t), pedidoHighlight())
			if err != nil {
				t.Fatalf("save com binário em %s: %v", exe, err)
			}
		})
	}
}

// TestSandbox_VizinhoDoExecutavelContinuaNegado prova que o bloco de bundle é literal: ler um
// arquivo ao lado do executável (não a pasta) ainda mata o worker. Sem isto, trocar o literal por
// subpath liberaria a pasta inteira de quem instalou o binário, e nenhum outro teste notaria.
func TestSandbox_VizinhoDoExecutavelContinuaNegado(t *testing.T) {
	bin := buildBinario(t)
	dir, err := os.MkdirTemp("/private/tmp", "olp-sbx-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	exe := filepath.Join(dir, "openlitepdf")
	copia(t, bin, exe)
	vizinho := filepath.Join(dir, "segredo.txt")
	if err := os.WriteFile(vizinho, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OLP_TEST_WORKER_READ", vizinho)
	_, err = Supervisor{Exe: exe}.Write(context.Background(), abreOriginal(t, basicPDF), tmpVazio(t), pedidoHighlight())
	if !errors.Is(err, domain.ErrWorkerKilled) {
		t.Fatalf("leitura de %s: quer ErrWorkerKilled (bundle só com literal), veio %v", vizinho, err)
	}
}

func copia(t *testing.T, de, para string) {
	t.Helper()
	b, err := os.ReadFile(de)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(para, b, 0o755); err != nil {
		t.Fatal(err)
	}
}

// basicPDFAbs resolve basicPDF antes do t.Chdir, que muda a base dos caminhos relativos.
func basicPDFAbs(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(basicPDF)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

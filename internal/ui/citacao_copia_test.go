package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"openlitepdf/internal/domain"
)

// AC10.6/AC10.7: montaCitacao decide o formato sozinha. Com vault achado e PDF dentro, a
// referência vira wikilink do Obsidian; sem vault, ou com PDF fora dele, cai no simples. O
// teste roda a função pura sobre diretório temporário, sem janela nem clipboard.

// vaultComPdfDentro cria raiz/.obsidian e raiz/notas/basic.pdf, e devolve os dois caminhos.
func vaultComPdfDentro(t *testing.T) (raiz, pdf string) {
	t.Helper()
	raiz = t.TempDir()
	if err := os.Mkdir(filepath.Join(raiz, ".obsidian"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(raiz, "notas")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	pdf = filepath.Join(dir, "basic.pdf")
	if err := os.WriteFile(pdf, []byte("%PDF"), 0o644); err != nil {
		t.Fatal(err)
	}
	return raiz, pdf
}

// TestMontaCitacaoObsidianComPdfDentro prova o formato Obsidian com o caminho relativo em "/".
// WHY a comparação com FormataCitacao direto: a função de UI não pode inventar um formato
// próprio; tem de produzir exatamente o que o domínio produz para o mesmo Citacao.
func TestMontaCitacaoObsidianComPdfDentro(t *testing.T) {
	raiz, pdf := vaultComPdfDentro(t)
	got := montaCitacao(pdf, "trecho", "", 3, raiz, true)
	want, _ := domain.FormataCitacao(domain.Citacao{
		Trecho: "trecho", Arquivo: "basic.pdf", Pagina: 3,
		Formato: domain.FormatoObsidian, Alvo: "notas/basic.pdf",
	})
	if got != want {
		t.Fatalf("montaCitacao = %q\nquer      %q", got, want)
	}
	if !strings.Contains(got, "[[notas/basic.pdf#page=3|basic, p. 3]]") {
		t.Fatalf("referência Obsidian ausente: %q", got)
	}
}

// TestMontaCitacaoSemVaultViraSimples é o negativo do AC10.7: sem vault achado, a referência
// é o texto simples, nunca wikilink. Mutante "formato sem vault vira Obsidian" reprova aqui.
func TestMontaCitacaoSemVaultViraSimples(t *testing.T) {
	raiz, pdf := vaultComPdfDentro(t)
	got := montaCitacao(pdf, "trecho", "", 3, raiz, false)
	if strings.Contains(got, "[[") {
		t.Fatalf("sem vault a citação não pode ter wikilink: %q", got)
	}
	if !strings.Contains(got, "> — basic.pdf, p. 3") {
		t.Fatalf("referência simples ausente: %q", got)
	}
}

// TestMontaCitacaoPdfForaDoVaultVireSimples cobre o PDF fora da raiz achada: o vault existe, mas
// o arquivo não está dentro dele, então o formato cai no simples.
func TestMontaCitacaoPdfForaDoVaultVireSimples(t *testing.T) {
	raiz, _ := vaultComPdfDentro(t)
	fora := filepath.Join(t.TempDir(), "outro.pdf")
	if err := os.WriteFile(fora, []byte("%PDF"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := montaCitacao(fora, "trecho", "", 1, raiz, true)
	if strings.Contains(got, "[[") {
		t.Fatalf("PDF fora do vault não pode virar wikilink: %q", got)
	}
	if !strings.Contains(got, "> — outro.pdf, p. 1") {
		t.Fatalf("referência simples ausente: %q", got)
	}
}

// TestMontaCitacaoTextoHostilNaoQuebra prova que o trecho e a nota passam pelo mesmo caminho de
// sanitização do domínio: quebra de linha no trecho não pode gerar linha sem "> ".
func TestMontaCitacaoTextoHostilNaoQuebra(t *testing.T) {
	raiz, pdf := vaultComPdfDentro(t)
	got := montaCitacao(pdf, "linha um\nlinha dois [[x]]", "nota\nsolta", 2, raiz, true)
	for _, linha := range strings.Split(got, "\n") {
		if linha != "" && !strings.HasPrefix(linha, ">") {
			t.Fatalf("linha sem prefixo de citação: %q em\n%s", linha, got)
		}
	}
}

package gravacao

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/store"
	"openlitepdf/internal/ui/edicao"
	"openlitepdf/internal/worker"
	"openlitepdf/internal/writer/fake"
)

// novoAdaptador prepara um Documento em disco com `orig`, um store de backup temporário e um
// writer fake que grava `saida` no temporário. Devolve o adaptador e o writer para o teste contar
// as chamadas.
func novoAdaptador(t *testing.T, orig, saida []byte) (*Adaptador, *fake.Writer) {
	t.Helper()
	dir := t.TempDir()
	caminho := filepath.Join(dir, "doc.pdf")
	if err := os.WriteFile(caminho, orig, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	sha, err := store.FileSHA256(caminho)
	if err != nil {
		t.Fatalf("FileSHA256: %v", err)
	}
	w := &fake.Writer{Bytes: saida}
	inst := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	return &Adaptador{
		Saver:   store.Saver{Writer: w, Root: t.TempDir(), Now: func() time.Time { return inst }},
		Caminho: caminho,
		SHA:     sha,
		Agora:   func() time.Time { return inst },
	}, w
}

// marcacaoValida é uma marca de texto simples, sem duplicata possível porque o Inspect do store é nil.
func marcacaoValida(txt string) edicao.Pedido {
	return edicao.Pedido{Anotacao: domain.Annotation{
		Page:  1,
		Type:  domain.Highlight,
		Quads: []domain.Quad{{10, 10, 50, 10, 10, 20, 50, 20}},
		Text:  txt,
	}}
}

// Dois saves seguidos: o segundo tem de usar o SHA que o primeiro deixou no disco. Sem isso o store
// reprova o segundo com ErrDiskChanged, mesmo sem nada ter mudado por fora.
func TestDoisSavesEncadeiamSHA(t *testing.T) {
	// WHY o writer escreve orig + incremento: o store exige que o original seja prefixo exato do
	// temporário (gravação incremental). Bytes sem esse prefixo viram "gravação não incremental".
	orig := []byte("%PDF-1.7 original")
	b1 := append(append([]byte{}, orig...), []byte("\n% marca um\n")...)
	a, w := novoAdaptador(t, orig, b1)

	if _, err := a.Grava(context.Background(), marcacaoValida("um")); err != nil {
		t.Fatalf("primeiro save: %v", err)
	}
	// O primeiro save trocou o arquivo: o segundo incremento parte de b1, não do original.
	w.Bytes = append(append([]byte{}, b1...), []byte("% marca dois\n")...)
	if _, err := a.Grava(context.Background(), marcacaoValida("dois")); err != nil {
		t.Fatalf("segundo save reprovado (SHA não encadeado?): %v", err)
	}
	if w.Calls != 2 {
		t.Fatalf("writer chamado %d vezes; quer 2", w.Calls)
	}
}

// Negativo: o SHA da abertura não pode valer para o segundo save depois que o primeiro gravou.
// Reenvia o SHA original e prova que o store reprova. Se o adaptador ignorasse o Result, este
// teste ficaria verde e o caminho feliz do encadeamento não estaria provado.
func TestSHADesatualizadoReprova(t *testing.T) {
	orig := []byte("%PDF-1.7 original")
	b1 := append(append([]byte{}, orig...), []byte("\n% um\n")...)
	a, w := novoAdaptador(t, orig, b1)
	shaOriginal := a.SHA

	if _, err := a.Grava(context.Background(), marcacaoValida("um")); err != nil {
		t.Fatalf("primeiro save: %v", err)
	}
	a.SHA = shaOriginal // simula o adaptador esquecendo o SHA novo
	w.Bytes = append(append([]byte{}, b1...), []byte("% dois\n")...)
	if _, err := a.Grava(context.Background(), marcacaoValida("dois")); err == nil {
		t.Fatal("segundo save com SHA antigo foi aceito; o store deveria recusar")
	}
}

// Negativo de mapeamento: tipo do domínio sem nome no worker é erro, e o writer não é chamado.
func TestTipoDesconhecidoNaoGrava(t *testing.T) {
	a, w := novoAdaptador(t, []byte("%PDF-1.7"), []byte("x"))
	ruim := edicao.Pedido{Anotacao: domain.Annotation{Page: 1, Type: domain.AnnotType(99)}}
	if _, err := a.Grava(context.Background(), ruim); err == nil {
		t.Fatal("tipo 99 aceito")
	}
	if w.Calls != 0 {
		t.Fatalf("writer chamado %d vezes para tipo inválido", w.Calls)
	}
}

// Data do pedido sai no formato do PDF em UTC, sem depender do fuso da máquina.
func TestDataDoPedidoEmUTC(t *testing.T) {
	req, err := pedidoDe(marcacaoValida("x").Anotacao, time.Date(2026, 12, 1, 10, 5, 7, 0, time.FixedZone("X", 3600*5)))
	if err != nil {
		t.Fatalf("pedidoDe: %v", err)
	}
	if want := "D:20261201050507Z"; req.Date != want {
		t.Fatalf("Date = %q; quer %q", req.Date, want)
	}
}

// F-05: o rename já publicou o arquivo quando só o fsync do diretório falha. O Result com o SHA novo
// vem junto com ErrSyncDiretorio; o adaptador guarda o SHA, só loga e devolve nil. O segundo save
// tem de partir do SHA novo: o teste prova isso pelo openSHA que chega ao store.
func TestSyncDiretorioGuardaSHANovo(t *testing.T) {
	a, _ := novoAdaptador(t, []byte("%PDF-1.7"), []byte("x"))
	shaAbertura := a.SHA
	var openSHAs []string
	a.salva = func(_ context.Context, _ store.Saver, _, sha string, _ worker.Request) (store.Result, error) {
		openSHAs = append(openSHAs, sha)
		if len(openSHAs) == 1 {
			return store.Result{SHA256: "sha-novo"}, fmt.Errorf("gravado, mas fsync: %w", store.ErrSyncDiretorio)
		}
		return store.Result{SHA256: "sha-terceiro"}, nil
	}
	if _, err := a.Grava(context.Background(), marcacaoValida("um")); err != nil {
		t.Fatalf("ErrSyncDiretorio com SHA novo deveria virar log e nil; veio %v", err)
	}
	if a.SHA != "sha-novo" {
		t.Fatalf("SHA do adaptador = %q; quer o SHA novo do Result", a.SHA)
	}
	if _, err := a.Grava(context.Background(), marcacaoValida("dois")); err != nil {
		t.Fatalf("segundo save: %v", err)
	}
	if len(openSHAs) != 2 || openSHAs[0] != shaAbertura || openSHAs[1] != "sha-novo" {
		t.Fatalf("openSHAs = %v; quer [%s sha-novo]", openSHAs, shaAbertura)
	}
}

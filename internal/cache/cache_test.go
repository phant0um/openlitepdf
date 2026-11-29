package cache

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"openlitepdf/internal/domain"
)

// Os testes cobrem AC7.2 e AC7.3 e a recuperação de checksum do spike A15. Cada teste
// planta o estado ruim (modo errado, symlink, arquivo no lugar, cache corrompido) e exige
// o comportamento certo; um teste que só confere o caminho feliz não pegaria regressão.

func modo(t *testing.T, p string) fs.FileMode {
	t.Helper()
	info, err := os.Lstat(p)
	if err != nil {
		t.Fatalf("lstat %s: %v", p, err)
	}
	return info.Mode().Perm()
}

// Ensure cria a pasta e o pai com 0700. O pai também é conferido porque a regra é "só o que
// eu criei", e o pai OpenLitePDF é criado pelo próprio Ensure neste caso.
func TestEnsureCriaComPermissao0700(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "x", "OpenLitePDF", "wazero")
	if err := Ensure(dir); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if got := modo(t, dir); got != 0o700 {
		t.Errorf("modo do cache = %o, esperado 0700", got)
	}
	if got := modo(t, filepath.Dir(dir)); got != 0o700 {
		t.Errorf("modo do pai OpenLitePDF = %o, esperado 0700", got)
	}
}

// Rodar Ensure de novo não pode falhar nem mudar nada: o app chama a cada execução.
func TestEnsureIdempotente(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "OpenLitePDF", "wazero")
	if err := Ensure(dir); err != nil {
		t.Fatalf("primeira chamada: %v", err)
	}
	if err := Ensure(dir); err != nil {
		t.Fatalf("segunda chamada: %v", err)
	}
	if got := modo(t, dir); got != 0o700 {
		t.Errorf("modo depois da segunda chamada = %o, esperado 0700", got)
	}
}

// Pasta pré-existente insegura é RECUSADA e não consertada: o usuário decide o que fazer
// com a pasta dele. Se o modo mudasse, Ensure estaria alterando permissão alheia.
func TestEnsureRecusaPastaPreExistenteInsegura(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "OpenLitePDF", "wazero")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// MkdirAll aplica o umask; chmod explícito garante o 0755 que o teste precisa.
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	err := Ensure(dir)
	if !errors.Is(err, domain.ErrCacheInsecure) {
		t.Fatalf("erro = %v, esperado ErrCacheInsecure", err)
	}
	if got := modo(t, dir); got != 0o755 {
		t.Errorf("modo mudou para %o; Ensure não pode consertar pasta alheia", got)
	}
}

// Symlink no lugar do cache é recusado: outro usuário poderia apontar o cache para uma
// pasta dele e fazer o app gravar lá.
func TestEnsureRecusaSymlink(t *testing.T) {
	base := t.TempDir()
	alvo := filepath.Join(base, "alvo")
	if err := os.Mkdir(alvo, 0o700); err != nil {
		t.Fatal(err)
	}
	pai := filepath.Join(base, "OpenLitePDF")
	if err := os.Mkdir(pai, 0o700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(pai, "wazero")
	if err := os.Symlink(alvo, dir); err != nil {
		t.Fatal(err)
	}
	if err := Ensure(dir); !errors.Is(err, domain.ErrCacheInsecure) {
		t.Fatalf("erro = %v, esperado ErrCacheInsecure para symlink", err)
	}
}

// Arquivo comum no lugar do diretório também é recusado: o wazero não gravaria ali.
func TestEnsureRecusaArquivoComum(t *testing.T) {
	base := t.TempDir()
	pai := filepath.Join(base, "OpenLitePDF")
	if err := os.Mkdir(pai, 0o700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(pai, "wazero")
	if err := os.WriteFile(dir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Ensure(dir); !errors.Is(err, domain.ErrCacheInsecure) {
		t.Fatalf("erro = %v, esperado ErrCacheInsecure para arquivo comum", err)
	}
}

// Reset apaga o conteúdo corrompido e devolve a pasta vazia e 0700. É o caminho que o
// spike A15 exige: sem isso o wazero falha em toda execução até alguém apagar à mão.
func TestResetApagaConteudoERecriaVazio(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "OpenLitePDF", "wazero")
	if err := Ensure(dir); err != nil {
		t.Fatal(err)
	}
	lixo := filepath.Join(dir, "compilado")
	if err := os.WriteFile(lixo, []byte("corrompido"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Reset(dir); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if _, err := os.Lstat(lixo); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("arquivo corrompido sobreviveu ao Reset: %v", err)
	}
	entradas, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entradas) != 0 {
		t.Errorf("cache depois do Reset tem %d entradas, esperado 0", len(entradas))
	}
	if got := modo(t, dir); got != 0o700 {
		t.Errorf("modo depois do Reset = %o, esperado 0700", got)
	}
}

// Reset só apaga o cache do OpenLitePDF. Com caminho que não termina em OpenLitePDF/wazero,
// RemoveAll apagaria dado do usuário; o sentinela precisa sobreviver à recusa.
func TestResetRecusaCaminhoQueNaoEhOCache(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "outro", "cache")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	sentinela := filepath.Join(dir, "dado-do-usuario")
	if err := os.WriteFile(sentinela, []byte("importante"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Reset(dir); err == nil {
		t.Fatal("Reset aceitou caminho que não é o cache")
	}
	if _, err := os.Lstat(sentinela); err != nil {
		t.Errorf("Reset apagou arquivo fora do cache: %v", err)
	}
}

// Compilação ok de primeira não toca no cache: se Reset rodasse aqui, o cache bom seria
// jogado fora em toda execução e a recompilação viraria custo permanente.
func TestWithRecoveryNaoLimpaQuandoCompilaDePrimeira(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "OpenLitePDF", "wazero")
	if err := Ensure(dir); err != nil {
		t.Fatal(err)
	}
	sentinela := filepath.Join(dir, "bom")
	if err := os.WriteFile(sentinela, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	chamadas := 0
	err := WithRecovery(dir, func(string) error { chamadas++; return nil })
	if err != nil {
		t.Fatalf("WithRecovery: %v", err)
	}
	if chamadas != 1 {
		t.Errorf("compile chamado %d vezes, esperado 1", chamadas)
	}
	if _, err := os.Lstat(sentinela); err != nil {
		t.Errorf("cache foi limpado mesmo com compilação ok: %v", err)
	}
}

// Primeira falha com cache corrompido: WithRecovery apaga, recompila e devolve nil. O
// compile da 2ª chamada confere que o cache já está vazio, então prova a limpeza.
func TestWithRecoveryRecompilaAposFalha(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "OpenLitePDF", "wazero")
	if err := Ensure(dir); err != nil {
		t.Fatal(err)
	}
	chamadas := 0
	err := WithRecovery(dir, func(d string) error {
		chamadas++
		if chamadas == 1 {
			if err := os.WriteFile(filepath.Join(d, "corrompido"), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			return errors.New("compilationcache: checksum mismatch")
		}
		entradas, err := os.ReadDir(d)
		if err != nil {
			t.Fatal(err)
		}
		if len(entradas) != 0 {
			t.Errorf("segunda compilação viu %d entradas; cache não foi zerado", len(entradas))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WithRecovery: %v", err)
	}
	if chamadas != 2 {
		t.Errorf("compile chamado %d vezes, esperado 2", chamadas)
	}
}

// Falha persistente: o limite de uma repetição impede laço. Chamar 2 vezes e devolver o
// erro é o contrato; mais chamadas seria retry infinito.
func TestWithRecoveryLimitaARepeticaoAUma(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "OpenLitePDF", "wazero")
	if err := Ensure(dir); err != nil {
		t.Fatal(err)
	}
	chamadas := 0
	err := WithRecovery(dir, func(string) error { chamadas++; return errors.New("falha") })
	if err == nil {
		t.Fatal("WithRecovery devolveu nil com compile sempre falhando")
	}
	if chamadas != 2 {
		t.Errorf("compile chamado %d vezes, esperado exatamente 2", chamadas)
	}
}

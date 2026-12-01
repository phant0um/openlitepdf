// Package cache guarda o cache de compilação do wazero em uma pasta que só o dono acessa.
//
// O cache é descartável: o spike F3 (A15) provou que o wazero não se recupera de cache
// corrompido. Por isso o pacote tem duas garantias: a pasta é validada antes de uso (AC7.2,
// AC7.3) e uma falha de compilação dispara limpeza e uma recompilação (WithRecovery).
package cache

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"openlitepdf/internal/domain"
)

const (
	// 0700 porque o cache contém código compilado: outro usuário que escrevesse ali
	// faria o app executar código que ele escolheu.
	dirPerm  = 0o700
	appDir   = "OpenLitePDF"
	cacheDir = "wazero"
)

// DefaultDir devolve ~/Library/Caches/OpenLitePDF/wazero no macOS. os.UserCacheDir segue
// a convenção de cada SO, em vez de hard-codar o caminho do macOS.
func DefaultDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("localizar pasta de cache do usuário: %w", err)
	}
	return filepath.Join(base, appDir, cacheDir), nil
}

// Ensure cria a pasta com 0700 e confere que ela é segura antes de devolver nil.
//
// MkdirAll aplica o umask, então o modo final pode não ser 0700. Por isso o chmod roda só
// nos diretórios criados agora: uma pasta que já existia é do usuário e é recusada, não
// consertada, como manda AC7.3.
func Ensure(dir string) error {
	criados := diretoriosFaltando(dir)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		// Arquivo comum no lugar faz MkdirAll falhar com erro de I/O. A causa que o
		// usuário precisa ver é a pasta insegura, então validar vem antes do erro cru.
		if verr := validar(dir); verr != nil {
			return verr
		}
		return fmt.Errorf("criar cache %s: %w", dir, err)
	}
	for _, p := range criados {
		if err := os.Chmod(p, dirPerm); err != nil {
			return fmt.Errorf("ajustar permissão de %s: %w", p, err)
		}
	}
	return validar(dir)
}

// diretoriosFaltando lista os caminhos de dir até a raiz que ainda não existem. Usa os.Lstat
// direto (não o seam) porque é bookkeeping de criação, não a checagem de segurança.
func diretoriosFaltando(dir string) []string {
	var faltando []string
	for p := dir; ; p = filepath.Dir(p) {
		if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			break
		}
		faltando = append(faltando, p)
		if filepath.Dir(p) == p {
			break
		}
	}
	return faltando
}

// validar recusa o que não é um diretório próprio com 0700. Lstat (não Stat) porque um
// symlink precisa aparecer como link: se Stat seguisse o link, a checagem olharia o alvo,
// que pode ser de outro usuário.
func validar(dir string) error {
	info, err := lstat(dir)
	if err != nil {
		return fmt.Errorf("%w: não consegui verificar %s: %v", domain.ErrCacheInsecure, dir, err)
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return inseguro(dir, "é um link simbólico, esperado diretório")
	}
	if !info.IsDir() {
		return inseguro(dir, "não é diretório")
	}
	// Bits setuid, setgid e sticky também contam: um diretório com eles não é 0700 puro.
	if info.Mode().Perm() != dirPerm || info.Mode()&(fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky) != 0 {
		return inseguro(dir, fmt.Sprintf("permissão %04o, esperada 0700", info.Mode().Perm()))
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return inseguro(dir, "dono não verificável nesta plataforma")
	}
	if st.Uid != uint32(os.Getuid()) {
		return inseguro(dir, fmt.Sprintf("dono uid %d, esperado uid %d", st.Uid, os.Getuid()))
	}
	return nil
}

// inseguro embrulha ErrCacheInsecure com a causa concreta. A causa vai na mensagem porque o
// doctor mostra esse texto ao usuário (AC7.2): "permissão 0755" aponta o conserto.
func inseguro(dir, motivo string) error {
	return fmt.Errorf("%w: %s: %s", domain.ErrCacheInsecure, dir, motivo)
}

// Reset apaga o cache e recria a pasta vazia e segura. Antes do RemoveAll há três guardas,
// porque RemoveAll com caminho errado apagaria dado do usuário: o último componente é
// "wazero", o pai é "OpenLitePDF", e a pasta passa em validar.
func Reset(dir string) error {
	if filepath.Base(dir) != cacheDir || filepath.Base(filepath.Dir(dir)) != appDir {
		return fmt.Errorf("recusei apagar %s: o caminho não é o cache do OpenLitePDF", dir)
	}
	if _, err := lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return Ensure(dir)
	}
	if err := validar(dir); err != nil {
		return fmt.Errorf("recusei apagar: %w", err)
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("apagar cache %s: %w", dir, err)
	}
	return Ensure(dir)
}

// WithRecovery roda compile e, se falhar, limpa o cache e tenta uma única vez mais. O limite
// de uma repetição evita laço: se o cache limpo ainda falha, o problema não é o cache.
// Se a própria limpeza falhar, devolvemos os dois erros juntos para o usuário ver a causa.
func WithRecovery(dir string, compile func(dir string) error) error {
	return WithRecoveryNotify(dir, compile, nil)
}

// WithRecoveryNotify é WithRecovery com aviso: quando a recuperação acontece, chama onRecover
// com a causa da primeira falha. WHY aviso e não só log: o doctor precisa dizer que o cache foi
// recriado (AC7.3, "doctor aponta"), e o app segue com exit 0 porque se recuperou. onRecover nil
// mantém o comportamento silencioso de antes.
func WithRecoveryNotify(dir string, compile func(dir string) error, onRecover func(cause error)) error {
	primeiraFalha := compile(dir)
	if primeiraFalha == nil {
		return nil
	}
	if errReset := Reset(dir); errReset != nil {
		return errors.Join(
			fmt.Errorf("compilar wazero: %w", primeiraFalha),
			fmt.Errorf("limpar cache: %w", errReset),
		)
	}
	if segundaFalha := compile(dir); segundaFalha != nil {
		return fmt.Errorf("compilar wazero depois de limpar o cache (primeira falha: %v): %w", primeiraFalha, segundaFalha)
	}
	if onRecover != nil {
		onRecover(primeiraFalha)
	}
	return nil
}

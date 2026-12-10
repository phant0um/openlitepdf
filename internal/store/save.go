package store

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/worker"
	"openlitepdf/internal/writer"
)

// Saver grava a anotação no Documento. A ordem dos passos (Save) é a própria garantia: cada
// verificação roda antes do que ela protege, e o original só muda por um rename no fim.
type Saver struct {
	Writer writer.AnnotWriter
	Root   string           // raiz do backup (DefaultRoot em produção)
	Now    func() time.Time // nil usa time.Now; o teste fixa o instante
	// AllowDuplicate grava mesmo quando já existe a mesma anotação visível (`--allow-duplicate`).
	AllowDuplicate bool
	// Inspect lê as anotações do documento para a checagem de duplicata. Nil desliga a checagem:
	// o save grava sempre. WHY nil existe: o store roda sem pdfium nos testes unitários e no
	// caminho de quem não tem o motor; o CLI sempre passa um Inspector.
	Inspect Inspector
	// Verify confere o temporário com o PDFium antes do rename (F-12/F-13): as mesmas páginas e
	// uma anotação a mais na página do pedido. Nil desliga a conferência; a produção sempre passa
	// o mesmo pdfiumInspector. WHY campo separado de Inspect: a duplicata e a conferência pedem
	// contagens diferentes, e os testes da duplicata usam um Inspect que não conta páginas.
	Verify Inspector
}

// Result é o que sobra de um save bem-sucedido. SHA256 vira o openSHA do próximo save:
// sem ele, a segunda gravação na mesma sessão falharia com ErrDiskChanged por culpa nossa.
type Result struct {
	Canonical string // caminho canônico gravado
	SHA256    string // hex do arquivo novo
	Backup    string // caminho do backup criado
	// Duplicate diz que a anotação já existia visível e nada foi gravado. Canonical e SHA256 são
	// os do original, sem mudança; Backup fica vazio, porque não houve gravação.
	Duplicate bool
	// Rewritten diz que o PDF foi reescrito por inteiro e a assinatura, se havia, foi invalidada.
	// A CLI avisa isso ao usuário (AC4.6), porque o arquivo novo não é incremento do antigo.
	Rewritten bool
}

// chunk é o tamanho do bloco da comparação de prefixo. WHY bloco e não ReadFile: um PDF de
// até 500 MB não deve ocupar memória inteira só para ser comparado byte a byte.
const chunk = 64 << 10

// Save grava req sobre o Documento em path. openSHA é o sha256 que a abertura viu; qualquer
// divergência com o disco aborta antes de criar backup ou temporário.
//
// Em caso de erro, o original fica intacto: a única escrita nele é o rename do último passo.
// O backup pode sobrar nos erros depois do passo 5, de propósito: é cópia do original, não
// muda nada, e a rotação já cuida do teto.
func (s Saver) Save(ctx context.Context, path, openSHA string, req worker.Request) (res Result, err error) {
	// WHY defer no topo: roda por último, depois de todos os defers de limpeza, e troca o erro
	// final num ponto só. Qualquer retorno desta função passa por ele, inclusive o ctx.Err() inicial.
	defer func() { err = porCausa(ctx, err) }()

	// WHY antes de tudo: com o contexto já cancelado, não há backup, temporário nem processo.
	if err = ctx.Err(); err != nil {
		return Result{}, err
	}
	if s.Writer == nil || s.Root == "" {
		return Result{}, errors.New("save sem writer ou raiz de backup")
	}
	now := s.Now
	if now == nil {
		now = time.Now
	}

	// Passo 1. Resolve symlink antes de tudo: a escrita vai para o alvo, e o backup e o
	// temporário precisam ficar no diretório do alvo, não no do atalho.
	canon, err := Canonical(path)
	if err != nil {
		return Result{}, err
	}

	// Passo 2. O original abre com O_NONBLOCK porque há uma janela entre Canonical e este
	// open: quem troca o arquivo por um FIFO nessa janela faria o open bloquear para sempre.
	orig, info, err := abreRegular(canon)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = orig.Close() }()

	// Passo 3. Antes de qualquer escrita. access() usa o uid real, então confere o que o
	// usuário pode fazer, sem depender do modo que o umask deixou.
	if err = unix.Access(canon, unix.W_OK); err != nil {
		return Result{}, fmt.Errorf("%s: %w", canon, domain.ErrReadOnly)
	}

	// Passo 4. Hash dos bytes do próprio fd, não de um segundo open: o que foi conferido é o
	// que o worker vai ler. Sem backup e sem temporário, a divergência não deixa rastro.
	h := sha256.New()
	origLen, err := io.Copy(h, orig)
	if err != nil {
		return Result{}, fmt.Errorf("ler original: %w", err)
	}
	if hex.EncodeToString(h.Sum(nil)) != openSHA {
		return Result{}, fmt.Errorf("%s: %w", canon, domain.ErrDiskChanged)
	}
	if _, err = orig.Seek(0, io.SeekStart); err != nil {
		return Result{}, fmt.Errorf("voltar original: %w", err)
	}

	// Passo 4b. Duplicata roda depois do sha (o que foi conferido é o que será lido) e antes do
	// backup: se já existe, não há nada a gravar, e backup ou temporário seriam lixo. WHY o
	// AllowDuplicate pula a checagem por inteiro: a decisão já foi tomada pelo usuário.
	// WHY exclusão pula a duplicata: duplicata é "a anotação já existe, não grave outra". Excluir não
	// grava anotação nova, então a checagem não se aplica e uma exclusão nunca cairia nela.
	if s.Inspect != nil && !s.AllowDuplicate && !req.Excluir {
		dup, derr := duplicata(ctx, orig, s.Inspect, req)
		if derr != nil {
			return Result{}, derr
		}
		if dup {
			return Result{Canonical: canon, SHA256: openSHA, Duplicate: true}, nil
		}
		if _, err = orig.Seek(0, io.SeekStart); err != nil {
			return Result{}, fmt.Errorf("voltar original: %w", err)
		}
	}

	// Passo 5. Só agora o backup é criado; o cancelamento já foi checado no início, e este
	// segundo check cobre o tempo gasto no hash de um arquivo grande.
	if err = ctx.Err(); err != nil {
		return Result{}, err
	}
	backup, err := Backup(s.Root, canon, now())
	if err != nil {
		return Result{}, err
	}

	// Passo 6. O temporário nasce ao lado do alvo porque rename só é atômico dentro do mesmo
	// sistema de arquivos. O defer limpa o temporário em qualquer erro daqui em diante.
	tmp, err := createTemp(filepath.Dir(canon), rand.Reader)
	if err != nil {
		return Result{}, err
	}
	tmpPath := tmp.Name()
	published := false
	defer func() {
		_ = tmp.Close()
		if err != nil && !published {
			_ = os.Remove(tmpPath)
		}
	}()

	// Passo 7. O worker recebe o original pelo fd 4 e grava o incremento no fd 5. Seek 0
	// vem antes porque o Backup e o hash moveram o cursor do original.
	if _, err = orig.Seek(0, io.SeekStart); err != nil {
		return Result{}, fmt.Errorf("voltar original: %w", err)
	}
	outcome, err := s.Writer.Write(ctx, orig, tmp, req)
	if err != nil {
		return Result{}, err
	}
	// WHY recusar aqui, antes da releitura: o worker reescreveu sem consentimento, e nada do
	// que vem depois (disco, prefixo) corrige isso. O temporário sai pelo defer; o backup
	// fica, como em todo save.
	if outcome.Rewritten && !req.Rewrite {
		return Result{}, fmt.Errorf("worker reescreveu o PDF sem consentimento: %w", domain.ErrWorkerProtocol)
	}

	// Passo 8. Outro programa pode ter salvo o arquivo enquanto o worker rodava. A releitura
	// abre o caminho de novo, e não o fd, para enxergar um arquivo trocado por rename.
	// WHY antes da prova de prefixo (troca em relação ao plano, que põe a prova primeiro): a
	// prova compara o fd com o temporário. Se o arquivo foi trocado, a comparação falharia e o
	// erro diria "não incremental", que é falso: a causa é o arquivo mudado.
	disco, err := FileSHA256(canon)
	if err != nil {
		return Result{}, fmt.Errorf("reler original: %w", err)
	}
	if disco != openSHA {
		return Result{}, fmt.Errorf("%s: %w", canon, domain.ErrDiskChanged)
	}

	// Passo 9. Anotação incremental significa que o original é prefixo exato do novo arquivo.
	// Só tamanho maior não basta: um worker que reescrevesse o PDF inteiro teria tamanho
	// maior e não seria incremento, então a comparação de bytes é o que prova.
	tmpLen, err := fileSize(tmp)
	if err != nil {
		return Result{}, fmt.Errorf("tamanho do temporário: %w", err)
	}
	if outcome.Rewritten {
		// WHY sem prova de prefixo: numa reescrita o original não é prefixo do novo arquivo, e
		// exigir isso reprovaria o próprio ramo que o usuário autorizou. O que dá para provar é
		// que o worker entregou algo; um temporário vazio não é PDF nenhum.
		if tmpLen == 0 {
			return Result{}, fmt.Errorf("reescrita com temporário vazio: %w", domain.ErrWorkerProtocol)
		}
	} else {
		if tmpLen <= origLen {
			return Result{}, fmt.Errorf("%s: %w", canon, domain.ErrNotIncremental)
		}
		ok, err := isPrefix(orig, tmp, origLen)
		if err != nil {
			return Result{}, fmt.Errorf("conferir prefixo: %w", err)
		}
		if !ok {
			return Result{}, fmt.Errorf("%s: %w", canon, domain.ErrNotIncremental)
		}
	}

	// Hash do arquivo novo: sai aqui, com os bytes ainda no temporário, para não reabrir o
	// PDF depois do rename só para calcular o sha da abertura seguinte.
	newSHA, err := hashFile(tmp)
	if err != nil {
		return Result{}, fmt.Errorf("sha256 do temporário: %w", err)
	}

	// Passo 10. O temporário nasce com 0600, então o modo do original precisa ser copiado.
	// Perm() não leva setuid, setgid nem sticky: um arquivo com esses bits perderia o bit
	// na gravação. Aceito porque PDF de usuário não usa esses bits.
	if err = tmp.Chmod(info.Mode().Perm()); err != nil {
		return Result{}, fmt.Errorf("modo do temporário: %w", err)
	}
	if err = copiaXattrs(orig, tmp); err != nil {
		return Result{}, fmt.Errorf("copiar atributos estendidos: %w", err)
	}

	// Passo 11. Sync antes do rename: sem ele um crash deixaria o nome novo apontando para um
	// arquivo com zeros no lugar do PDF. O rename vai para canon, que já é o alvo resolvido,
	// então o symlink do usuário fica intacto. O fsync do diretório garante o próprio rename.
	if err = tmp.Sync(); err != nil {
		return Result{}, fmt.Errorf("gravar temporário no disco: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return Result{}, fmt.Errorf("fechar temporário: %w", err)
	}
	// Passo 11a. Conferência com o PDFium antes do rename, nos dois ramos (incremento e reescrita).
	// WHY aqui e não no worker: o worker reprovar a si mesmo não prova nada; o que vale é um leitor
	// independente abrir o arquivo que vai substituir o original. Sem o Verify (testes unitários
	// sem motor) a conferência fica desligada; a produção sempre passa um.
	// Erro aqui deixa o original intacto: o temporário sai pelo defer, porque published segue false.
	if s.Verify != nil {
		var delta int
		delta, err = deltaEsperado(req, outcome)
		if err != nil {
			return Result{}, err
		}
		if err = verificaTemporario(ctx, s.Verify, orig, tmpPath, req, delta); err != nil {
			return Result{}, err
		}
		// WHY a chave só na exclusão: a contagem acima não diz qual anotação saiu. Gravação nova já
		// é provada pela contagem +1 e pela duplicata, então o custo extra fica só onde a troca passa.
		if req.Excluir {
			if err = verificaChavesExclusao(ctx, s.Verify, orig, tmpPath, req); err != nil {
				return Result{}, err
			}
		}
	}
	if err = os.Rename(tmpPath, canon); err != nil {
		return Result{}, fmt.Errorf("publicar gravação: %w", err)
	}
	published = true
	out := Result{Canonical: canon, SHA256: newSHA, Backup: backup, Rewritten: outcome.Rewritten}
	if err = syncDirFn(filepath.Dir(canon)); err != nil {
		// WHY devolver o Result junto com o erro: o rename já trocou o arquivo no disco. Se o
		// chamador recebesse Result{} aqui, guardaria o SHA antigo e todo save seguinte reprovaria
		// com ErrDiskChanged, mesmo sem nada ter mudado. O erro continua avisando que a durabilidade
		// do rename não foi confirmada; quem grava o SHA novo decide se segue.
		return out, fmt.Errorf("gravado, mas fsync do diretório falhou (%w): %w", ErrSyncDiretorio, err)
	}

	// Passo 12. Result carrega o sha do arquivo novo para o próximo save da mesma sessão.
	return out, nil
}

// porCausa troca o erro de cancelamento genérico ("context canceled") pela causa do contexto,
// quando há uma. WHY: WithCancel responde só Canceled, e a causa (ErrInterrupted, com o sinal)
// é o que o chamador precisa para dizer ao usuário por que nada foi gravado. WHY só esse caso:
// qualquer outro erro (disco, protocolo, RSS) passa intacto, para não mascarar a falha real.
func porCausa(ctx context.Context, err error) error {
	if err == nil || !errors.Is(err, context.Canceled) {
		return err
	}
	causa := context.Cause(ctx)
	if causa == nil || errors.Is(causa, context.Canceled) {
		return err
	}
	return causa
}

// FileSHA256 calcula o sha256 do arquivo em path, para quem abre o Documento. Usa o mesmo
// open seguro do save: um FIFO no caminho falha sem bloquear.
func FileSHA256(path string) (string, error) {
	f, _, err := abreRegular(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return hashFile(f)
}

// abreRegular abre só para leitura e recusa o que não é arquivo regular. O O_NONBLOCK é o que
// impede o bloqueio: num FIFO, open sem ele espera um escritor que pode nunca chegar. O
// Fstat vem depois do open porque confere o que de fato foi aberto, não o que o caminho dizia.
func abreRegular(path string) (*os.File, fs.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("abrir original: %w", err)
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, fmt.Errorf("verificar original: %w", err)
	}
	if !fi.Mode().IsRegular() {
		_ = f.Close()
		return nil, nil, fmt.Errorf("%s não é arquivo regular", path)
	}
	return f, fi, nil
}

// createTemp cria o temporário com nome aleatório e O_EXCL. WHY O_EXCL: se alguém plantar um
// arquivo com o mesmo nome, a criação falha em vez de seguir o link ou truncar o arquivo
// alheio. WHY rnd injetável: o teste fixa o nome para provar o O_EXCL; em produção vem do
// crypto/rand, então o nome não é previsível para um atacante local.
//
// WHY prefixo fixo e não o nome do Documento (achado da revisão T034): ".<nome>.<16 hex>.tmp"
// soma 22 bytes ao nome. O APFS limita o nome a 255 bytes, então um PDF com nome de 234 bytes
// ou mais teria save recusado com ENAMETOOLONG. Com prefixo fixo o temporário tem sempre 34
// bytes, e o arquivo continua achável pelo padrão *.tmp (AC4.12).
func createTemp(dir string, rnd io.Reader) (*os.File, error) {
	raw := make([]byte, 8) // 8 bytes = 16 hex, como pede o contrato
	if _, err := io.ReadFull(rnd, raw); err != nil {
		return nil, fmt.Errorf("sortear nome do temporário: %w", err)
	}
	name := filepath.Join(dir, ".openlitepdf-"+hex.EncodeToString(raw)+".tmp")
	f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, fmt.Errorf("criar temporário: %w", err)
	}
	return f, nil
}

// isPrefix confere que os primeiros n bytes de tmp são exatamente os de orig. Compara por
// blocos: um PDF grande não entra inteiro na memória.
func isPrefix(orig, tmp *os.File, n int64) (bool, error) {
	if _, err := orig.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	a := make([]byte, chunk)
	b := make([]byte, chunk)
	for left := n; left > 0; {
		k := int64(len(a))
		if left < k {
			k = left
		}
		if _, err := io.ReadFull(orig, a[:k]); err != nil {
			return false, fmt.Errorf("reler original: %w", err)
		}
		if _, err := io.ReadFull(tmp, b[:k]); err != nil {
			return false, fmt.Errorf("reler temporário: %w", err)
		}
		if !bytes.Equal(a[:k], b[:k]) {
			return false, nil
		}
		left -= k
	}
	return true, nil
}

// hashFile calcula o sha256 de f desde o início. Seek 0 é parte da função porque o cursor
// do fd está no fim depois da escrita do worker.
func hashFile(f *os.File) (string, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// fileSize devolve o tamanho atual do fd.
func fileSize(f *os.File) (int64, error) {
	fi, err := f.Stat()
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

// copiaXattrs copia todos os atributos estendidos de src para dst. WHY fd e não caminho: o
// fd já está aberto e é o que foi conferido, então não há troca de arquivo entre a leitura e
// a cópia. WHY qualquer erro falha: um atributo que não chega ao novo arquivo (quarentena,
// metadado de origem) seria perda silenciosa.
func copiaXattrs(src, dst *os.File) error {
	sfd, dfd := int(src.Fd()), int(dst.Fd())
	n, err := unix.Flistxattr(sfd, nil)
	if err != nil {
		return fmt.Errorf("listar: %w", err)
	}
	if n == 0 {
		return nil
	}
	lista := make([]byte, n)
	n, err = unix.Flistxattr(sfd, lista)
	if err != nil {
		return fmt.Errorf("listar: %w", err)
	}
	for _, nome := range bytes.Split(lista[:n], []byte{0}) {
		if len(nome) == 0 {
			continue
		}
		attr := string(nome)
		tam, err := unix.Fgetxattr(sfd, attr, nil)
		if err != nil {
			return fmt.Errorf("ler %s: %w", attr, err)
		}
		val := make([]byte, tam)
		tam, err = unix.Fgetxattr(sfd, attr, val)
		if err != nil {
			return fmt.Errorf("ler %s: %w", attr, err)
		}
		if err := unix.Fsetxattr(dfd, attr, val[:tam], 0); err != nil {
			return fmt.Errorf("gravar %s: %w", attr, err)
		}
	}
	return nil
}

// ErrSyncDiretorio marca a falha do fsync do diretório depois de um rename que já deu certo. WHY
// sentinela: o chamador precisa distinguir "não gravou" de "gravou, durabilidade em dúvida", porque
// só o segundo tem um Result com o SHA novo.
var ErrSyncDiretorio = errors.New("fsync do diretório")

// syncDirFn é a porta do fsync do diretório. Vira variável para o teste forçar a falha depois do
// rename; sem isso, o caminho de erro só existiria em disco que falha de propósito.
var syncDirFn = syncDir

// syncDir força o rename a sair do cache do kernel. Abre o diretório só para leitura, que é
// o que fsync exige.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	return d.Sync()
}

// deltaEsperado diz quantas anotações a página deve ganhar (+1) ou perder (-N) na gravação.
//
// WHY o delta da exclusão vem do Outcome e não é constante: o PDFium conta o Popup filho como
// anotação, então excluir uma marca com Popup tira 2 e sem Popup tira 1. Só o worker sabe qual.
//
// WHY limitar a 1 ou 2: o número vem do worker, e o worker é justamente o processo que a
// conferência fiscaliza. Um worker que não excluiu nada e declara Removidas=0 faria a conferência
// esperar delta 0, e o arquivo intacto passaria como "exclusão feita". Uma Anotação com seu Popup
// nunca passa de 2 entradas em /Annots, então qualquer valor fora de 1..2 é recusado.
func deltaEsperado(req worker.Request, outcome worker.Outcome) (int, error) {
	if !req.Excluir {
		return 1, nil
	}
	if outcome.Removidas < 1 || outcome.Removidas > 2 {
		return 0, fmt.Errorf("%w: worker declarou %d anotações removidas (esperado 1 ou 2)",
			ErrVerificacaoTemporario, outcome.Removidas)
	}
	return -outcome.Removidas, nil
}

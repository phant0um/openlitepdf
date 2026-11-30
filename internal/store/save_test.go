package store

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/worker"
)

// svOriginal é um "PDF" mínimo: basta ter bytes conhecidos para provar prefixo e integridade.
var svOriginal = []byte("%PDF-1.4\noriginal\n%%EOF\n")

// svWriter faz o papel do worker sem processo: copia o original para o temporário, aplica
// cuida (o que o "worker" grava) e devolve falha depois de gravar. antes roda entre a
// leitura e a gravação, que é onde um teste planta a troca do arquivo no disco.
type svWriter struct {
	cuida    func(orig []byte) []byte
	falha    error
	antes    func()
	chamadas int
	// reescreve faz o worker fingir uma reescrita de PDF antigo (Outcome.Rewritten).
	reescreve bool
}

func (w *svWriter) Write(ctx context.Context, in, tmp *os.File, req worker.Request) (worker.Outcome, error) {
	w.chamadas++
	out0 := worker.Outcome{Rewritten: w.reescreve}
	if err := ctx.Err(); err != nil {
		return worker.Outcome{}, err
	}
	orig, err := io.ReadAll(in)
	if err != nil {
		return worker.Outcome{}, err
	}
	if w.antes != nil {
		w.antes()
	}
	out := orig
	if w.cuida != nil {
		out = w.cuida(orig)
	}
	if _, err := tmp.Write(out); err != nil {
		return worker.Outcome{}, err
	}
	return out0, w.falha
}

// svIncremento é o worker certo: o original inteiro seguido de extra.
func svIncremento(extra []byte) func([]byte) []byte {
	return func(o []byte) []byte {
		out := append([]byte(nil), o...)
		return append(out, extra...)
	}
}

// svSaver monta o Saver com raiz de backup temporária e relógio que avança 1 s por save,
// para que dois saves seguidos não colidam no mesmo nome de backup.
func svSaver(t *testing.T, root string, w *svWriter) Saver {
	t.Helper()
	inst := instante
	return Saver{
		Writer: w,
		Root:   root,
		Now: func() time.Time {
			inst = inst.Add(time.Second)
			return inst
		},
	}
}

// svDoc grava um Documento com modo 0644 explícito: o umask do ambiente não decide o caso.
func svDoc(t *testing.T, dir, nome string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, nome)
	writeFile(t, p, data)
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func svSHA(t *testing.T, path string) string {
	t.Helper()
	sum, err := FileSHA256(path)
	if err != nil {
		t.Fatalf("FileSHA256(%s): %v", path, err)
	}
	return sum
}

// svTemporarios lista os temporários do save que sobraram no diretório. O padrão é o do
// createTemp: nome começa com ponto e termina em .tmp.
func svTemporarios(t *testing.T, dir string) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(dir, ".*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// svArquivos conta os arquivos regulares sob root. Raiz inexistente vale zero: é o que
// prova que nenhum backup foi criado.
func svArquivos(t *testing.T, root string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			n++
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return n
}

var svReq = worker.Request{
	Page:  1,
	Type:  "highlight",
	Quads: []float64{72, 700, 200, 700, 72, 688, 200, 688},
	Date:  "D:20261117000000Z",
}

var errSvSimulado = errors.New("worker caiu no meio")

// Caso 1 (AC4.3, AC4.16e): o sucesso grava o incremento, devolve o sha do arquivo em disco
// e deixa o backup com o conteúdo antigo. Negativo plantado: o teste compara o original com o
// arquivo novo, então um save que não grava nada reprova no prefixo.
func TestSaveSucesso(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	w := &svWriter{cuida: svIncremento([]byte("\n%%EOF\n"))}

	res, err := svSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReq)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	novo, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(novo, svOriginal) || len(novo) <= len(svOriginal) {
		t.Fatalf("o original não é prefixo do arquivo novo: %q", novo)
	}
	if res.SHA256 != svSHA(t, p) {
		t.Fatalf("Result.SHA256 = %s, sha em disco = %s", res.SHA256, svSHA(t, p))
	}
	backup, err := os.ReadFile(res.Backup)
	if err != nil {
		t.Fatalf("backup %q não existe: %v", res.Backup, err)
	}
	if !bytes.Equal(backup, svOriginal) {
		t.Fatal("o backup não tem o conteúdo antigo")
	}
	if tmps := svTemporarios(t, dir); len(tmps) != 0 {
		t.Fatalf("temporário sobrando: %v", tmps)
	}
}

// Caso 2 (AC4.7): salvar pelo symlink grava no alvo e o link continua link. O modo 0640 é
// posto antes com Chmod e conferido antes do save, para que o teste não passe por acaso.
func TestSaveSymlinkGravaNoAlvoEPreservaModo(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	alvo := svDoc(t, dir, "real.pdf", svOriginal)
	if err := os.Chmod(alvo, 0o640); err != nil {
		t.Fatal(err)
	}
	atalho := filepath.Join(dir, "atalho.pdf")
	if err := os.Symlink(alvo, atalho); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(alvo); fi.Mode().Perm() != 0o640 {
		t.Fatalf("pré-condição: modo do alvo = %o, quer 640", fi.Mode().Perm())
	}

	res, err := svSaver(t, root, &svWriter{cuida: svIncremento([]byte("X"))}).Save(context.Background(), atalho, svSHA(t, atalho), svReq)
	if err != nil {
		t.Fatalf("Save pelo symlink: %v", err)
	}
	li, err := os.Lstat(atalho)
	if err != nil {
		t.Fatal(err)
	}
	if li.Mode()&fs.ModeSymlink == 0 {
		t.Fatal("AC4.7: o symlink virou arquivo comum")
	}
	ai, err := os.Stat(alvo)
	if err != nil {
		t.Fatal(err)
	}
	if ai.Mode().Perm() != 0o640 {
		t.Fatalf("AC4.7: modo do alvo = %o, quer 640", ai.Mode().Perm())
	}
	novo, _ := os.ReadFile(alvo)
	if !bytes.HasPrefix(novo, svOriginal) || len(novo) != len(svOriginal)+1 {
		t.Fatal("AC4.7: a gravação não caiu no alvo")
	}
	// Canonical resolve /var -> /private/var no macOS; o caminho devolvido precisa ser o real.
	real, _ := filepath.EvalSymlinks(alvo)
	if res.Canonical != real {
		t.Fatalf("Canonical = %s, quer %s", res.Canonical, real)
	}
}

// Caso 3 (AC4.16a): sha diferente da abertura aborta antes de qualquer efeito.
func TestSaveSHADiferenteNaoGravaNada(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	w := &svWriter{}

	_, err := svSaver(t, root, w).Save(context.Background(), p, "sha-da-abertura-antiga", svReq)
	if !errors.Is(err, domain.ErrDiskChanged) {
		t.Fatalf("quer ErrDiskChanged, veio %v", err)
	}
	if got, _ := os.ReadFile(p); !bytes.Equal(got, svOriginal) {
		t.Fatal("o original mudou")
	}
	if n := svArquivos(t, root); n != 0 {
		t.Fatalf("backup criado antes da checagem: %d arquivo(s)", n)
	}
	if len(svTemporarios(t, dir)) != 0 || w.chamadas != 0 {
		t.Fatalf("temporário ou Writer usado (chamadas=%d)", w.chamadas)
	}
}

// Caso 4 (AC4.16b): 0444 recusa antes do backup e do Writer. Sem a checagem de permissão, o
// save chegaria ao rename; o teste pega isso porque o Writer não pode ter sido chamado.
// Como root ignora permissão de escrita, o caso não tem o que provar nesse usuário.
func TestSaveSomenteLeituraRecusa(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignora o modo 0444: o caso só vale para usuário comum")
	}
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	if err := os.Chmod(p, 0o444); err != nil {
		t.Fatal(err)
	}
	w := &svWriter{}

	_, err := svSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReq)
	if !errors.Is(err, domain.ErrReadOnly) {
		t.Fatalf("quer ErrReadOnly, veio %v", err)
	}
	if w.chamadas != 0 || svArquivos(t, root) != 0 || len(svTemporarios(t, dir)) != 0 {
		t.Fatal("0444 deixou efeito: Writer, backup ou temporário")
	}
}

// Caso 5 (AC4.16d): o worker grava bytes que não começam com o original. O save recusa, o
// original fica igual e nada sobra no diretório.
func TestSaveNaoIncrementalRecusa(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	w := &svWriter{cuida: func(o []byte) []byte {
		// Um byte a mais que o original, mas com o primeiro byte trocado: tamanho passa, prefixo não.
		return append([]byte("X"), o...)
	}}

	_, err := svSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReq)
	if !errors.Is(err, domain.ErrNotIncremental) {
		t.Fatalf("quer ErrNotIncremental, veio %v", err)
	}
	if got, _ := os.ReadFile(p); !bytes.Equal(got, svOriginal) {
		t.Fatal("o original foi alterado")
	}
	if len(svTemporarios(t, dir)) != 0 {
		t.Fatal("temporário sobrando")
	}
}

// Negativo do caso 5: o incremento de um byte passa. Sem este teste, o caso 5 poderia
// reprovar qualquer gravação, e a recusa pareceria correta.
func TestSaveIncrementoDeUmBytePassa(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	w := &svWriter{cuida: svIncremento([]byte("Z"))}

	if _, err := svSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReq); err != nil {
		t.Fatalf("incremento de um byte recusado: %v", err)
	}
}

// Caso 6 (AC4.16d): tamanho igual ao original não é incremento, mesmo com o mesmo conteúdo.
func TestSaveSemAcrescimoRecusa(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	w := &svWriter{} // grava o original sem acréscimo

	_, err := svSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReq)
	if !errors.Is(err, domain.ErrNotIncremental) {
		t.Fatalf("quer ErrNotIncremental, veio %v", err)
	}
	if len(svTemporarios(t, dir)) != 0 {
		t.Fatal("temporário sobrando")
	}
}

// Caso 7: o worker morre depois de gravar metade. O erro original chega inteiro (errors.Is),
// o original fica intacto e o temporário com metade do PDF é removido.
func TestSaveWriterFalhaNoMeioPropagaEMantemOriginal(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	w := &svWriter{
		cuida: func(o []byte) []byte { return o[:len(o)/2] },
		falha: errSvSimulado,
	}

	_, err := svSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReq)
	if !errors.Is(err, errSvSimulado) {
		t.Fatalf("erro do Writer não propagado: %v", err)
	}
	if got, _ := os.ReadFile(p); !bytes.Equal(got, svOriginal) {
		t.Fatal("o original foi alterado")
	}
	if len(svTemporarios(t, dir)) != 0 {
		t.Fatal("metade do PDF sobrou no temporário")
	}
}

// Caso 8 (AC4.16 rechecagem): outro programa salva o arquivo enquanto o worker roda. O save
// recusa com ErrDiskChanged, nada é renomeado e o conteúdo do outro programa fica no disco.
func TestSaveArquivoMudouDuranteWorkerRecusa(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	outro := []byte("%PDF-1.4\nsalvo por outro programa\n%%EOF\n")
	w := &svWriter{
		cuida: svIncremento([]byte("X")),
		antes: func() {
			if err := os.WriteFile(p, outro, 0o644); err != nil {
				t.Fatal(err)
			}
		},
	}

	_, err := svSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReq)
	if !errors.Is(err, domain.ErrDiskChanged) {
		t.Fatalf("quer ErrDiskChanged, veio %v", err)
	}
	if got, _ := os.ReadFile(p); !bytes.Equal(got, outro) {
		t.Fatal("o save sobrescreveu o conteúdo de outro programa")
	}
	if len(svTemporarios(t, dir)) != 0 {
		t.Fatal("temporário sobrando")
	}
}

// Caso 9 (AC4.16c): xattr do original sobrevive ao save. O teste confere antes que o atributo
// existe, para que a presença depois não seja um falso positivo.
func TestSaveCopiaXattrs(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	const nome, valor = "com.openlitepdf.teste", "valor-do-teste"
	if err := unix.Setxattr(p, nome, []byte(valor), 0); err != nil {
		t.Skipf("sistema de arquivos sem xattr: %v", err)
	}
	if got := svLeXattr(t, p, nome); got != valor {
		t.Fatalf("pré-condição: xattr = %q, quer %q", got, valor)
	}

	if _, err := svSaver(t, root, &svWriter{cuida: svIncremento([]byte("X"))}).Save(context.Background(), p, svSHA(t, p), svReq); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got := svLeXattr(t, p, nome); got != valor {
		t.Fatalf("AC4.16c: xattr depois do save = %q, quer %q", got, valor)
	}
}

func svLeXattr(t *testing.T, p, nome string) string {
	t.Helper()
	n, err := unix.Getxattr(p, nome, nil)
	if err != nil {
		t.Fatalf("Getxattr %s: %v", nome, err)
	}
	buf := make([]byte, n)
	n, err = unix.Getxattr(p, nome, buf)
	if err != nil {
		t.Fatalf("Getxattr %s: %v", nome, err)
	}
	return string(buf[:n])
}

// Caso 10: O_EXCL. Com o nome sorteado já ocupado, a criação falha e o arquivo plantado fica
// como estava. O rnd fixo torna o nome previsível só neste teste.
func TestCreateTempRecusaNomeOcupado(t *testing.T) {
	dir := t.TempDir()
	sorteio := bytes.Repeat([]byte{0x01}, 8) // 8 bytes viram 16 hex: "0101010101010101"
	plantado := filepath.Join(dir, ".openlitepdf-0101010101010101.tmp")
	writeFile(t, plantado, []byte("alheio"))

	_, err := createTemp(dir, bytes.NewReader(sorteio))
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("quer fs.ErrExist com o nome ocupado, veio %v", err)
	}
	if got, _ := os.ReadFile(plantado); string(got) != "alheio" {
		t.Fatal("O_EXCL falhou: o arquivo plantado foi alterado")
	}
}

// Negativo do caso 10: sem o arquivo plantado, o mesmo sorteio cria o temporário.
func TestCreateTempCriaNomeLivre(t *testing.T) {
	dir := t.TempDir()
	f, err := createTemp(dir, bytes.NewReader(bytes.Repeat([]byte{0x01}, 8)))
	if err != nil {
		t.Fatalf("nome livre recusado: %v", err)
	}
	_ = f.Close()
	if fi, _ := os.Stat(f.Name()); fi.Mode().Perm() != 0o600 {
		t.Fatalf("modo do temporário = %o, quer 600", fi.Mode().Perm())
	}
}

// Caso 11: contexto cancelado antes do save não cria backup, temporário nem chama o Writer.
func TestSaveContextoCanceladoNaoCriaNada(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w := &svWriter{}

	_, err := svSaver(t, root, w).Save(ctx, p, svSHA(t, p), svReq)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("quer context.Canceled, veio %v", err)
	}
	if svArquivos(t, root) != 0 || w.chamadas != 0 || len(svTemporarios(t, dir)) != 0 {
		t.Fatal("contexto cancelado deixou efeito")
	}
}

// Caso 12 (AC4.16e): o sha devolvido pelo primeiro save abre o segundo. Com o sha antigo, o
// segundo save recusa e o arquivo fica como o primeiro save deixou.
func TestSaveSegundoUsaShaDoPrimeiro(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	shaAbertura := svSHA(t, p)
	s := svSaver(t, root, &svWriter{cuida: svIncremento([]byte("A"))})

	res1, err := s.Save(context.Background(), p, shaAbertura, svReq)
	if err != nil {
		t.Fatalf("primeiro save: %v", err)
	}
	if res1.SHA256 != svSHA(t, p) {
		t.Fatal("Result.SHA256 do primeiro save não bate com o disco")
	}
	s.Writer = &svWriter{cuida: svIncremento([]byte("B"))}
	if _, err := s.Save(context.Background(), p, res1.SHA256, svReq); err != nil {
		t.Fatalf("segundo save com o sha novo recusado: %v", err)
	}
	depois := svSHA(t, p)

	if _, err := s.Save(context.Background(), p, shaAbertura, svReq); !errors.Is(err, domain.ErrDiskChanged) {
		t.Fatalf("sha antigo aceito no terceiro save: %v", err)
	}
	if svSHA(t, p) != depois {
		t.Fatal("o save recusado mexeu no arquivo")
	}
}

// Caso 13: FIFO no caminho. abreRegular não pode bloquear: o open com O_NONBLOCK volta na
// hora e o Fstat recusa. O timeout de 2 s transforma um bloqueio em falha, em vez de travar o
// go test.
func TestAbreRegularFIFONaoBloqueia(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "fifo.pdf")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	feito := make(chan error, 1)
	go func() {
		f, _, err := abreRegular(fifo)
		if f != nil {
			_ = f.Close()
		}
		feito <- err
	}()
	select {
	case err := <-feito:
		if err == nil {
			t.Fatal("FIFO aceito como arquivo regular")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("abreRegular bloqueou no FIFO (falta O_NONBLOCK)")
	}
}

// Caso 13, pela ponta do save: o FIFO não passa nem da Canonical, que já recusa o que não é
// regular. Também sem bloqueio.
func TestSaveFIFORecusaSemBloquear(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	fifo := filepath.Join(dir, "fifo.pdf")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	feito := make(chan error, 1)
	go func() {
		_, err := svSaver(t, root, &svWriter{}).Save(context.Background(), fifo, "x", svReq)
		feito <- err
	}()
	select {
	case err := <-feito:
		if err == nil {
			t.Fatal("save em FIFO aceito")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("save bloqueou no FIFO")
	}
}

// Sem Writer ou raiz de backup, o save recusa antes de tocar o disco: backup em caminho vazio
// cairia no diretório atual.
func TestSaveSemRaizRecusa(t *testing.T) {
	dir := t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	_, err := Saver{Writer: &svWriter{}}.Save(context.Background(), p, svSHA(t, p), svReq)
	if err == nil {
		t.Fatal("save sem Root aceito")
	}
	if got, _ := os.ReadFile(p); !bytes.Equal(got, svOriginal) {
		t.Fatal("o original mudou")
	}
}

// Nome no limite do APFS (255 bytes): o save passa. WHY: o temporário antigo levava o nome do
// Documento e somava 22 bytes, e um nome assim dava ENAMETOOLONG (achado da revisão T034). O
// negativo plantado é o próprio tamanho: o teste confere que o nome tem 255 bytes e que um
// nome derivado dele com sufixo não caberia no diretório.
func TestSaveNomeNoLimiteDoSistemaDeArquivos(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	nome := strings.Repeat("a", 251) + ".pdf"
	if len(nome) != 255 {
		t.Fatalf("nome com %d bytes, quer 255", len(nome))
	}
	if _, err := os.Create(filepath.Join(dir, "."+nome+".0101010101010101.tmp")); err == nil {
		t.Fatal("o sistema de arquivos aceitou nome acima de 255 bytes: o teste não discrimina")
	}
	p := svDoc(t, dir, nome, svOriginal)
	w := &svWriter{cuida: svIncremento([]byte("\n%%EOF\n"))}
	if _, err := svSaver(t, root, w).Save(context.Background(), p, svSHA(t, p), svReq); err != nil {
		t.Fatalf("Save com nome de 255 bytes: %v", err)
	}
	if tmps := svTemporarios(t, dir); len(tmps) != 0 {
		t.Fatalf("temporário sobrando: %v", tmps)
	}
}

// Cancelamento com causa (T035): o sinal cancela com ErrInterrupted e o Save devolve essa causa,
// não "context canceled", para o chamador explicar o que aconteceu. O svWriter imita o worker
// interrompido: cancela o ctx no meio da escrita e devolve context.Canceled, como o Supervisor faz.
// Negativo plantado: sem porCausa o erro volta como context.Canceled e o errors.Is reprova.
func TestSaveCancelamentoComCausaDevolveACausa(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	ctx, cancel := context.WithCancelCause(context.Background())
	w := &svWriter{
		cuida: func(o []byte) []byte { return o[:len(o)/2] },
		falha: context.Canceled,
		antes: func() { cancel(domain.ErrInterrupted) },
	}

	_, err := svSaver(t, root, w).Save(ctx, p, svSHA(t, p), svReq)
	if !errors.Is(err, domain.ErrInterrupted) {
		t.Fatalf("quer ErrInterrupted, veio %v", err)
	}
	if errors.Is(err, context.Canceled) {
		t.Fatalf("a causa devolvida ainda carrega context.Canceled: %v", err)
	}
	if got, _ := os.ReadFile(p); !bytes.Equal(got, svOriginal) {
		t.Fatal("o original foi alterado")
	}
	if len(svTemporarios(t, dir)) != 0 {
		t.Fatal("temporário sobrou depois do cancelamento")
	}
}

// Cancelamento sem causa continua sendo context.Canceled: porCausa só troca quando há causa de
// verdade. Negativo plantado: uma troca que devolvesse sempre a causa (nil ou Canceled) quebra aqui.
func TestSaveCancelamentoSemCausaFicaCanceled(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	ctx, cancel := context.WithCancel(context.Background())
	w := &svWriter{
		falha: context.Canceled,
		antes: cancel,
	}

	_, err := svSaver(t, root, w).Save(ctx, p, svSHA(t, p), svReq)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("quer context.Canceled, veio %v", err)
	}
	if errors.Is(err, domain.ErrInterrupted) {
		t.Fatalf("sem causa, o erro não pode virar ErrInterrupted: %v", err)
	}
}

// Causa presente não pode mascarar outra falha (T035): o ctx foi cancelado com ErrInterrupted,
// mas o Writer falha por outro motivo. O erro devolvido é o da falha real, não a causa do sinal.
// Negativo plantado: uma porCausa que trocasse qualquer erro pela causa do ctx reprova aqui.
func TestSaveCausaNaoMascaraOutroErro(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	p := svDoc(t, dir, "doc.pdf", svOriginal)
	ctx, cancel := context.WithCancelCause(context.Background())
	w := &svWriter{
		cuida: func(o []byte) []byte { return o[:len(o)/2] },
		falha: errSvSimulado,
		antes: func() { cancel(domain.ErrInterrupted) },
	}

	_, err := svSaver(t, root, w).Save(ctx, p, svSHA(t, p), svReq)
	if !errors.Is(err, errSvSimulado) {
		t.Fatalf("quer a falha do Writer, veio %v", err)
	}
	if errors.Is(err, domain.ErrInterrupted) {
		t.Fatalf("a causa do sinal mascarou a falha real: %v", err)
	}
}

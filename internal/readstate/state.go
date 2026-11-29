// Package readstate guarda, no disco, a posição de leitura de cada documento aberto
// pela UI (Página, rolagem e zoom). A CLI headless não usa este pacote: a regra está
// no .golangci.yml (cli-sem-estado) e na constitution §5.
package readstate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"openlitepdf/internal/domain"
)

// MaxEntries limita o arquivo a mil documentos. Sem o teto, o arquivo cresceria
// para sempre com anos de uso; ao passar, sai a entrada com `updated` mais antigo.
const MaxEntries = 1000

// maxStateBytes é o teto de leitura. Um estado legítimo com mil entradas cabe com
// folga em poucos KB; acima de 4 MiB o arquivo é tratado como corrompido, e a leitura
// para ali, sem carregar um arquivo gigante na memória.
const maxStateBytes = 4 << 20

// formatVersion é o formato do arquivo. Versão diferente é descartada como corrompida,
// porque ler um formato que não entendemos poderia devolver posição errada.
const formatVersion = 1

// errCorrupt agrupa tudo que torna o arquivo ilegível. Fica interno: a borda da UI
// nunca vê este erro, só "não há posição guardada".
var (
	errCorrupt         = errors.New("estado de leitura corrompido")
	errPosicaoInvalida = errors.New("posição de leitura inválida")
)

// fileState é o formato no disco. As chaves JSON são curtas de propósito: o arquivo
// é pequeno e legível à mão, sem nada que revele o documento.
type fileState struct {
	Version int               `json:"version"`
	Docs    map[string]docPos `json:"docs"`
}

type docPos struct {
	Page    int     `json:"page"`
	Scroll  float64 `json:"scroll"`
	Zoom    float64 `json:"zoom"`
	Updated int64   `json:"updated"`
}

// Store é o arquivo de estado de leitura. O mutex serializa Get e Put: a UI pode
// chamar de goroutines diferentes e um Put sem trava perderia a entrada do outro.
type Store struct {
	path string
	mu   sync.Mutex
}

// Open devolve um Store para o arquivo indicado. Não abre nem cria nada ainda:
// o primeiro Put cria o diretório e o arquivo.
func Open(path string) *Store {
	return &Store{path: path}
}

// DefaultPath monta o caminho da constitution §5. O chamador da UI usa este caminho;
// o teste passa um diretório temporário.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Application Support", "OpenLitePDF", "state.json"), nil
}

// keyFor transforma o caminho canônico na chave do arquivo. Usa sha256 e não o caminho
// porque o arquivo de estado não pode revelar quais documentos o usuário abriu: se alguém
// copiar esse arquivo, vê só hashes, sem nome de pasta nem de documento.
func keyFor(canonicalPath string) string {
	sum := sha256.Sum256([]byte(canonicalPath))
	return hex.EncodeToString(sum[:])
}

// Get devolve a posição guardada do documento. Nunca devolve erro ao usuário: arquivo
// ausente, corrompido ou com entrada inválida vira "sem posição", e o Documento abre na Página 1.
func (s *Store) Get(canonicalPath string) (domain.Position, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	st, err := s.read()
	if err != nil {
		return domain.Position{}, false
	}
	d, ok := st.Docs[keyFor(canonicalPath)]
	if !ok {
		return domain.Position{}, false
	}
	p := domain.Position{Page: d.Page, ScrollY: d.Scroll, Zoom: d.Zoom}
	// Entrada com página ou zoom absurdos é corrupção: a UI não saberia restaurá-la.
	if !p.Valid() {
		return domain.Position{}, false
	}
	return p, true
}

// Put grava a posição do documento. Posição inválida não grava nada e devolve erro,
// para o arquivo nunca ganhar um valor que o Get depois descartaria.
func (s *Store) Put(canonicalPath string, p domain.Position, now time.Time) error {
	if !p.Valid() {
		return errPosicaoInvalida
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Arquivo corrompido não é erro aqui: começa vazio e o Put sobrescreve o ruim.
	st, err := s.read()
	if err != nil {
		st = fileState{}
	}
	if st.Docs == nil {
		st.Docs = make(map[string]docPos)
	}
	st.Version = formatVersion
	st.Docs[keyFor(canonicalPath)] = docPos{
		Page:    p.Page,
		Scroll:  p.ScrollY,
		Zoom:    p.Zoom,
		Updated: now.Unix(),
	}
	evict(st.Docs)

	data, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("serializar estado: %w", err)
	}
	return writeAtomic(s.path, data)
}

// read carrega o arquivo. Ausente devolve fs.ErrNotExist (não é corrupção, é primeiro uso);
// qualquer outra falha de formato devolve errCorrupt.
func (s *Store) read() (fileState, error) {
	f, err := os.Open(s.path)
	if err != nil {
		return fileState{}, err
	}
	// Fechar um arquivo só para leitura não perde dado; o erro de Close é descartado de
	// propósito, e a leitura já terminou quando o defer roda.
	defer func() { _ = f.Close() }()

	// +1 para detectar excesso: se o arquivo tem mais que o teto, o read devolve
	// maxStateBytes+1 bytes e o tamanho denuncia o excesso sem ler o resto.
	data, err := io.ReadAll(io.LimitReader(f, maxStateBytes+1))
	if err != nil {
		return fileState{}, err
	}
	if len(data) > maxStateBytes {
		return fileState{}, errCorrupt
	}

	var st fileState
	if err := json.Unmarshal(data, &st); err != nil {
		return fileState{}, errCorrupt
	}
	if st.Version != formatVersion {
		return fileState{}, errCorrupt
	}
	return st, nil
}

// evict remove as entradas mais antigas até sobrar MaxEntries. O desempate pela chave
// deixa a remoção determinística; sem ele, duas entradas com o mesmo `updated` sairiam
// em ordem diferente a cada execução.
func evict(docs map[string]docPos) {
	if len(docs) <= MaxEntries {
		return
	}
	keys := make([]string, 0, len(docs))
	for k := range docs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := docs[keys[i]], docs[keys[j]]
		if a.Updated != b.Updated {
			return a.Updated < b.Updated
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys[:len(docs)-MaxEntries] {
		delete(docs, k)
	}
}

// writeAtomic grava em temporário e troca pelo arquivo real com rename. Assim a leitura
// nunca vê meio arquivo: ou vê o antigo, ou o novo. Em qualquer erro o temporário sai,
// para não sobrar lixo com dados de leitura no diretório.
func writeAtomic(path string, data []byte) (err error) {
	dir := filepath.Dir(path)
	// 0700: o diretório da aplicação é só do dono, mesmo que o umask do usuário seja frouxo.
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(name)
		}
	}()

	// CreateTemp já cria em 0600, mas o Chmod explícito deixa o modo escrito no código,
	// e não numa suposição sobre a biblioteca padrão.
	if err = tmp.Chmod(0o600); err != nil {
		return err
	}
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	// Sync antes do rename: sem ele, uma queda de energia logo depois pode deixar o
	// arquivo novo com conteúdo zerado no lugar do antigo.
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

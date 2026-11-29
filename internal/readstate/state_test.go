package readstate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"openlitepdf/internal/domain"
)

// Caminho canônico de teste. O nome do arquivo tem palavra própria de propósito:
// o teste de vazamento procura essa palavra no arquivo de estado.
const docCanonico = "/Users/leitor/Livros/segredo-doc.pdf"

var agora = time.Unix(1_700_000_000, 0)

func novoStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sub", "state.json")
	return Open(path), path
}

// Round trip (AC9.7a): gravar e reler devolve a mesma Página, rolagem e zoom.
func TestRoundTripPreservaPosicao(t *testing.T) {
	s, _ := novoStore(t)
	want := domain.Position{Page: 42, ScrollY: 123.5, Zoom: 1.5}

	if err := s.Put(docCanonico, want, agora); err != nil {
		t.Fatalf("Put: %v", err)
	}
	got, ok := s.Get(docCanonico)
	if !ok {
		t.Fatal("Get não achou a posição recém-gravada")
	}
	if got != want {
		t.Fatalf("Get = %v; quer %v", got, want)
	}
}

// Arquivo de estado é do usuário: só ele lê. Modo 0600 (constitution §5).
func TestArquivoTemModo0600(t *testing.T) {
	s, path := novoStore(t)
	if err := s.Put(docCanonico, domain.Position{Page: 1, Zoom: 1}, agora); err != nil {
		t.Fatalf("Put: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("modo = %o; quer 600", perm)
	}
}

// O diretório da aplicação é criado só para o dono (0700), não com o umask padrão.
func TestDiretorioCriadoCom0700(t *testing.T) {
	s, path := novoStore(t)
	if err := s.Put(docCanonico, domain.Position{Page: 1, Zoom: 1}, agora); err != nil {
		t.Fatalf("Put: %v", err)
	}
	info, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatalf("Stat do diretório: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Fatalf("modo do diretório = %o; quer 700", perm)
	}
}

// Privacidade: copiar o arquivo de estado não pode revelar quais documentos foram
// abertos. Por isso a chave é sha256 do caminho, e nem o caminho nem o nome aparecem.
func TestArquivoNaoContemCaminhoNemNome(t *testing.T) {
	s, path := novoStore(t)
	if err := s.Put(docCanonico, domain.Position{Page: 3, Zoom: 1}, agora); err != nil {
		t.Fatalf("Put: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if bytes.Contains(data, []byte(docCanonico)) {
		t.Fatal("arquivo de estado contém o caminho canônico em claro")
	}
	if bytes.Contains(data, []byte("segredo-doc")) {
		t.Fatal("arquivo de estado contém o nome do documento")
	}
}

// Estado corrompido é descartado: Get devolve false (o Documento abre na Página 1)
// e um Put depois sobrescreve o arquivo ruim com estado válido.
func TestEstadoCorrompidoDescartado(t *testing.T) {
	casos := map[string][]byte{
		"lixo":              []byte("isto não é json {{{"),
		"versão 2":          []byte(`{"version":2,"docs":{}}`),
		"page zero gravada": []byte(`{"version":1,"docs":{"` + keyFor(docCanonico) + `":{"page":0,"scroll":0,"zoom":1,"updated":1}}}`),
		"5 MiB de espaço":   bytes.Repeat([]byte(" "), 5<<20),
	}
	for nome, conteudo := range casos {
		t.Run(nome, func(t *testing.T) {
			s, path := novoStore(t)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, conteudo, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, ok := s.Get(docCanonico); ok {
				t.Fatal("Get devolveu posição de estado corrompido")
			}

			nova := domain.Position{Page: 7, ScrollY: 1, Zoom: 2}
			if err := s.Put(docCanonico, nova, agora); err != nil {
				t.Fatalf("Put sobre estado corrompido: %v", err)
			}
			got, ok := s.Get(docCanonico)
			if !ok || got != nova {
				t.Fatalf("depois do Put, Get = %v, %v; quer %v, true", got, ok, nova)
			}
		})
	}
}

// Arquivo ausente não é erro: é o primeiro uso do app, e o Documento abre na Página 1.
func TestArquivoAusenteDevolveFalso(t *testing.T) {
	s, _ := novoStore(t)
	if _, ok := s.Get(docCanonico); ok {
		t.Fatal("Get em arquivo ausente devolveu posição")
	}
}

// Escrita atômica: depois do Put não sobra temporário no diretório.
func TestPutNaoDeixaTemporario(t *testing.T) {
	s, path := novoStore(t)
	if err := s.Put(docCanonico, domain.Position{Page: 1, Zoom: 1}, agora); err != nil {
		t.Fatalf("Put: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".state-") && strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temporário sobrou: %s", e.Name())
		}
	}
}

// Teto de entradas: com 1.001 documentos ficam 1.000, e sai o de `updated` mais antigo.
func TestEvicaoDaEntradaMaisAntiga(t *testing.T) {
	s, path := novoStore(t)
	// HOW: semeia as 1.000 primeiras entradas direto no JSON e faz um único Put, o
	// 1.001º. WHY: 1.001 Puts reais fariam 1.001 fsync (uns 15 s), e o `make test`
	// precisa ficar rápido. O caminho testado é o mesmo: o Put lê, acrescenta e despeja.
	seed := fileState{Version: 1, Docs: map[string]docPos{}}
	for i := 0; i < MaxEntries; i++ {
		doc := filepath.Join("/docs", padDoc(i))
		seed.Docs[keyFor(doc)] = docPos{Page: 1, Zoom: 1, Updated: agora.Add(time.Duration(i) * time.Second).Unix()}
	}
	raw, err := json.Marshal(seed)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	last := filepath.Join("/docs", padDoc(MaxEntries))
	if err := s.Put(last, domain.Position{Page: 1, Zoom: 1}, agora.Add(time.Duration(MaxEntries)*time.Second)); err != nil {
		t.Fatalf("Put final: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var st fileState
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Docs) != MaxEntries {
		t.Fatalf("entradas = %d; quer %d", len(st.Docs), MaxEntries)
	}
	if _, ok := s.Get(filepath.Join("/docs", padDoc(0))); ok {
		t.Fatal("a entrada mais antiga deveria ter saído")
	}
	if _, ok := s.Get(filepath.Join("/docs", padDoc(MaxEntries))); !ok {
		t.Fatal("a entrada mais recente deveria continuar")
	}
}

// Posição inválida não grava nada e devolve erro; o arquivo fica byte a byte igual.
func TestPutInvalidoNaoAlteraArquivo(t *testing.T) {
	s, path := novoStore(t)
	if err := s.Put(docCanonico, domain.Position{Page: 1, Zoom: 1}, agora); err != nil {
		t.Fatalf("Put válido: %v", err)
	}
	antes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := s.Put(docCanonico, domain.Position{Page: 0, Zoom: 1}, agora); err == nil {
		t.Fatal("Put com página 0 deveria devolver erro")
	}
	depois, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(antes, depois) {
		t.Fatal("Put inválido alterou o arquivo de estado")
	}
}

// padDoc gera nomes de documento com largura fixa. Só o nome muda entre os
// documentos; a ordem de saída da evicção vem do `updated`, não do nome.
func padDoc(i int) string {
	return fmt.Sprintf("%04d.pdf", i)
}

package golden

import (
	"encoding/json"
	"os"
	"testing"

	"openlitepdf/internal/domain"
)

// vetor é uma linha de testdata/golden/keys.json. Os campos canonical e key foram
// calculados FORA do Go (shasum sobre a forma escrita à mão), então um erro da função
// aparece aqui como divergência e não some no próprio cálculo.
type vetor struct {
	Name      string    `json:"name"`
	Page      int       `json:"page"`
	Subtype   string    `json:"subtype"`
	Coords    []float64 `json:"coords"`
	Text      string    `json:"text"`
	Canonical string    `json:"canonical"`
	// Campo JSON "digest" e não "key": o gitleaks (regra generic-api-key) trata
	// `"key": "<32 hex>"` como segredo vazado e reprova o commit. O valor é só o
	// resumo sha256 truncado do canonical, público por natureza; renomear evita o
	// falso positivo sem allowlist (allowlist calaria segredo real no mesmo arquivo).
	Digest string `json:"digest"`
}

type arquivo struct {
	Version int     `json:"version"`
	Vectors []vetor `json:"vectors"`
}

// carrega lê o golden. O caminho é relativo ao pacote porque `go test` roda no diretório
// do pacote; WHY o pacote é este e não internal/domain: domain proíbe `os` pelo depguard,
// e ler arquivo é I/O.
func carrega(t *testing.T) arquivo {
	t.Helper()
	bytes, err := os.ReadFile("../../testdata/golden/keys.json")
	if err != nil {
		t.Fatalf("ler golden: %v", err)
	}
	var doc arquivo
	if err := json.Unmarshal(bytes, &doc); err != nil {
		t.Fatalf("golden não é JSON válido: %v", err)
	}
	if doc.Version != 1 {
		t.Fatalf("versão do golden = %d, quero 1", doc.Version)
	}
	if len(doc.Vectors) < 8 {
		t.Fatalf("golden tem %d vetores, o mínimo é 8", len(doc.Vectors))
	}
	return doc
}

func campos(v vetor) domain.KeyFields {
	return domain.KeyFields{Page: v.Page, Subtype: v.Subtype, Coords: v.Coords, Text: v.Text}
}

func TestVetoresGolden(t *testing.T) {
	for _, v := range carrega(t).Vectors {
		t.Run(v.Name, func(t *testing.T) {
			f := campos(v)
			if got := domain.Canonical(f); got != v.Canonical {
				t.Errorf("Canonical = %q\nquero      %q", got, v.Canonical)
			}
			if got := domain.DedupKey(f); got != v.Digest {
				t.Errorf("DedupKey = %q, quero %q", got, v.Digest)
			}
		})
	}
}

// Negativo plantado: o vetor da fronteira x,xx5 com 72.005 trocado por 72.004 tem de
// gerar canonical diferente. Sem isso o vetor de fronteira não discrimina nada, e o gate
// verde seria de graça.
func TestFronteiraDiscrimina(t *testing.T) {
	var original vetor
	achou := false
	for _, v := range carrega(t).Vectors {
		if v.Name == "fronteira-x-xx5" {
			original, achou = v, true
		}
	}
	if !achou {
		t.Fatal("vetor fronteira-x-xx5 ausente no golden")
	}

	copia := original
	copia.Coords = append([]float64(nil), original.Coords...)
	trocou := false
	for i, c := range copia.Coords {
		if c == 72.005 {
			copia.Coords[i] = 72.004
			trocou = true
		}
	}
	if !trocou {
		t.Fatal("o vetor não tem 72.005 para planta o negativo")
	}

	if domain.Canonical(campos(copia)) == original.Canonical {
		t.Fatal("trocar x,xx5 por x,xx4 não mudou o canonical: a fronteira não discrimina")
	}
}

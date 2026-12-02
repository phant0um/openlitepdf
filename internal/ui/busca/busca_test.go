package busca

import (
	"testing"

	"openlitepdf/internal/domain"
)

func tresHits() []Ocorrencia {
	return []Ocorrencia{{Pagina: 0}, {Pagina: 2}, {Pagina: 5}}
}

func TestDefineComecaNaPrimeira(t *testing.T) {
	var e Estado
	e.Define("termo", tresHits())
	a, ok := e.Atual()
	if !ok || a.Pagina != 0 || e.Posicao() != 1 || e.Total() != 3 {
		t.Fatalf("esperava primeira de 3, pos=%d total=%d ok=%v pag=%d", e.Posicao(), e.Total(), ok, a.Pagina)
	}
}

func TestProximaDaVoltaAoInicio(t *testing.T) {
	var e Estado
	e.Define("termo", tresHits())
	e.Proxima()
	e.Proxima()
	e.Proxima() // a quarta chamada volta à primeira
	if e.Posicao() != 1 {
		t.Fatalf("esperava volta à 1, veio %d", e.Posicao())
	}
}

func TestAnteriorDaVoltaAoFim(t *testing.T) {
	var e Estado
	e.Define("termo", tresHits())
	e.Anterior()
	a, _ := e.Atual()
	if e.Posicao() != 3 || a.Pagina != 5 {
		t.Fatalf("esperava 3 de 3 (pág 5), veio %d (pág %d)", e.Posicao(), a.Pagina)
	}
}

func TestSemOcorrenciaNaoQuebra(t *testing.T) {
	var e Estado
	e.Define("nada", nil)
	e.Proxima()
	e.Anterior()
	if _, ok := e.Atual(); ok || e.Posicao() != 0 || e.Total() != 0 {
		t.Fatalf("lista vazia deveria ser zero, pos=%d", e.Posicao())
	}
}

func TestFocoDoCampoEntregaTextFieldAoKeymap(t *testing.T) {
	km, err := domain.NewKeymap(domain.DefaultKeymap())
	if err != nil {
		t.Fatal(err)
	}
	// Com o campo focado, H e N não viram ação; Cmd+F continua valendo para abrir a busca.
	for _, nome := range []string{"H", "U", "N"} {
		if _, ok := km.Resolve(domain.Key{Name: nome}, Foco(true)); ok {
			t.Fatalf("%s com campo focado não pode anotar", nome)
		}
	}
	if act, ok := km.Resolve(domain.Key{Mods: domain.ModCmd, Name: "F"}, Foco(true)); !ok || act != domain.ActFind {
		t.Fatalf("Cmd+F deve seguir sendo ActFind com campo focado")
	}
	if act, ok := km.Resolve(domain.Key{Name: "H"}, Foco(false)); !ok || act != domain.ActHighlight {
		t.Fatalf("H sem campo focado deve ser highlight")
	}
}

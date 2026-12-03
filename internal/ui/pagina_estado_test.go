package ui

import (
	"testing"

	"openlitepdf/internal/domain"
)

// Item 1: a decisão do que a página mostra vem de três fatos. Falha tem de ganhar de carregando:
// falha não volta, e um indicador ali seria mentira.
func TestEstadoPagina(t *testing.T) {
	casos := []struct {
		nome                      string
		pronta, falhou, mostrando bool
		quer                      estadoDaPagina
	}{
		{"pronta vira imagem", true, false, false, estadoImagem},
		{"pronta com flag de espera ainda é imagem", true, false, true, estadoImagem},
		{"falha vira falhou", false, true, false, estadoFalhou},
		{"falha não vira carregando mesmo com espera", false, true, true, estadoFalhou},
		{"pendente após limiar vira carregando", false, false, true, estadoCarregando},
		{"pendente dentro do limiar fica vazio", false, false, false, estadoVazio},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := estadoPagina(c.pronta, c.falhou, c.mostrando); got != c.quer {
				t.Fatalf("estadoPagina(%v, %v, %v) = %v, quer %v", c.pronta, c.falhou, c.mostrando, got, c.quer)
			}
		})
	}
}

// Item 1: o aviso de falha tem ID no catálogo e texto de verdade. Sem a entrada, Texto devolveria
// o próprio ID e a tela mostraria "pagina_falhou" para a pessoa.
func TestPaginaFalhouNoCatalogo(t *testing.T) {
	const id = "pagina_falhou"
	achou := false
	for _, u := range domain.UITexts {
		if u.ID != id {
			continue
		}
		achou = true
		if u.Kind != domain.Message {
			t.Fatalf("%s kind = %v, quer Message (texto de aviso, não botão)", id, u.Kind)
		}
	}
	if !achou {
		t.Fatalf("ID %s ausente no catálogo", id)
	}
	if got := Texto(id); got == id || got == "" {
		t.Fatalf("Texto(%q) = %q, quer o texto do catálogo", id, got)
	}
}

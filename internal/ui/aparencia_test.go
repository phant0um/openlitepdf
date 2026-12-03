package ui

import (
	"testing"
	"time"

	"openlitepdf/internal/ui/render"
)

// AC9.6 e AC9.2: a paleta muda entre claro e escuro, mas a cor da página pendente no claro segue
// a cinza que a janela já usava, para quem está no claro não ver mudança nenhuma.
func TestPaletaParaClaroEEscuro(t *testing.T) {
	claro := paletaPara(false)
	escuro := paletaPara(true)
	if claro.Fundo == escuro.Fundo {
		t.Fatal("fundo igual nos dois modos: a janela não muda com o sistema")
	}
	if claro.Texto == escuro.Texto {
		t.Fatal("texto igual nos dois modos: o rótulo ficaria ilegível num dos modos")
	}
	if claro.Pagina.R != 0xd9 || claro.Pagina.G != 0xd9 || claro.Pagina.B != 0xd9 {
		t.Fatalf("página pendente no claro = %v, quer d9 cinza já usado antes da T057", claro.Pagina)
	}
}

// AC9.2: o indicador só aparece com render pendente e depois de 200 ms. Antes, e para página que já
// chegou, fica escondido.
func TestDeveMostrarCarregando(t *testing.T) {
	inicio := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	casos := []struct {
		nome     string
		inicio   time.Time
		agora    time.Time
		pendente bool
		quer     bool
	}{
		{"pendente antes do limiar", inicio, inicio.Add(199 * time.Millisecond), true, false},
		{"pendente exatamente no limiar", inicio, inicio.Add(200 * time.Millisecond), true, true},
		{"pendente depois do limiar", inicio, inicio.Add(900 * time.Millisecond), true, true},
		{"página já pronta depois do limiar", inicio, inicio.Add(900 * time.Millisecond), false, false},
		{"sem início gravado", time.Time{}, inicio.Add(900 * time.Millisecond), true, false},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := deveMostrarCarregando(c.inicio, c.agora, c.pendente); got != c.quer {
				t.Fatalf("deveMostrarCarregando = %v, quer %v", got, c.quer)
			}
		})
	}
}

// AC9.2: o redesenho agendado cai exatamente no limiar. Sem isso o indicador só apareceria no
// próximo evento do usuário, e a tela pareceria travada justamente quando está carregando.
func TestInstanteDoLimiarEAgendado(t *testing.T) {
	inicio := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if got := instanteDoLimiar(inicio); got != inicio.Add(200*time.Millisecond) {
		t.Fatalf("instanteDoLimiar = %v, quer inicio+200ms", got)
	}
	if limiarCarregando != 200*time.Millisecond {
		t.Fatalf("limiarCarregando = %v, o AC9.2 fixa 200 ms", limiarCarregando)
	}
}

// AC9.6: com "Reduzir movimento" ligado, a transição não é animada.
func TestUsaAnimacao(t *testing.T) {
	if UsaAnimacao(true) {
		t.Fatal("Reduzir movimento ligado ainda anima")
	}
	if !UsaAnimacao(false) {
		t.Fatal("Reduzir movimento desligado perdeu a animação")
	}
}

// Item 4: render que termina (com imagem ou com falha) tira a página do indicador; só o render
// pendente mantém a chave. Sem isso a falha deixaria o indicador para sempre.
func TestAtualizaCarregando(t *testing.T) {
	chave := render.Chave{Page: 3, ScaleMilli: 1000}
	casos := []struct {
		nome           string
		pronta, falhou bool
		quer           bool // a chave deve continuar no mapa?
	}{
		{"pendente mantém a chave", false, false, true},
		{"falha tira a chave", false, true, false},
		{"pronta tira a chave", true, false, false},
	}
	for _, c := range casos {
		m := map[render.Chave]time.Time{chave: time.Unix(1, 0)}
		atualizaCarregando(m, chave, c.pronta, c.falhou)
		if _, ok := m[chave]; ok != c.quer {
			t.Fatalf("%s: chave presente = %v; quer %v", c.nome, ok, c.quer)
		}
	}
}

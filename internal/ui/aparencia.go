package ui

import (
	"image/color"
	"time"

	"openlitepdf/internal/ui/macbridge"
	"openlitepdf/internal/ui/render"
)

// Aparência e indicador de carregamento (AC9.2, AC9.6). A decisão fica em funções puras para o
// teste não precisar de janela nem de AppKit; a janela só aplica o resultado.

// limiarCarregando é quanto um render pode durar antes de o indicador aparecer (AC9.2).
// WHY 200 ms: abaixo disso a troca de página é lida como atraso normal; acima, parece travamento.
const limiarCarregando = 200 * time.Millisecond

// intervaloAparencia é a frequência com que a goroutine relê claro/escuro e Reduzir movimento.
// WHY polling e não notificação: o NSDistributedNotificationCenter exigiria um bloco Objective-C
// exportado para Go; 1 s é barato (duas leituras de preferência) e a troca de tema é rara.
const intervaloAparencia = time.Second

// paleta reúne as cores de chrome da janela. A página em si nunca passa por aqui: os pixels do
// render saem intactos, por isso o cinza de página pendente é a única cor de página que sobra.
type paleta struct {
	Fundo      color.NRGBA // atrás de tudo, inclusive da área das páginas
	Painel     color.NRGBA // fundo do painel de anotações e da barra de busca
	Texto      color.NRGBA
	Pagina     color.NRGBA // retângulo enquanto a página ainda não foi renderizada
	Carregando color.NRGBA // indicador de render lento
}

// paletaPara devolve as cores do modo claro ou escuro. Claro mantém os valores que a janela já
// usava (cinza d9 da página pendente), para não mudar a aparência de quem está no claro.
func paletaPara(escuro bool) paleta {
	if escuro {
		return paleta{
			Fundo:      color.NRGBA{R: 0x1c, G: 0x1c, B: 0x1e, A: 0xff},
			Painel:     color.NRGBA{R: 0x2c, G: 0x2c, B: 0x2e, A: 0xff},
			Texto:      color.NRGBA{R: 0xf2, G: 0xf2, B: 0xf7, A: 0xff},
			Pagina:     color.NRGBA{R: 0x3a, G: 0x3a, B: 0x3c, A: 0xff},
			Carregando: color.NRGBA{R: 0xa0, G: 0xa0, B: 0xa8, A: 0xff},
		}
	}
	return paleta{
		Fundo:      color.NRGBA{R: 0xf2, G: 0xf2, B: 0xf4, A: 0xff},
		Painel:     color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff},
		Texto:      color.NRGBA{R: 0x1c, G: 0x1c, B: 0x1e, A: 0xff},
		Pagina:     color.NRGBA{R: 0xd9, G: 0xd9, B: 0xd9, A: 0xff},
		Carregando: color.NRGBA{R: 0x6e, G: 0x6e, B: 0x73, A: 0xff},
	}
}

// deveMostrarCarregando diz se o indicador deve aparecer agora. Só vale com render pendente e
// depois do limiar; página já pronta nunca mostra indicador, mesmo que o tempo tenha passado.
// WHY inicio zero é "não começou": uma página nunca vista não tem início gravado.
func deveMostrarCarregando(inicio, agora time.Time, pendente bool) bool {
	if !pendente || inicio.IsZero() {
		return false
	}
	return agora.Sub(inicio) >= limiarCarregando
}

// atualizaCarregando tira a página do indicador quando o render termina, com imagem ou com falha.
// WHY apagar na falha: o render com erro não volta a chegar, então a chave ficaria no mapa e o
// indicador nunca sairia. Página ainda pendente não mexe na chave; quem a grava é desenhaCarregando.
func atualizaCarregando(carregando map[render.Chave]time.Time, chave render.Chave, pronta, falhou bool) {
	if pronta || falhou {
		delete(carregando, chave)
	}
}

// instanteDoLimiar é a hora em que o indicador deve aparecer. O laço de quadros pede redesenho
// nesse instante (op.InvalidateCmd), senão a tela ficaria parada até o próximo evento do usuário.
func instanteDoLimiar(inicio time.Time) time.Time {
	return inicio.Add(limiarCarregando)
}

// UsaAnimacao diz se uma transição pode ser animada. Com "Reduzir movimento" ligado, a transição
// vira troca instantânea (AC9.6). Hoje a rolagem e o zoom não têm animação (ver progress T057),
// então este é o ponto de decisão para quando ela existir.
func UsaAnimacao(reduzMovimento bool) bool {
	return !reduzMovimento
}

// observaAparencia relê claro/escuro e Reduzir movimento e guarda no cache atômico. Roda numa
// goroutine própria: a leitura do sistema nunca entra no laço de quadros nem pega e.mu. Quando
// algo muda, pede um quadro novo para a janela trocar de cor sem esperar um movimento do mouse.
func (e *estado) observaAparencia() {
	for {
		escuro := macbridge.Escuro()
		reduz := macbridge.ReduzMovimento()
		mudou := e.escuro.Swap(escuro) != escuro
		mudou = e.reduzMovimento.Swap(reduz) != reduz || mudou
		if mudou {
			e.w.Invalidate()
		}
		time.Sleep(intervaloAparencia)
	}
}

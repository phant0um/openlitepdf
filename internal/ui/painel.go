package ui

import (
	"context"
	"errors"
	"log"

	"openlitepdf/internal/anotacoes"
	"openlitepdf/internal/cli"
	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// painelLarguraDp é a largura da coluna do painel, em dp. WHY fixa: o painel é uma coluna lateral
// sempre visível (sem atalho); largura fixa deixa a página ocupar o resto sem recalcular a cada quadro.
const painelLarguraDp = 280

// leituraTexto é o tipo da leitura de texto sob os quads. Alias e não tipo novo: a montagem agora
// vive em internal/anotacoes, e os testes da UI continuam passando funções literais sem conversão.
type leituraTexto = anotacoes.Leitura

// montaPainel é um wrapper fino sobre anotacoes.Monta. Existe só para os testes da UI (painel_test.go,
// commitado e fora de edição) seguirem compilando; quem monta de verdade é o pacote. O aviso de teto
// fica de fora aqui porque este caminho nunca o mostrou (AC6.12).
func montaPainel(doc []engine.AnnotInfo, pend []domain.Annotation, paginas []engine.PageInfo, leitura leituraTexto) []domain.PanelRow {
	rows, _ := anotacoes.Monta(doc, pend, paginas, leitura)
	return rows
}

// paraVisual é wrapper fino sobre anotacoes.ParaVisual, mantido pelos testes da UI.
func paraVisual(r domain.Rect, pag engine.PageInfo) domain.Rect {
	return anotacoes.ParaVisual(r, pag)
}

// caixaDosQuads é wrapper fino sobre anotacoes.CaixaDosQuads, mantido pelos testes da UI.
func caixaDosQuads(qs []domain.Quad) domain.Rect {
	return anotacoes.CaixaDosQuads(qs)
}

// paginaDaLinha devolve a página da linha i, para o clique levar ao início dela. Índice fora da
// lista devolve falso: o clique num espaço vazio do painel não move a leitura.
func paginaDaLinha(rows []domain.PanelRow, i int) (int, bool) {
	if i < 0 || i >= len(rows) {
		return 0, false
	}
	return rows[i].Page, true
}

// deveAplicarPainel diz se o resultado de uma leitura pode entrar no painel. Só a geração atual
// vale: se o documento foi aberto ou recarregado depois que a leitura começou, as linhas são de
// outro estado e não podem sobrescrever as da geração nova.
func deveAplicarPainel(geracaoAtual, geracaoDaLeitura uint64) bool {
	return geracaoAtual == geracaoDaLeitura
}

// leLinhasDoMotor lê as anotações pelo motor que o render já tem aberto e devolve as linhas do
// painel. WHY o motor do render e não um segundo: Faz serializa o acesso no dono, então a leitura não
// corre junto com um render; e após o save o recarregamento (recarregaMotor) já deixou o motor com os
// bytes gravados. Lista cortada no teto (ErrAnnotsTruncated) segue com a parcial: aviso (AC6.12). Este
// caminho descarta o aviso, como sempre fez; a montagem em si é de anotacoes.Linhas.
func leLinhasDoMotor(eng engine.Engine, paginas []engine.PageInfo, pend []domain.Annotation) ([]domain.PanelRow, error) {
	linhas, err := anotacoes.Linhas(eng, paginas, pend)
	if err != nil && !errors.Is(err, engine.ErrAnnotsTruncated) {
		return nil, err
	}
	return linhas, nil
}

// atualizaPainel relê o painel do documento aberto. Roda numa goroutine. HOW: a geração e as pendentes
// são lidas sob e.mu; a leitura do motor roda no dono (Faz), fora da trava; o resultado só entra se
// a geração ainda for a mesma (deveAplicarPainel). WHY o descarte: um Abre ou recarregamento no meio
// da leitura torna as linhas velhas.
func (e *estado) atualizaPainel() {
	e.mu.Lock()
	a := e.anota
	var pend []domain.Annotation
	if a != nil {
		pend = a.ed.Pendentes()
	}
	gen := e.geracao
	e.mu.Unlock()
	if a == nil {
		return
	}
	var linhas []domain.PanelRow
	err := e.rend.Faz(func(eng engine.Engine) error {
		var err error
		linhas, err = leLinhasDoMotor(eng, a.infos, pend)
		return err
	})
	if err != nil {
		// WHY só log: o painel é leitura auxiliar. Um erro aqui não pode abrir pergunta nem travar
		// o documento; a coluna segue com as linhas anteriores.
		log.Printf("painel: %v", err)
		return
	}
	e.mu.Lock()
	if deveAplicarPainel(e.geracao, gen) {
		e.painel = linhas
	}
	e.mu.Unlock()
	e.w.Invalidate()
}

// errPaginasMudaram recusa o recarregamento quando o arquivo passou a ter outro número de páginas.
// WHY recusar: o Modelo guarda a geometria de cada página; um save não muda o número delas, e se
// mudar a vista sairia errada. Nesse caso o motor antigo segue e o erro vai ao log.
var errPaginasMudaram = errors.New("recarregamento com outro número de páginas")

// recarregaMotor reabre o arquivo no motor do render depois de um save bem-sucedido. WHY: o motor
// aberto ainda tem os bytes de antes do save, então a anotação gravada sumia da tela. Só troca o
// motor: o Modelo (zoom e rolagem) e e.anota ficam como estão. abreCaminho não serve, porque
// pergunta a troca e reseta a vista. Falha no Abre mantém o motor antigo.
func (e *estado) recarregaMotor() error {
	e.mu.Lock()
	a := e.anota
	e.mu.Unlock()
	if a == nil {
		return nil
	}
	err := e.rend.Abre(func() (engine.Engine, error) {
		eng, err := cli.OpenDocument(context.Background(), a.grav.Caminho)
		if err != nil {
			return nil, err
		}
		infos, err := lePaginas(eng)
		if err != nil {
			_ = eng.Close()
			return nil, err
		}
		if len(infos) != len(a.infos) {
			_ = eng.Close()
			return nil, errPaginasMudaram
		}
		return eng, nil
	})
	if err != nil {
		return err
	}
	// WHY depois do Abre e não dentro dele: dentro do dono, a trava de e.mu poderia esperar um Faz
	// de quem a segura, e o dono esperaria a trava: impasse.
	e.mu.Lock()
	e.geracao++
	e.mu.Unlock()
	return nil
}

// recarregaEAtualiza é o caminho depois de um save bem-sucedido: recarrega o motor e relê o painel,
// nessa ordem, para a leitura pegar os bytes gravados. Roda numa goroutine.
func (e *estado) recarregaEAtualiza() {
	if err := e.recarregaMotor(); err != nil {
		log.Printf("recarregar após salvar: %v", err)
	}
	e.atualizaPainel()
}

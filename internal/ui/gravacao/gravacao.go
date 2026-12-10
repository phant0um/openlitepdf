// Package gravacao liga o editor ao store.Saver. Implementa a porta edicao.Gravador e guarda o
// openSHA do Documento entre um save e outro.
//
// WHY o SHA fica aqui e não no editor: o editor não faz I/O (constitution §2) e não conhece o
// arquivo. O store compara o SHA com o disco antes de gravar (ErrDiskChanged); se o adaptador
// reenviasse o SHA da abertura depois do primeiro save, o segundo save falharia por culpa nossa.
package gravacao

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/store"
	"openlitepdf/internal/ui/edicao"
	"openlitepdf/internal/worker"
)

// Adaptador implementa edicao.Gravador sobre um store.Saver fixo e um caminho fixo.
type Adaptador struct {
	Saver store.Saver
	// Caminho é o Documento aberto. Cada save grava nele.
	Caminho string
	// SHA é o sha256 que o disco tinha no último save bem-sucedido, ou na abertura. Começa com o
	// da abertura e é atualizado pelo Result de cada save.
	SHA string
	// Agora fornece o instante da anotação (campo /M). Nil usa o relógio do sistema.
	Agora func() time.Time
	// salva é o seam do Save. Nil usa s.Save; só o teste preenche, para forçar o Result que o store
	// devolveria junto com ErrSyncDiretorio, que não dá para produzir de fora do pacote store.
	// WHY campo de função e não interface: o adaptador já recebe o Saver concreto, e um campo
	// não-exportado não muda a API pública nem o comportamento de produção.
	salva func(ctx context.Context, s store.Saver, caminho, sha string, req worker.Request) (store.Result, error)
}

// Compilação falha se o adaptador deixar de cumprir a porta do editor.
var _ edicao.Gravador = (*Adaptador)(nil)

// Grava converte a anotação em pedido do worker, grava pelo store e devolve a resposta. Duplicata
// vira Resposta.Duplicata, sem erro, porque é um resultado esperado e não uma falha. Erro do store
// sobe sem o SHA mudar, então o próximo save ainda compara com o disco certo.
func (a *Adaptador) Grava(ctx context.Context, p edicao.Pedido) (edicao.Resposta, error) {
	req, err := pedidoDe(p.Anotacao, a.agora())
	if err != nil {
		return edicao.Resposta{}, err
	}
	s := a.Saver
	// WHY copiar o Saver: AllowDuplicate é por pedido. Gravar a flag no adaptador faria a
	// confirmação de uma anotação valer para as seguintes.
	s.AllowDuplicate = p.AllowDuplicate
	res, err := a.chamaSave(ctx, s, req)
	// WHY o SHA entra antes de olhar o erro: quando só o fsync do diretório falhou, o rename já
	// publicou o arquivo novo. Não gravar o SHA aqui faria o próximo save reprovar com ErrDiskChanged.
	// A anotação foi gravada, então a pendência sai. A falha de durabilidade fica só no log: devolver
	// erro aqui faria o editor manter a anotação pendente e regravá-la, duplicando-a no arquivo.
	if err != nil && errors.Is(err, store.ErrSyncDiretorio) && res.SHA256 != "" {
		a.SHA = res.SHA256
		log.Printf("gravação de %s: %v", a.Caminho, err)
		return edicao.Resposta{}, nil
	}
	if err != nil {
		// WHY registrar no log: a chave que casa com mais de uma anotação não exclui nada (AC19.6 e
		// Segurança). O usuário vê o erro, e o log guarda o caso para investigar o arquivo.
		if errors.Is(err, domain.ErrChaveAmbigua) {
			log.Printf("exclusão em %s recusada: %v", a.Caminho, err)
		}
		return edicao.Resposta{}, err
	}
	if res.Duplicate {
		return edicao.Resposta{Duplicata: true}, nil
	}
	// Esta linha é a que o teste de encadeamento protege. Sem ela o SHA da abertura continua valendo
	// e o segundo save reprova com ErrDiskChanged.
	a.SHA = res.SHA256
	return edicao.Resposta{}, nil
}

// chamaSave passa pelo seam quando ele existe e pelo store.Saver real no caso normal. WHY um
// único ponto de chamada: o teste troca só a ida ao store, e o tratamento do Result fica igual.
func (a *Adaptador) chamaSave(ctx context.Context, s store.Saver, req worker.Request) (store.Result, error) {
	if a.salva != nil {
		return a.salva(ctx, s, a.Caminho, a.SHA, req)
	}
	return s.Save(ctx, a.Caminho, a.SHA, req)
}

// agora devolve o instante configurado ou o do sistema.
func (a *Adaptador) agora() time.Time {
	if a.Agora != nil {
		return a.Agora()
	}
	return time.Now()
}

// pedidoDe monta o pedido do worker a partir da anotação de domínio. Tipo e quads viram texto e
// lista plana, como o worker espera. O formato de data é o do PDF (D:AAAAMMDDHHmmSSZ) em UTC.
func pedidoDe(a domain.Annotation, agora time.Time) (worker.Request, error) {
	tipo, err := tipoDe(a.Type)
	if err != nil {
		return worker.Request{}, err
	}
	var quads []float64
	for _, q := range a.Quads {
		quads = append(quads, q[:]...)
	}
	return worker.Request{
		Page:  a.Page,
		Type:  tipo,
		Quads: quads,
		Text:  a.Text,
		// WHY a cor vai como índice: o pedido é JSON e o worker decide o RGB. Zero (sem cor) segue como zero.
		Cor:  int(a.Cor),
		Date: "D:" + agora.UTC().Format("20060102150405") + "Z",
		// WHY o flag vai junto: a exclusão usa a mesma chave da criação, e o worker decide o que fazer
		// pelo Excluir. O pedido não ganha caminho de arquivo nem campo novo.
		Excluir: a.Excluir,
	}, nil
}

// tipoDe traduz o tipo do domínio para o nome que o worker lê. Tipo desconhecido é erro, e não
// um valor padrão, porque gravar uma anotação com tipo errado mudaria o que o PDF mostra.
func tipoDe(t domain.AnnotType) (string, error) {
	switch t {
	case domain.Highlight:
		return "highlight", nil
	case domain.Underline:
		return "underline", nil
	case domain.Note:
		return "note", nil
	}
	return "", fmt.Errorf("tipo de anotação sem nome no worker: %v", t)
}

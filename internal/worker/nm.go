package worker

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// maxSufixoNM é o maior sufixo tentado: olp-<chave>-2 até olp-<chave>-1000, mil IDs no total.
// WHY teto: um PDF hostil pode plantar -2, -3 ... -N na própria página para forçar a busca a
// rodar sem fim. Acima do teto o save falha com erro claro, em vez de travar ou gravar sem rótulo.
const maxSufixoNM = 1000

// ErrNMEsgotado diz que nenhum rótulo /NM livre foi achado dentro do teto. O save é recusado;
// nada é gravado.
var ErrNMEsgotado = errors.New("nenhum /NM livre na página: olp-<chave> e os sufixos até o teto já existem")

// nmsDaPagina devolve os IDs (/NM) das anotações já presentes na página. WHY ler antes de montar
// o renderer: o pdfcpu recusa a anotação nova quando outra da mesma página tem o mesmo ID
// (pkg/pdfcpu/annotation.go:752, via findAnnotByID em annotation.go:213). Se o worker não
// olhar antes, o erro chega tarde e o --allow-duplicate nunca grava.
//
// WHY o mesmo caminho do findAnnotByID: PageDict acha a página, Annots é o array, e NM é lido
// pelo mesmo DereferenceStringEntry. Assim a lista que este código vê é a que o pdfcpu checa.
func nmsDaPagina(c context.Context, rc *model.Context, page int) (map[string]bool, error) {
	d, _, _, err := rc.PageDict(c, page, false)
	if err != nil {
		return nil, fmt.Errorf("página %d: %w", page, err)
	}
	usados := map[string]bool{}
	// WHY a chave é lida direto do dicionário: página sem /Annots é o caso comum (basic.pdf).
	// DereferenceDictEntry daria erro nesse caso, e o save de qualquer página limpa falharia.
	o, ok := d["Annots"]
	if !ok {
		return usados, nil
	}
	arr, err := rc.DereferenceArray(o)
	if err != nil {
		return nil, fmt.Errorf("página %d Annots: %w", page, err)
	}
	for i, item := range arr {
		ad, err := rc.DereferenceDict(item)
		if err != nil {
			return nil, fmt.Errorf("annotation array[%d]: %w", i, err)
		}
		s, _, err := rc.DereferenceStringEntry(ad, "NM")
		if err != nil {
			return nil, fmt.Errorf("annotation array[%d]: NM: %w", i, err)
		}
		if s != nil {
			usados[*s] = true
		}
	}
	return usados, nil
}

// escolheNM devolve base se ela estiver livre; senão, o primeiro base-N livre com N de 2 a
// maxSufixoNM (ADR 0005, Emenda 3). O /NM é só rótulo, então o sufixo não muda a decisão de
// duplicata: a chave continua sendo a geometria.
func escolheNM(base string, usados map[string]bool) (string, error) {
	if !usados[base] {
		return base, nil
	}
	for n := 2; n <= maxSufixoNM; n++ {
		cand := base + "-" + strconv.Itoa(n)
		if !usados[cand] {
			return cand, nil
		}
	}
	return "", ErrNMEsgotado
}

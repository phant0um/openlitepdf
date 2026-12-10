package pdfium

import (
	"context"
	"errors"
	"fmt"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"

	"openlitepdf/internal/domain"
	"openlitepdf/internal/engine"
)

// flagGuardada é a flag original de uma anotação escondida, para devolvê-la depois do render.
type flagGuardada struct {
	indice int
	flags  enums.FPDF_ANNOT_FLAG
}

// escondeAnotacoes põe o bit Hidden (/F) nas anotações que casam com as chaves e devolve a função
// que desfaz isso. WHY bit Hidden e não FPDFPage_RemoveAnnot: o RemoveAnnot tira a entrada de
// /Annots na memória do documento, e não há como botá-la de volta sem reabrir o arquivo. O Hidden
// só troca um inteiro no dicionário, e a restauração escreve o inteiro original de volta. O
// PDFium pula anotação com Hidden na hora de pintar (CPDF_AnnotList). O índice em /Annots não
// muda, então o restante da lista continua batendo com o que a UI leu.
//
// WHY nada é salvo: o adapter nunca grava o documento (FPDF_SaveAsCopy não existe aqui), e a
// alteração vive só no objeto PDFium desta instância. A restauração a deixa igual ao arquivo.
//
// Popup filho: o PDFium não pinta Popup fechado (Open false) mesmo sem Hidden, e o app não grava
// Popup. Um Popup com /Open true não foi confirmado com fixture; ver o relatório.
func (e *Engine) escondeAnotacoes(page int, chaves []domain.KeyFields) (func() error, error) {
	instAntes := e.instCtx
	anots, err := e.Annotations(page)
	if errors.Is(err, engine.ErrAnnotsTruncated) {
		// WHY recusa: com a lista cortada, uma marca além do teto ficaria visível e o render
		// mentiria sobre o que a exclusão pendente faria.
		return nil, fmt.Errorf("esconder anotações da página %d: %w", page, err)
	}
	if err != nil {
		return nil, err
	}

	var alvos []int
	for _, a := range anots {
		if engine.CasaChave(a, chaves) {
			alvos = append(alvos, a.AnnotsIndex)
		}
	}
	// guardados cresce durante o esconder e é lido pela restauração; a função fechada sobre ele
	// só enxerga o que foi de fato alterado, mesmo numa falha no meio.
	var guardados []flagGuardada
	restaura := func() error {
		// WHY sair sem fazer nada: se a instância morreu (prazo estourado) ou foi trocada, o
		// documento novo vem dos bytes originais e já está limpo. Mexer nele seria inútil.
		if len(guardados) == 0 || e.instCtx != instAntes || e.instCtx.Err() != nil {
			guardados = nil
			return nil
		}
		err := e.deadline(func() error {
			for _, g := range guardados {
				if err := e.comAnotacao(page, g.indice, func(an references.FPDF_ANNOTATION) error {
					_, err := e.inst.FPDFAnnot_SetFlags(&requests.FPDFAnnot_SetFlags{Annotation: an, Flags: g.flags})
					return err
				}); err != nil {
					return fmt.Errorf("restaurar anotação %d: %w", g.indice, err)
				}
			}
			return nil
		})
		guardados = nil
		if err == nil {
			return nil
		}
		// WHY reabrir do zero se a restauração falhou: um Hidden que ficou aceso deixaria a marca
		// sumida de vez, e a próxima tela mentiria. Reabrir dos bytes em memória desfaz tudo.
		return errors.Join(err, e.reload(context.Background()))
	}
	if len(alvos) == 0 {
		return restaura, nil
	}

	err = e.deadline(func() error {
		for _, i := range alvos {
			if err := e.comAnotacao(page, i, func(an references.FPDF_ANNOTATION) error {
				fl, err := e.inst.FPDFAnnot_GetFlags(&requests.FPDFAnnot_GetFlags{Annotation: an})
				if err != nil {
					return fmt.Errorf("flags da anotação %d: %w", i, err)
				}
				// A flag original entra na lista antes de gravar a nova: se a gravação falhar, a
				// restauração ainda devolve o valor certo.
				guardados = append(guardados, flagGuardada{indice: i, flags: fl.Flags})
				_, err = e.inst.FPDFAnnot_SetFlags(&requests.FPDFAnnot_SetFlags{Annotation: an, Flags: fl.Flags | enums.FPDF_ANNOT_FLAG_HIDDEN})
				return err
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		// WHY desfazer na falha: a página ainda não foi renderizada, mas o documento em memória
		// ficaria com anotações escondidas para as próximas chamadas. A restauração corrige isso.
		return nil, errors.Join(err, restaura())
	}
	return restaura, nil
}

// comAnotacao abre a anotação de índice i de /Annots, roda fn e fecha o handle sempre. WHY o
// fechamento no defer: um handle aberto vaza memória no WASM, mesmo quando fn falha.
func (e *Engine) comAnotacao(page, i int, fn func(an references.FPDF_ANNOTATION) error) (err error) {
	h, err := e.inst.FPDFPage_GetAnnot(&requests.FPDFPage_GetAnnot{Page: e.pageRef(page), Index: i})
	if err != nil {
		return fmt.Errorf("abrir anotação %d: %w", i, err)
	}
	if h.Annotation == "" {
		return fmt.Errorf("abrir anotação %d: handle nulo", i)
	}
	defer func() {
		if _, cerr := e.inst.FPDFPage_CloseAnnot(&requests.FPDFPage_CloseAnnot{Annotation: h.Annotation}); cerr != nil && err == nil {
			err = fmt.Errorf("fechar anotação %d: %w", i, cerr)
		}
	}()
	return fn(h.Annotation)
}

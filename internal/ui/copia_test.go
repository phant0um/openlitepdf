package ui

import (
	"errors"
	"testing"
)

// AC9.8b: a decisão de Cmd+C tem três saídas. Com texto, vai para o clipboard já sanitizado;
// sem texto recuperável (vazio, só controle ou erro do motor), avisa e não mexe no clipboard;
// sem Seleção, não faz nada. O teste roda a função pura, sem PDFium nem janela.
func TestDecideCopia(t *testing.T) {
	erro := errors.New("motor falhou")
	casos := []struct {
		nome       string
		temSelecao bool
		texto      string
		err        error
		querTexto  string
		quer       decisaoCopia
	}{
		{"com texto copia", true, "termo-conhecido", nil, "termo-conhecido", copiaTexto},
		{"quebra de linha entre linhas", true, "primeira linha\nsegunda linha", nil, "primeira linha\nsegunda linha", copiaTexto},
		{"controle sai antes de copiar", true, "a\x1bb\u202Ec", nil, "abc", copiaTexto},
		{"página escaneada avisa", true, "", nil, "", copiaAviso},
		{"só controle avisa", true, "\x00\u202E", nil, "", copiaAviso},
		{"só espaço avisa", true, "   \n", nil, "", copiaAviso},
		{"erro do motor avisa", true, "texto-que-nao-deve-sair", erro, "", copiaAviso},
		{"sem Seleção não faz nada", false, "texto", nil, "", copiaNada},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got, decisao := decideCopia(c.temSelecao, c.texto, c.err)
			if decisao != c.quer || got != c.querTexto {
				t.Fatalf("decideCopia = (%q, %v); quer (%q, %v)", got, decisao, c.querTexto, c.quer)
			}
		})
	}
}

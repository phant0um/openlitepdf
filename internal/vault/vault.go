// Package vault descobre, a partir do caminho de um PDF, o vault do Obsidian que o
// contém, e calcula o caminho relativo do PDF dentro dele. A UI usa Acha e Relativo;
// a CLI usa só Relativo, porque lá o vault é o --vault explícito e nunca descoberto.
//
// Nada aqui lê conteúdo. A busca faz só stat em `.obsidian`, porque o vault é do
// usuário e o PDF pode estar sincronizado com ele; ler arquivo ali seria efeito
// fora do escopo da citação (spec v0.2, AC10.7 e seção Segurança).
package vault

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// nomeMarca é a pasta que o Obsidian cria dentro de todo vault. Escolhida por ser a
// marca oficial: o vault é o diretório que contém `.obsidian/`, sem configuração.
const nomeMarca = ".obsidian"

// Acha sobe a partir do diretório do PDF e devolve o primeiro ancestral que contém
// `.obsidian` como diretório. O mais próximo vence, para que um vault aninhado em
// outro seja reconhecido como o vault do próprio PDF.
//
// O caminho é resolvido com EvalSymlinks antes de subir. Sem isso, um link de dentro
// de um vault apontando para um PDF de fora faria o PDF parecer "dentro"; o caminho
// que conta é o real onde o arquivo está, não o que o usuário clicou.
//
// Qualquer erro de I/O (resolver o caminho ou um stat que não seja "não existe")
// devolve ok=false. Assim, uma falha de leitura nunca vira um vault chutado.
func Acha(pdf string) (raiz string, ok bool) {
	canonico, err := resolve(pdf)
	if err != nil {
		return "", false
	}
	dir := filepath.Dir(canonico)
	for {
		info, err := os.Stat(filepath.Join(dir, nomeMarca))
		switch {
		case err == nil && info.IsDir():
			return dir, true
		case err != nil && !errors.Is(err, os.ErrNotExist):
			return "", false
		}
		// `.obsidian` ausente ou arquivo comum: não é vault, sobe. A comparação
		// de Dir com ele mesmo é o único sinal de que chegamos à raiz do sistema.
		pai := filepath.Dir(dir)
		if pai == dir {
			return "", false
		}
		dir = pai
	}
}

// Relativo devolve o caminho do PDF dentro da raiz, com barras `/`. O Obsidian
// reconhece `/` em qualquer sistema, então o link de citação não muda por plataforma.
//
// Ambos os lados são resolvidos com EvalSymlinks pelo mesmo motivo de Acha. Fora da
// raiz (incluindo o `..` que escapa), ok=false: a citação cai no formato simples.
func Relativo(raiz, pdf string) (rel string, ok bool) {
	raizReal, err := resolve(raiz)
	if err != nil {
		return "", false
	}
	pdfReal, err := resolve(pdf)
	if err != nil {
		return "", false
	}
	r, err := filepath.Rel(raizReal, pdfReal)
	if err != nil || filepath.IsAbs(r) {
		return "", false
	}
	// A checagem é pelo segmento inteiro `..`, não por prefixo de texto: um arquivo
	// chamado `..nota.pdf` está dentro da raiz e não pode ser recusado por isso.
	if r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(r), true
}

// resolve transforma o caminho em absoluto e segue todos os links. Um único passo
// garante que as duas funções comparem o mesmo tipo de caminho.
func resolve(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

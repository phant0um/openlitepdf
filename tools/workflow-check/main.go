// Command workflow-check confere os workflows do CI pela árvore YAML (yaml.Node), não por linha.
//
// Por que árvore e não awk ou regex por linha: uma regra por linha erra com flow style
// (`{contents: read}`), chave entre aspas (`"permissions":`), espaço antes do dois-pontos
// (`permissions :`) e com o booleano `on` que alguns parsers leem como true. O parser já
// normaliza essas grafias, então a regra lê o significado, e não o texto.
//
// Uso (a partir da raiz do repo; os caminhos precisam ser absolutos, porque o -C troca o cwd):
//
//	go -C tools/workflow-check run . /abs/.github/workflows/ci.yml
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Allowlist de gatilhos, e não lista de proibidos. Gatilho novo que dá ao PR de fora acesso a
// segredo ou a token de escrita (pull_request_target, workflow_run, issue_comment) cai sem
// precisar de regra nova. Lista de proibidos envelheceria a cada gatilho que a GitHub criar.
var gatilhosPermitidos = map[string]bool{
	"push":              true,
	"pull_request":      true,
	"workflow_dispatch": true,
}

// SHA de commit tem 40 hex minúsculos. Tag pode ser movida por quem publica; SHA não muda sem
// alterar o próprio commit. Minúsculo só: o git grava SHA em minúsculo, então maiúsculo é grafia
// fora do padrão e o checker reprova.
var sha40 = regexp.MustCompile(`^[0-9a-f]{40}$`)

// O comentário `# vX` ao lado do SHA existe para o humano ler a versão sem consultar o hash.
// O awk antigo exigia; mantemos a exigência para não perder cobertura ao trocar a ferramenta.
var comentarioVersao = regexp.MustCompile(`^#\s*v[0-9]`)

func main() {
	arquivos := os.Args[1:]
	// Sem arquivo, o checker acusaria zero violações e ficaria verde à toa. Falha fechada.
	if len(arquivos) == 0 {
		fmt.Fprintln(os.Stderr, "workflow-check: passe os workflows como argumento (.yml ou .yaml)")
		os.Exit(2)
	}
	falhas := 0
	for _, arq := range arquivos {
		for _, linha := range checkFile(arq) {
			fmt.Println(linha)
			falhas++
		}
	}
	if falhas > 0 {
		fmt.Printf("workflow-check: FALHA (%d violação(ões))\n", falhas)
		os.Exit(1)
	}
	fmt.Printf("workflow-check: ok (%d arquivo(s))\n", len(arquivos))
}

// checkFile lê um workflow do disco. Extensão diferente de .yml/.yaml reprova: o GitHub só lê
// esses, e aceitar outra extensão deixaria o checker olhar arquivo que o CI nem executa.
func checkFile(caminho string) []string {
	ext := strings.ToLower(filepath.Ext(caminho))
	if ext != ".yml" && ext != ".yaml" {
		return []string{fmt.Sprintf("%s:0: extensão não é .yml nem .yaml", caminho)}
	}
	src, err := os.ReadFile(caminho)
	if err != nil {
		return []string{fmt.Sprintf("%s:0: não foi possível ler: %v", caminho, err)}
	}
	return check(caminho, src)
}

// conf acumula as violações de um arquivo. O nome do arquivo e a linha entram na mensagem para
// o humano achar o trecho sem abrir o YAML.
type conf struct {
	arq string
	out []string
}

func (c *conf) falha(n *yaml.Node, formato string, args ...any) {
	linha := 0
	if n != nil {
		linha = n.Line
	}
	c.out = append(c.out, fmt.Sprintf("%s:%d: %s", c.arq, linha, fmt.Sprintf(formato, args...)))
}

// check decodifica TODOS os documentos do arquivo. Um `---` com um segundo workflow depois do
// primeiro é uma forma de esconder regra de quem só lê o primeiro documento.
func check(nome string, src []byte) []string {
	c := &conf{arq: nome}
	dec := yaml.NewDecoder(bytes.NewReader(src))
	docs := 0
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			c.falha(nil, "yaml inválido: %v", err)
			return c.out
		}
		docs++
		if len(doc.Content) == 0 {
			continue
		}
		c.checkDoc(doc.Content[0])
	}
	if docs == 0 {
		c.falha(nil, "arquivo vazio")
	}
	return c.out
}

func (c *conf) checkDoc(raiz *yaml.Node) {
	if raiz.Kind != yaml.MappingNode {
		c.falha(raiz, "workflow não é um mapa")
		return
	}
	// `ok` marca os nós de permissions que estão no nível certo (topo ou job) e já foram
	// checados pela allowlist. A varredura geral usa o mapa para achar permissions fora desses
	// níveis, onde o GitHub nem leria e um checker por nível não veria.
	ok := map[*yaml.Node]bool{}
	c.permissoesTopo(raiz, ok)
	c.permissoesJobs(raiz, ok)
	c.gatilhos(raiz)
	c.varre(raiz, ok)
}

// temEscrita procura write em qualquer ponto do valor de permissions. Fica separado da
// allowlist para a mensagem dizer "write" com a palavra certa, e não só "fora da allowlist".
func temEscrita(n *yaml.Node) bool {
	if n.Kind == yaml.ScalarNode {
		return n.Value == "write" || n.Value == "write-all"
	}
	for _, f := range n.Content {
		if temEscrita(f) {
			return true
		}
	}
	return false
}

// somenteLeituraDeConteudo é a allowlist: exatamente um par, `contents: read`. Lista de
// permitidas e não de proibidas, para que permissão nova (id-token, packages...) também reprove
// sem precisar de regra nova. A forma flow `{contents: read}` passa porque o parser já a
// normalizou no mesmo nó.
func somenteLeituraDeConteudo(n *yaml.Node) bool {
	return n.Kind == yaml.MappingNode &&
		len(n.Content) == 2 &&
		n.Content[0].Value == "contents" &&
		n.Content[1].Kind == yaml.ScalarNode &&
		n.Content[1].Value == "read"
}

func (c *conf) permissoes(v *yaml.Node, msgFora string) {
	if temEscrita(v) {
		c.falha(v, "write em permissions (só contents: read é permitido)")
	}
	if !somenteLeituraDeConteudo(v) {
		c.falha(v, "%s", msgFora)
	}
}

// todas devolve os valores de cada chave `nome` do mapa. Uma lista, e não só a primeira, porque
// chave repetida num mapa YAML é grafia que esconde um valor, e a regra tem de vê-las todas.
func todas(m *yaml.Node, nome string) []*yaml.Node {
	var out []*yaml.Node
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == nome {
			out = append(out, m.Content[i+1])
		}
	}
	return out
}

func (c *conf) permissoesTopo(raiz *yaml.Node, ok map[*yaml.Node]bool) {
	valores := todas(raiz, "permissions")
	if len(valores) == 0 {
		c.falha(raiz, "sem bloco permissions no topo (coluna zero)")
		return
	}
	for _, v := range valores {
		ok[v] = true
		c.permissoes(v, "permissions de topo fora da allowlist (só contents: read)")
	}
}

func (c *conf) permissoesJobs(raiz *yaml.Node, ok map[*yaml.Node]bool) {
	for _, jobs := range todas(raiz, "jobs") {
		if jobs.Kind != yaml.MappingNode {
			continue
		}
		// Chaves do mapa `jobs` são os ids dos jobs; o valor de cada um é o mapa do job.
		for i := 0; i+1 < len(jobs.Content); i += 2 {
			for _, v := range todas(jobs.Content[i+1], "permissions") {
				ok[v] = true
				c.permissoes(v, "permissions de job fora da allowlist (job só pode contents: read)")
			}
		}
	}
}

// ehChaveGatilho aceita `on` em qualquer caixa. O YAML 1.1 lê `on` como booleano, então um
// parser antigo daria `true` para a mesma chave; o Value do nó continua sendo o texto `on`.
func ehChaveGatilho(k *yaml.Node) bool {
	return k.Kind == yaml.ScalarNode && strings.EqualFold(k.Value, "on")
}

// nomesDeGatilho aceita as três formas que `on` tem: escalar (`on: push`), lista
// (`on: [push, x]`) e mapa (`on:` com subchaves). Forma não escalar dentro da lista conta como
// nome desconhecido, porque o checker não sabe o que ela libera.
func nomesDeGatilho(v *yaml.Node) []string {
	switch v.Kind {
	case yaml.ScalarNode:
		return []string{v.Value}
	case yaml.SequenceNode:
		var nomes []string
		for _, item := range v.Content {
			if item.Kind == yaml.ScalarNode {
				nomes = append(nomes, item.Value)
			} else {
				nomes = append(nomes, "<não escalar>")
			}
		}
		return nomes
	case yaml.MappingNode:
		var nomes []string
		for i := 0; i+1 < len(v.Content); i += 2 {
			nomes = append(nomes, v.Content[i].Value)
		}
		return nomes
	}
	return []string{"<" + v.Tag + ">"}
}

func (c *conf) gatilhos(raiz *yaml.Node) {
	achou := false
	for i := 0; i+1 < len(raiz.Content); i += 2 {
		if !ehChaveGatilho(raiz.Content[i]) {
			continue
		}
		achou = true
		for _, nome := range nomesDeGatilho(raiz.Content[i+1]) {
			if !gatilhosPermitidos[nome] {
				c.falha(raiz.Content[i+1], "gatilho proibido %q (allowlist: push, pull_request, workflow_dispatch)", nome)
			}
		}
	}
	if !achou {
		c.falha(raiz, "sem on: no topo")
	}
}

// varre percorre a árvore inteira para as regras que valem em qualquer nível: alias e merge
// (esconderiam o valor efetivo), permissions fora do topo e do job, env com config do gitleaks,
// e uses. O recursivo cobre o que o checker por nível não enxerga, como env dentro de um step.
func (c *conf) varre(n *yaml.Node, ok map[*yaml.Node]bool) {
	if n.Kind == yaml.AliasNode {
		c.falha(n, "alias YAML proibido (o checker não vê o valor efetivo)")
		return
	}
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			switch {
			case k.Value == "<<":
				c.falha(k, "merge (<<) proibido: o valor efetivo não é visível ao checker")
			case k.Value == "permissions" && !ok[v]:
				c.falha(k, "permissions fora do topo e de job (lugar não previsto)")
			case k.Value == "env" && v.Kind == yaml.MappingNode:
				c.env(v)
			case k.Value == "uses":
				c.uses(n, v)
			}
		}
	}
	for _, f := range n.Content {
		c.varre(f, ok)
	}
}

// env reprova GITLEAKS_CONFIG e GITLEAKS_CONFIG_TOML em qualquer nível. Uma config do gitleaks
// trocada pelo workflow pode afrouxar a regra que o gate local usa, então o CI não aceita.
func (c *conf) env(v *yaml.Node) {
	for i := 0; i+1 < len(v.Content); i += 2 {
		k := v.Content[i]
		if strings.EqualFold(k.Value, "GITLEAKS_CONFIG") || strings.EqualFold(k.Value, "GITLEAKS_CONFIG_TOML") {
			// Nome em maiúscula na mensagem: o env do GitHub não diferencia caixa para o gitleaks,
			// e a mensagem tem de citar o nome canônico que o humano procura.
			c.falha(k, "env %s reprova (config própria do gitleaks afrouxa a regra de segredo)", strings.ToUpper(k.Value))
		}
	}
}

// uses exige SHA de 40 hex e comentário de versão em todo uses, inclusive job reutilizável.
// O checkout tem regra extra: persist-credentials false no próprio `with` do passo. Um
// `with` que só existe no env não conta, porque o actions/checkout lê o input em with.
func (c *conf) uses(m, v *yaml.Node) {
	if v.Kind != yaml.ScalarNode {
		c.falha(v, "uses não é texto literal")
		return
	}
	s := v.Value
	// LastIndex e não Index: o `@` que separa a ref é o último; caminho com @ no meio do repo
	// não deve enganar a regra.
	i := strings.LastIndex(s, "@")
	if i < 0 {
		c.falha(v, "uses sem @ (ação local ou docker sem SHA): %s", s)
		return
	}
	repo, ref := s[:i], s[i+1:]
	if !sha40.MatchString(ref) {
		c.falha(v, "uses não fixado em SHA de 40 hex: %s", s)
	}
	if !comentarioVersao.MatchString(v.LineComment) {
		c.falha(v, "uses sem comentário da versão (# vX): %s", s)
	}
	// Owner/repo sem diferenciar caixa: a GitHub resolve `Actions/Checkout` como o mesmo repo,
	// e um checker que comparasse exato deixaria a regra do checkout passar sem ver o nome real.
	partes := strings.Split(repo, "/")
	if len(partes) >= 2 && strings.EqualFold(partes[0]+"/"+partes[1], "actions/checkout") {
		c.persistCredentials(m, v)
	}
}

func (c *conf) persistCredentials(passo, uses *yaml.Node) {
	var valores []*yaml.Node
	for _, with := range todas(passo, "with") {
		valores = append(valores, todas(with, "persist-credentials")...)
	}
	// Falha fechada: sem valor, ou com um valor que não é false literal, reprova. `false` ou
	// "false" são os dois únicos jeitos aceitos (booleano e string, ambos com Value "false").
	if len(valores) == 0 {
		c.falha(uses, "actions/checkout sem persist-credentials: false (o token ficaria gravado no .git)")
		return
	}
	for _, v := range valores {
		if v.Kind != yaml.ScalarNode || v.Value != "false" {
			c.falha(uses, "actions/checkout sem persist-credentials: false (o token ficaria gravado no .git)")
			return
		}
	}
}

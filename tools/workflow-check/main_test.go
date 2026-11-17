package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Negativos plantados do checker. Cada caso parte de um workflow base válido, troca UM trecho e
// exige que a violação da regra certa apareça. Sem o controle (base limpa) um checker que
// reprova tudo pareceria provar alguma coisa, por isso os casos "passa" vêm junto.

const sha = "3d3c42e5aac5ba805825da76410c181273ba90b1"

const (
	topoBase    = "permissions:\n  contents: read\n"
	gatilhoBase = "on:\n  push:\n  pull_request:\n"
	jobBase     = "jobs:\n  ci:\n    runs-on: macos-latest\n    steps:\n" +
		"      - uses: actions/checkout@" + sha + " # v7.0.1\n" +
		"        with:\n          persist-credentials: false\n"
	baseYAML = "name: ci\n" + topoBase + gatilhoBase + jobBase
)

type caso struct {
	nome   string
	antes  string // trecho da base a trocar; vazio = sem troca
	depois string // troca do trecho
	anexo  string // texto acrescentado no fim (segundo documento)
	quer   string // trecho que a violação precisa conter; vazio = o workflow tem de passar
}

var casos = []caso{
	// Controles: formas legítimas que têm de passar. Sem elas, uma regra que proíbe demais
	// faria os negativos parecerem válidos.
	{nome: "controle: base limpa"},
	{nome: "controle: permissions de job só contents read", antes: "    runs-on: macos-latest\n",
		depois: "    runs-on: macos-latest\n    permissions:\n      contents: read\n"},
	{nome: "controle: permissions flow só contents read", antes: topoBase,
		depois: "permissions: {contents: read}\n"},
	{nome: "controle: chaves entre aspas normalizam para contents read", antes: topoBase,
		depois: "\"permissions\":\n  \"contents\": \"read\"\n"},
	{nome: "controle: on entre aspas", antes: "on:\n", depois: "\"on\":\n"},
	{nome: "controle: persist-credentials como string false", antes: "persist-credentials: false\n",
		depois: "persist-credentials: \"false\"\n"},
	{nome: "controle: env sem config do gitleaks", antes: "    runs-on: macos-latest\n",
		depois: "    runs-on: macos-latest\n    env:\n      GOFLAGS: -mod=readonly\n"},
	{nome: "controle: segundo documento limpo", anexo: "---\nname: outro\npermissions:\n  contents: read\non: push\n"},

	// Permissions: os bypasses que o shield provou.
	{nome: "bypass: id-token write junto com contents write", antes: topoBase,
		depois: "\"permissions\": {id-token: write, contents: write}\n", quer: "write em permissions"},
	{nome: "bypass: permissions write-all como string", antes: topoBase,
		depois: "permissions: \"write-all\"\n", quer: "write em permissions"},
	{nome: "bypass: espaço antes do dois-pontos", antes: topoBase,
		depois: "permissions : {contents: write}\n", quer: "write em permissions"},
	{nome: "bypass: job em flow com write-all", antes: jobBase,
		depois: "jobs:\n  ci: {runs-on: macos-latest, permissions: write-all, steps: [{uses: actions/checkout@" + sha + ", with: {persist-credentials: false}}]}\n",
		quer:   "write em permissions"},
	{nome: "bypass: job com contents write", antes: "    runs-on: macos-latest\n",
		depois: "    runs-on: macos-latest\n    permissions:\n      contents: write\n",
		quer:   "permissions de job fora da allowlist"},
	{nome: "bypass: job com id-token write", antes: "    runs-on: macos-latest\n",
		depois: "    runs-on: macos-latest\n    permissions: {id-token: write, contents: read}\n",
		quer:   "permissions de job fora da allowlist"},
	{nome: "bypass: job com write-all como string", antes: "    runs-on: macos-latest\n",
		depois: "    runs-on: macos-latest\n    permissions: write-all\n", quer: "write em permissions"},
	{nome: "bypass: permissions sem bloco no topo", antes: topoBase, depois: "",
		quer: "sem bloco permissions"},
	{nome: "bypass: permissions em lugar não previsto", antes: "          persist-credentials: false\n",
		depois: "          persist-credentials: false\n          permissions: write-all\n",
		quer:   "fora do topo e de job"},
	{nome: "bypass: alias no lugar de permissions", antes: "name: ci\n" + topoBase,
		depois: "name: ci\nx: &p write-all\npermissions: *p\n", quer: "alias YAML proibido"},
	{nome: "bypass: merge (<<) escondendo permissions", antes: "    runs-on: macos-latest\n",
		depois: "    <<: {permissions: write-all}\n    runs-on: macos-latest\n", quer: "merge (<<) proibido"},
	{nome: "bypass: write-all no segundo documento", anexo: "---\nname: x\npermissions: write-all\non: push\njobs: {}\n",
		quer: "write em permissions"},

	// Gatilhos: allowlist.
	{nome: "bypass: gatilho issue_comment", antes: "  pull_request:\n", depois: "  issue_comment:\n",
		quer: "gatilho proibido"},
	{nome: "bypass: gatilho pull_request_target", antes: "  push:\n", depois: "  pull_request_target:\n",
		quer: "gatilho proibido"},
	{nome: "bypass: gatilho workflow_run em lista", antes: gatilhoBase, depois: "on: [push, workflow_run]\n",
		quer: "gatilho proibido"},
	{nome: "bypass: workflow sem on", antes: gatilhoBase, depois: "", quer: "sem on"},

	// SHA e checkout.
	{nome: "bypass: uses por tag e não SHA", antes: "@" + sha + " # v7.0.1", depois: "@v4 # v7.0.1",
		quer: "não fixado em SHA"},
	{nome: "bypass: uses sem comentário de versão", antes: "@" + sha + " # v7.0.1", depois: "@" + sha,
		quer: "sem comentário da versão"},
	{nome: "bypass: Actions/Checkout com persist-credentials true", antes: "      - uses: actions/checkout@" + sha + " # v7.0.1\n        with:\n          persist-credentials: false\n",
		depois: "      - uses: Actions/Checkout@" + sha + " # v7.0.1\n        with:\n          persist-credentials: true\n",
		quer:   "actions/checkout sem persist-credentials"},
	{nome: "bypass: Actions/Checkout sem with", antes: "      - uses: actions/checkout@" + sha + " # v7.0.1\n        with:\n          persist-credentials: false\n",
		depois: "      - uses: Actions/Checkout@" + sha + " # v7.0.1\n",
		quer:   "actions/checkout sem persist-credentials"},
	{nome: "bypass: checkout sem with", antes: "        with:\n          persist-credentials: false\n", depois: "",
		quer: "actions/checkout sem persist-credentials"},
	{nome: "bypass: persist-credentials true em with e false em env", antes: "        with:\n          persist-credentials: false\n",
		depois: "        env:\n          persist-credentials: false\n        with:\n          persist-credentials: true\n",
		quer:   "actions/checkout sem persist-credentials"},

	// Env com config do gitleaks.
	{nome: "bypass: GITLEAKS_CONFIG no job", antes: "    runs-on: macos-latest\n",
		depois: "    runs-on: macos-latest\n    env:\n      GITLEAKS_CONFIG: x.toml\n", quer: "GITLEAKS_CONFIG"},
	{nome: "bypass: GITLEAKS_CONFIG_TOML no topo", antes: "name: ci\n",
		depois: "name: ci\nenv:\n  GITLEAKS_CONFIG_TOML: x\n", quer: "GITLEAKS_CONFIG"},
	{nome: "bypass: gitleaks_config em minúscula no step", antes: "        with:\n",
		depois: "        env:\n          gitleaks_config: x\n        with:\n", quer: "GITLEAKS_CONFIG"},
}

// mutado monta o workflow do caso. Trecho que não existe na base aborta o teste: sem isso, uma
// troca que não casa viraria um caso verde sem ter mutado nada.
func mutado(t *testing.T, c caso) string {
	t.Helper()
	src := baseYAML
	if c.antes != "" {
		if !strings.Contains(src, c.antes) {
			t.Fatalf("trecho da base não encontrado: %q", c.antes)
		}
		src = strings.Replace(src, c.antes, c.depois, 1)
	}
	return src + c.anexo
}

func achou(saida []string, trecho string) bool {
	for _, linha := range saida {
		if strings.Contains(linha, trecho) {
			return true
		}
	}
	return false
}

func TestCasos(t *testing.T) {
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			saida := check("caso.yml", []byte(mutado(t, c)))
			if c.quer == "" {
				if len(saida) > 0 {
					t.Fatalf("passava e foi reprovado:\n%s", strings.Join(saida, "\n"))
				}
				return
			}
			if !achou(saida, c.quer) {
				t.Fatalf("esperava violação com %q, saiu:\n%s", c.quer, strings.Join(saida, "\n"))
			}
		})
	}
}

// O ci.yml real é o controle positivo de verdade: se o checker reprovar o workflow que o
// projeto usa, a regra está errada, e não o workflow.
func TestCIReal(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if saida := check("ci.yml", src); len(saida) > 0 {
		t.Fatalf("ci.yml real reprovado:\n%s", strings.Join(saida, "\n"))
	}
}

// A extensão .yaml também tem de ser lida: um bypass por extensão seria o mesmo furo do awk.
func TestArquivoYAML(t *testing.T) {
	dir := t.TempDir()
	caminho := filepath.Join(dir, "ci.yaml")
	src := strings.Replace(baseYAML, topoBase, "permissions: write-all\n", 1)
	if err := os.WriteFile(caminho, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	if saida := checkFile(caminho); !achou(saida, "write em permissions") {
		t.Fatalf("arquivo .yaml com write-all não foi reprovado, saiu:\n%s", strings.Join(saida, "\n"))
	}
}

// Extensão que não é workflow reprova: o checker não pode olhar arquivo que o CI não executa.
func TestExtensaoInvalida(t *testing.T) {
	dir := t.TempDir()
	caminho := filepath.Join(dir, "ci.txt")
	if err := os.WriteFile(caminho, []byte(baseYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	if saida := checkFile(caminho); !achou(saida, "extensão não é .yml") {
		t.Fatalf("extensão .txt não foi reprovada, saiu:\n%s", strings.Join(saida, "\n"))
	}
}

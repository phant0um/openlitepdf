#!/bin/sh
# Negativo plantado do check de workflow. Cada mutação do ci.yml precisa reprovar com a
# mensagem da regra violada. Antes, os controles: o ci.yml real tem de passar, e uma permissão
# de job só com contents: read também tem de passar. Sem isso, um check que reprova tudo
# faria as mutações parecerem válidas, ou acusaria uma forma correta como proibida.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
src="$root/.github/workflows/ci.yml"

# Função de caso: $1 = arquivo mutado, $2 = trecho da mensagem da regra, $3 = rótulo.
# Reprovar sem a mensagem certa não conta: o check teria passado por outra regra.
reprova() {
	if out=$(sh "$root/scripts/check-workflow.sh" "$1" 2>&1); then
		echo "$out"
		echo "workflow-negative: FALHA, check passou com $3"
		exit 1
	fi
	if ! echo "$out" | grep -q "$2"; then
		echo "$out"
		echo "workflow-negative: FALHA, reprovou $3 mas não pela regra de $2"
		exit 1
	fi
	echo "workflow-negative: $3 reprovado ($2)"
}

# Controle positivo 1: o ci.yml real passa em todas as regras.
if ! sh "$root/scripts/check-workflow.sh" "$src" >/dev/null 2>&1; then
	echo "workflow-negative: FALHA, o ci.yml real foi reprovado"
	exit 1
fi

# Controle positivo 2: job com permissions só contents: read é a forma permitida. Se a regra
# de job reprovar isto, ela proíbe permissão legítima e o negativo de job não prova nada.
awk '{print} /^    runs-on: macos-latest$/ {print "    permissions:"; print "      contents: read"}' "$src" > "$tmp/jobread.yml"
if ! sh "$root/scripts/check-workflow.sh" "$tmp/jobread.yml" >/dev/null 2>&1; then
	echo "workflow-negative: FALHA, job com contents: read foi reprovado"
	exit 1
fi
echo "workflow-negative: controles passaram (ci.yml real e job com contents: read)"

# (i) SHA trocado por tag: a regra de pin tem de reprovar.
sed 's|actions/checkout@[0-9a-f]*|actions/checkout@v4|' "$src" > "$tmp/sha.yml"
reprova "$tmp/sha.yml" 'uses não fixado em SHA' 'SHA por tag'

# (ii) bloco permissions removido: a regra de permissão mínima tem de reprovar.
sed '/^permissions:/d; /^  contents: read$/d' "$src" > "$tmp/perm.yml"
reprova "$tmp/perm.yml" 'sem bloco permissions' 'permissions ausente'

# (iii) write-all no topo: a allowlist reprova, e a regra de write também.
sed 's/^permissions:$/permissions: write-all/; /^  contents: read$/d' "$src" > "$tmp/writeall.yml"
reprova "$tmp/writeall.yml" 'write em permissions' 'permissions: write-all'

# (iv) job com contents: write: a regra de job tem de reprovar, não só a de write.
awk '{print} /^    runs-on: macos-latest$/ {print "    permissions:"; print "      contents: write"}' "$src" > "$tmp/jobwrite.yml"
reprova "$tmp/jobwrite.yml" 'permissions de job fora da allowlist' 'job com contents: write'

# (v) gatilho pull_request_target: trocar o push por ele tem de reprovar.
sed 's/^  push:$/  pull_request_target:/' "$src" > "$tmp/prt.yml"
reprova "$tmp/prt.yml" 'gatilho proibido' 'pull_request_target'

# (vi) gatilho workflow_run: trocar o pull_request por ele tem de reprovar.
sed 's/^  pull_request:$/  workflow_run:/' "$src" > "$tmp/wr.yml"
reprova "$tmp/wr.yml" 'gatilho proibido' 'workflow_run'

# (vii) checkout sem persist-credentials: false: o token ficaria gravado no .git.
sed '/persist-credentials: false/d' "$src" > "$tmp/pc.yml"
reprova "$tmp/pc.yml" 'sem persist-credentials: false' 'persist-credentials ausente'

echo "workflow-negative: ok (controles passaram; SHA, permissions, write-all, job, gatilhos e persist-credentials reprovados)"

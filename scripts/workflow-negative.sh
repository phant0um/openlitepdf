#!/bin/sh
# Negativo plantado do check de workflow. Cada mutação do ci.yml precisa reprovar com a
# mensagem da regra violada. Antes, o controle: o ci.yml real tem de passar, senão uma
# checagem quebrada que reprova tudo faria as mutações parecerem válidas.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
src="$root/.github/workflows/ci.yml"

# Controle positivo.
if ! sh "$root/scripts/check-workflow.sh" "$src" >/dev/null 2>&1; then
	echo "workflow-negative: FALHA, o ci.yml real foi reprovado"
	exit 1
fi

# (i) SHA trocado por tag: a regra de pin tem de reprovar.
sed 's|actions/checkout@[0-9a-f]*|actions/checkout@v4|' "$src" > "$tmp/sha.yml"
if out=$(sh "$root/scripts/check-workflow.sh" "$tmp/sha.yml" 2>&1); then
	echo "$out"
	echo "workflow-negative: FALHA, check passou com uses fora de SHA"
	exit 1
fi
if ! echo "$out" | grep -q 'uses não fixado em SHA'; then
	echo "$out"
	echo "workflow-negative: FALHA, reprovou mas não pela regra de SHA"
	exit 1
fi
echo "workflow-negative: SHA por tag reprovado (ok)"

# (ii) bloco permissions removido: a regra de permissão mínima tem de reprovar.
sed '/^permissions:/d; /^  contents: read$/d' "$src" > "$tmp/perm.yml"
if out=$(sh "$root/scripts/check-workflow.sh" "$tmp/perm.yml" 2>&1); then
	echo "$out"
	echo "workflow-negative: FALHA, check passou sem permissions"
	exit 1
fi
if ! echo "$out" | grep -q 'sem bloco permissions'; then
	echo "$out"
	echo "workflow-negative: FALHA, reprovou mas não pela regra de permissions"
	exit 1
fi
echo "workflow-negative: permissions ausente reprovado (ok)"
echo "workflow-negative: ok (controle passou; SHA e permissions reprovados)"

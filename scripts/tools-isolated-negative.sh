#!/bin/sh
# Negativo plantado do gate tools-isolated. O gate só vale se reprovar uma diretiva tool de
# verdade. Controle primeiro: o go.mod real tem de passar, senão um gate quebrado que reprova
# tudo faria o negativo parecer válido. Depois, a cópia com uma linha tool tem de reprovar
# pela mensagem do próprio gate.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if ! sh "$root/scripts/tools-isolated.sh" >/dev/null 2>&1; then
	echo "tools-isolated-negative: FALHA, o go.mod real foi reprovado"
	exit 1
fi

cp "$root/go.mod" "$tmp/go.mod"
printf '\ntool github.com/google/go-licenses\n' >> "$tmp/go.mod"
if out=$(sh "$root/scripts/tools-isolated.sh" "$tmp/go.mod" 2>&1); then
	echo "$out"
	echo "tools-isolated-negative: FALHA, gate passou com diretiva tool"
	exit 1
fi
if ! echo "$out" | grep -q 'tools-isolated: FALHA'; then
	echo "$out"
	echo "tools-isolated-negative: FALHA, reprovou mas não pelo gate"
	exit 1
fi
echo "tools-isolated-negative: ok (controle passou; diretiva tool reprovada)"

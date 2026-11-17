#!/bin/sh
# Negativo plantado do notice-check. Injeta no relatório do go-licenses uma dependência falsa
# sem atribuição no NOTICE. O gate só vale se reprovar com a mensagem da conferência de
# módulos. Controle positivo antes: sem ele, um check quebrado que reprova tudo passaria.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Controle positivo: relatório real, sem injeção, tem de passar.
if ! sh scripts/notice.sh check NOTICE >/dev/null 2>&1; then
	echo "notice-negative: FALHA, o check reprovou o NOTICE real (controle)"
	exit 1
fi

# Relatório real + uma linha falsa, no formato do go-licenses (pacote,url,licença).
# O pacote não existe no NOTICE: tem de ser reprovado por falta de atribuição.
go tool -modfile=tools/go-licenses/go.mod go-licenses report ./... --ignore openlitepdf > "$tmp/real.csv"
cp "$tmp/real.csv" "$tmp/injetado.csv"
echo "example.com/falso/pacote,https://example.com/falso,MIT" >> "$tmp/injetado.csv"

if out=$(NOTICE_REPORT="$tmp/injetado.csv" sh scripts/notice.sh check NOTICE 2>&1); then
	echo "$out"
	echo "notice-negative: FALHA, check passou com dependência sem atribuição"
	exit 1
fi
if ! echo "$out" | grep -q 'módulo sem atribuição no NOTICE: example.com/falso/pacote'; then
	echo "$out"
	echo "notice-negative: FALHA, reprovou mas não pela conferência de módulos"
	exit 1
fi
echo "$out"
echo "notice-negative: ok (check reprovou example.com/falso/pacote sem atribuição)"

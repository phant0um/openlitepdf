#!/bin/sh
# Negativo plantado do gate gitleaks-config. Controle primeiro: diretório vazio passa. Depois,
# cada arquivo de bypass plantado tem de reprovar pela mensagem do próprio gate. Sem o controle,
# um gate que reprova tudo pareceria provar alguma coisa.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if ! sh "$root/scripts/gitleaks-config.sh" "$tmp" >/dev/null 2>&1; then
	echo "gitleaks-config-negative: FALHA, diretório limpo foi reprovado"
	exit 1
fi

for arq in .gitleaksignore .gitleaks.toml .GitleaksIgnore; do
	rm -f "$tmp"/.gitleaksignore "$tmp"/.gitleaks.toml "$tmp"/.GitleaksIgnore
	: > "$tmp/$arq"
	if out=$(sh "$root/scripts/gitleaks-config.sh" "$tmp" 2>&1); then
		echo "$out"
		echo "gitleaks-config-negative: FALHA, gate passou com $arq"
		exit 1
	fi
	if ! echo "$out" | grep -q 'gitleaks-config: FALHA'; then
		echo "$out"
		echo "gitleaks-config-negative: FALHA, reprovou $arq mas não pelo gate"
		exit 1
	fi
	echo "gitleaks-config-negative: $arq reprovado (ok)"
done
echo "gitleaks-config-negative: ok (controle passou; .gitleaksignore e .gitleaks.toml reprovados)"

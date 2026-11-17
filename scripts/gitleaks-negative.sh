#!/bin/sh
# Negativo plantado do gitleaks. Um gitleaks que nunca acha nada também "passa" num gate de
# segredo, então o negativo exige o achado de verdade: saída com `leaks found: 1` e a regra
# aws-access-token. O segredo é montado em runtime, nunca literal no repo, senão o próprio
# gitleaks do histórico acusaria este script.
# Três casos: controle limpo passa; segredo nu reprova; segredo com `gitleaks:allow` na linha
# também reprova, porque --ignore-gitleaks-allow desliga o comentário. Sem a flag, o terceiro
# caso passaria, e é isso que o negativo prova.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
GL="go tool -modfile=$root/tools/gitleaks/go.mod gitleaks"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Monta um repo git temporário com um arquivo. $1 = nome do repo, $2 = conteúdo do arquivo.
repo() {
	mkdir "$tmp/$1"
	cd "$tmp/$1"
	git init -q .
	git config user.name negativo
	git config user.email negativo@localhost
	git config commit.gpgsign false
	printf '%s\n' "$2" > arquivo.txt
	git add arquivo.txt
	git commit -q -m "$1"
	cd "$root"
}

p1=AKIA
p2=ZQ3PLM2N
p3=RXVDKTJ7
segredo="aws_access_key_id = \"$p1$p2$p3\""

# Controle positivo: sem segredo, o gitleaks tem de passar.
repo limpo "texto sem segredo"
if ! $GL git --redact --no-banner --ignore-gitleaks-allow --verbose "$tmp/limpo" >/dev/null 2>&1; then
	echo "gitleaks-negative: FALHA, repo limpo foi reprovado pelo gitleaks"
	exit 1
fi

# Caso 1: segredo nu. Tem de reprovar com o achado, não só com código de saída diferente.
repo nu "$segredo"
if out=$($GL git --redact --no-banner --ignore-gitleaks-allow --verbose "$tmp/nu" 2>&1); then
	echo "$out"
	echo "gitleaks-negative: FALHA, segredo nu passou"
	exit 1
fi
if ! echo "$out" | grep -q 'leaks found: 1' || ! echo "$out" | grep -q 'aws-access-token'; then
	echo "$out"
	echo "gitleaks-negative: FALHA, reprovou sem o achado aws-access-token"
	exit 1
fi
echo "gitleaks-negative: segredo nu reprovado (leaks found: 1, aws-access-token)"

# Caso 2 (prova a flag): mesmo segredo com gitleaks:allow na linha. Tem de AINDA reprovar.
repo allow "$segredo # gitleaks:allow"
if out=$($GL git --redact --no-banner --ignore-gitleaks-allow --verbose "$tmp/allow" 2>&1); then
	echo "$out"
	echo "gitleaks-negative: FALHA, gitleaks:allow silenciou o segredo com --ignore-gitleaks-allow"
	exit 1
fi
if ! echo "$out" | grep -q 'leaks found: 1'; then
	echo "$out"
	echo "gitleaks-negative: FALHA, reprovou o caso allow sem o achado"
	exit 1
fi
echo "gitleaks-negative: gitleaks:allow reprovado com --ignore-gitleaks-allow (ok)"
echo "gitleaks-negative: ok (controle passou; segredo nu e gitleaks:allow reprovados pelo achado)"

#!/bin/sh
# Negativo plantado do gitleaks. Um gitleaks que nunca acha nada também "passa" num gate de
# segredo, então o negativo exige o achado de verdade: saída com `leaks found: 1` e a regra
# aws-access-token. O segredo é montado em runtime, nunca literal no repo, senão o próprio
# gitleaks do histórico acusaria este script.
# Os args vêm de scripts/gitleaks-args, o mesmo arquivo do make e do hook: o negativo testa o
# gate real, e não uma lista copiada que poderia divergir.
# Casos: controle limpo passa; segredo nu reprova com o achado; `gitleaks:allow` SEM a flag
# passa (controle diferencial: prova que é a flag que fecha o bypass); `gitleaks:allow` COM os
# args do gate reprova com o achado.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
GL="go tool -modfile=$root/tools/gitleaks/go.mod gitleaks"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Args do gate, lidos do arquivo único. Sem o arquivo, o cat falha e o set -e para o negativo.
args=$(cat "$root/scripts/gitleaks-args")
# Mesmos args sem a flag de bypass: é a versão de controle do caso allow.
sem_flag=$(printf '%s\n' "$args" | sed 's/--ignore-gitleaks-allow//')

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

# Controle positivo: sem segredo, o gitleaks tem de passar com os args do gate.
repo limpo "texto sem segredo"
# Só o código de saída importa: o repo limpo não tem achado para mostrar, então a saída é descartada.
if ! $GL git $args --verbose "$tmp/limpo" >/dev/null 2>&1; then
	echo "gitleaks-negative: FALHA, repo limpo foi reprovado pelo gitleaks"
	exit 1
fi

# Caso 1: segredo nu. Tem de reprovar com o achado, não só com código de saída diferente.
repo nu "$segredo"
if out=$($GL git $args --verbose "$tmp/nu" 2>&1); then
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

# Caso 2 (controle diferencial): segredo com gitleaks:allow SEM a flag. Tem de PASSAR. Se reprovar,
# o comentário não está sendo honrado e o caso 3 não prova nada. Sem este controle, um gitleaks que
# reprova tudo faria o caso 3 parecer fechado pela flag.
repo allowsemflag "$segredo # gitleaks:allow"
if ! $GL git $sem_flag --verbose "$tmp/allowsemflag" >/dev/null 2>&1; then
	echo "gitleaks-negative: FALHA, controle sem a flag reprovou: o caso allow não prova a flag"
	exit 1
fi
echo "gitleaks-negative: controle sem --ignore-gitleaks-allow passou (o comentário cala o achado)"

# Caso 3 (prova a flag): mesmo segredo com gitleaks:allow, COM os args do gate. Tem de reprovar
# com o achado. Se passar, a flag saiu de scripts/gitleaks-args e o gate ficou cego.
repo allow "$segredo # gitleaks:allow"
if out=$($GL git $args --verbose "$tmp/allow" 2>&1); then
	echo "$out"
	echo "gitleaks-negative: FALHA, gitleaks:allow silenciou o segredo com os args do gate"
	exit 1
fi
if ! echo "$out" | grep -q 'leaks found: 1'; then
	echo "$out"
	echo "gitleaks-negative: FALHA, reprovou o caso allow sem o achado"
	exit 1
fi
echo "gitleaks-negative: gitleaks:allow reprovado com os args do gate (ok)"
echo "gitleaks-negative: ok (controles passaram; segredo nu e gitleaks:allow reprovados pelo achado)"

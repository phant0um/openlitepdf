#!/bin/sh
# Negativo plantado do gitleaks. Um gitleaks que nunca acha nada também "passa" num gate de
# segredo, então o negativo exige o achado de verdade: saída com `leaks found: 1` e a regra
# aws-access-token. O segredo é montado em runtime, nunca literal no repo, senão o próprio
# gitleaks do histórico acusaria este script.
# Os args vêm de scripts/gitleaks-args, o mesmo arquivo do make e do hook: o negativo testa o
# gate real, e não uma lista copiada que poderia divergir.
# Os casos com segredo passam pela RECEITA do `make gitleaks` (via GITLEAKS_TARGET), não pelo
# binário: é a receita que tem as flags e o env -u. Só o controle sem a flag chama o binário
# direto, porque precisa de args diferentes do gate.
# Casos: controle limpo passa; segredo nu reprova com o achado e sem o segredo na saída;
# `gitleaks:allow` SEM a flag passa (controle diferencial: prova que é a flag que fecha o bypass);
# `gitleaks:allow` COM os args do gate reprova com o achado; allowlist via GITLEAKS_CONFIG no
# ambiente NÃO solta o segredo pela receita (env -u), e o mesmo ambiente solta no binário direto
# (controle que prova que a variável está viva, senão o caso seria vazio).
set -eu
# set -f: os args do gate vêm sem aspas (`$args`, `$sem_flag`); sem ele um `*` seria expandido
# em nomes de arquivo, e o negativo testaria uma lista diferente da que o gate usa.
set -f

root=$(cd "$(dirname "$0")/.." && pwd)
# Receita do make e raiz do repo chegam por env (ver o Makefile). Sem env, o script roda sozinho.
MK="${GITLEAKS_MAKE:-make}"
REPO="${REPO_DIR:-$root}"
GL="go tool -modfile=$root/tools/gitleaks/go.mod gitleaks"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Args do gate, lidos do arquivo único. Sem o arquivo, o cat falha e o set -e para o negativo.
args=$(cat "$root/scripts/gitleaks-args")
# Mesmos args sem a flag de bypass: é a versão de controle do caso allow.
sem_flag=$(printf '%s\n' "$args" | sed 's/--ignore-gitleaks-allow//')

# Monta um repo git temporário com um arquivo. $1 = nome do repo, $2 = conteúdo do arquivo.
# $3 (opcional) = conteúdo de um .gitattributes, commitado ANTES do arquivo: é o que muda o diff.
repo() {
	mkdir "$tmp/$1"
	cd "$tmp/$1"
	git init -q .
	git config user.name negativo
	git config user.email negativo@localhost
	git config commit.gpgsign false
	if [ -n "${3:-}" ]; then
		printf '%s\n' "$3" > .gitattributes
		git add .gitattributes
		git commit -q -m "$1-attributes"
	fi
	printf '%s\n' "$2" > arquivo.txt
	git add arquivo.txt
	git commit -q -m "$1"
	cd "$root"
}

p1=AKIA
p2=ZQ3PLM2N
p3=RXVDKTJ7
segredo="aws_access_key_id = \"$p1$p2$p3\""

# Allowlist que libera o arquivo arquivo.txt (onde o segredo está). Fica fora do repo temporário.
# Ela só é usada pelo caso de ambiente: prova que GITLEAKS_CONFIG, se chegar ao gitleaks, solta o segredo.
printf '%s\n' '[allowlist]' "paths = ['''arquivo\\.txt''']" > "$tmp/liberal.toml"

# Controle positivo: sem segredo, a RECEITA do make tem de passar com os args do gate.
repo limpo "texto sem segredo"
if ! $MK -C "$REPO" -s gitleaks GITLEAKS_TARGET="$tmp/limpo" >/dev/null 2>&1; then
	echo "gitleaks-negative: FALHA, repo limpo foi reprovado pela receita do make gitleaks"
	exit 1
fi
echo "gitleaks-negative: controle limpo passou pela receita do make gitleaks"

# Caso 1: segredo nu pela receita. Tem de reprovar com o achado, não só com código de saída diferente.
repo nu "$segredo"
if out=$($MK -C "$REPO" -s gitleaks GITLEAKS_TARGET="$tmp/nu" 2>&1); then
	echo "$out"
	echo "gitleaks-negative: FALHA, segredo nu passou pela receita do make"
	exit 1
fi
if ! echo "$out" | grep -q 'leaks found: 1'; then
	echo "$out"
	echo "gitleaks-negative: FALHA, reprovou sem o achado (leaks found: 1)"
	exit 1
fi
echo "gitleaks-negative: segredo nu reprovado pela receita (leaks found: 1)"

# Caso de redact: a receita roda COM --verbose (GITLEAKS_VERBOSE). Sem verbose o gitleaks não
# imprime o valor, então "valor ausente" passaria de graça mesmo sem --redact. Com verbose, o valor
# sairia se a flag faltasse; a ausência dele é a prova. A regra aws-access-token só aparece com
# verbose, então também é exigida aqui. Esse é o ÚNICO caso que usa --verbose.
if out=$($MK -C "$REPO" -s gitleaks GITLEAKS_TARGET="$tmp/nu" GITLEAKS_VERBOSE=--verbose 2>&1); then
	echo "$out"
	echo "gitleaks-negative: FALHA, segredo nu passou na receita com verbose"
	exit 1
fi
if ! echo "$out" | grep -q 'aws-access-token'; then
	echo "$out"
	echo "gitleaks-negative: FALHA, reprovou com verbose sem a regra aws-access-token"
	exit 1
fi
# --redact: o valor montado não pode aparecer na saída verbose.
if echo "$out" | grep -q "$p1$p2$p3"; then
	echo "$out"
	echo "gitleaks-negative: FALHA, o segredo apareceu na saída verbose (--redact fora da receita)"
	exit 1
fi
echo "gitleaks-negative: redact ok (verbose: regra aws-access-token, valor ausente)"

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
if out=$($MK -C "$REPO" -s gitleaks GITLEAKS_TARGET="$tmp/allow" 2>&1); then
	echo "$out"
	echo "gitleaks-negative: FALHA, gitleaks:allow silenciou o segredo pela receita do make"
	exit 1
fi
if ! echo "$out" | grep -q 'leaks found: 1'; then
	echo "$out"
	echo "gitleaks-negative: FALHA, reprovou o caso allow sem o achado"
	exit 1
fi
echo "gitleaks-negative: gitleaks:allow reprovado pela receita com o achado (ok)"

# Caso 4 (allowlist pelo ambiente): GITLEAKS_CONFIG com allowlist que libera o segredo. A receita
# tem de AINDA reprovar, porque o env -u a neutraliza. Sem o env -u, este caso passaria.
if out=$(GITLEAKS_CONFIG="$tmp/liberal.toml" $MK -C "$REPO" -s gitleaks GITLEAKS_TARGET="$tmp/nu" 2>&1); then
	echo "$out"
	echo "gitleaks-negative: FALHA, GITLEAKS_CONFIG do ambiente soltou o segredo pela receita do make"
	exit 1
fi
if ! echo "$out" | grep -q 'leaks found: 1'; then
	echo "$out"
	echo "gitleaks-negative: FALHA, reprovou o caso de ambiente sem o achado"
	exit 1
fi
echo "gitleaks-negative: GITLEAKS_CONFIG no ambiente reprovado pela receita (env -u ativo)"

# Controle do caso 4: o MESMO ambiente no binário direto tem de SOLTAR o segredo. Sem isso, o caso
# acima poderia reprovar porque a variável nunca chega ao gitleaks, e o env -u não estaria provado.
if ! GITLEAKS_CONFIG="$tmp/liberal.toml" $GL git $args --verbose "$tmp/nu" >/dev/null 2>&1; then
	echo "gitleaks-negative: FALHA, a allowlist por env não soltou o segredo no binário direto (caso 4 seria vazio)"
	exit 1
fi
echo "gitleaks-negative: controle do ambiente: binário direto com GITLEAKS_CONFIG passa (a variável está viva)"

# Caso 5 (achado 8): .gitattributes `*.txt -diff` com o segredo no arquivo. O git mostra o arquivo
# como binário e o gitleaks não vê o segredo. O controle abaixo prova o bypass REAL: o binário direto
# tem de passar. Sem isso, o caso seguinte reprovaria por outro motivo e não provaria o gate de atributo.
repo attr "$segredo" '*.txt -diff'
if ! $GL git $args --verbose "$tmp/attr" >/dev/null 2>&1; then
	echo "gitleaks-negative: FALHA, o bypass por -diff não ficou provado (binário direto reprovou)"
	exit 1
fi
echo "gitleaks-negative: controle do bypass: binário direto passa com *.txt -diff (o gitleaks não vê o segredo)"
# A receita tem de reprovar pelo gate de atributo, antes de o gitleaks rodar sobre o alvo.
if out=$($MK -C "$REPO" -s gitleaks GITLEAKS_TARGET="$tmp/attr" 2>&1); then
	echo "$out"
	echo "gitleaks-negative: FALHA, .gitattributes com -diff passou pela receita do make"
	exit 1
fi
if ! echo "$out" | grep -q 'gitleaks-config: FALHA, atributo de diff'; then
	echo "$out"
	echo "gitleaks-negative: FALHA, reprovou o caso de atributo sem o gate de atributo"
	exit 1
fi
echo "gitleaks-negative: .gitattributes com -diff reprovado pela receita (gate de atributo)"

echo "gitleaks-negative: ok (controles passaram; segredo nu, gitleaks:allow, GITLEAKS_CONFIG e .gitattributes -diff reprovados pela receita)"

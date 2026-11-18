#!/bin/sh
# Negativo plantado das variáveis do gate gitleaks (achado 1). Antes, GITLEAKS_VERBOSE, GITLEAKS_TARGET,
# GITLEAKS_ARGS e GITLEAKS vinham da linha de comando sem checagem: `GITLEAKS_VERBOSE=--config=x`
# injetava flag no gitleaks, e o args-check nunca via. Cada caso tem de reprovar pela mensagem do
# $(error) da receita, ou ser ignorado pelo override do Makefile (e aí o achado continua aparecendo).
# Controle primeiro: GITLEAKS_VERBOSE=--verbose (valor aceito) passa num repo limpo.
# Os casos de override usam o repo com gitleaks:allow, porque é o único que muda de resultado se
# o override falhar: a sobrescrita tira --ignore-gitleaks-allow, o comentário cala o segredo e o
# caso passa. Com o repo nu, a sobrescrita passaria sem ninguém perceber.
set -eu
# set -f: os args chegam sem aspas na linha do make; um `*` no valor seria expandido pelo shell.
set -f

root=$(cd "$(dirname "$0")/.." && pwd)
# Receita do make e raiz do repo chegam por env (ver o Makefile). Sem env, o script roda sozinho.
MK="${GITLEAKS_MAKE:-make}"
REPO="${REPO_DIR:-$root}"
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

# Segredo montado em runtime (o literal não existe no repo, senão o gitleaks do histórico acusaria este script).
p1=AKIA
p2=ZQ3PLM2N
p3=RXVDKTJ7
segredo="aws_access_key_id = \"$p1$p2$p3\""

repo limpo "texto sem segredo"
repo nu "$segredo"
repo allow "$segredo # gitleaks:allow"

# Caso que tem de REPROVAR pela mensagem do make. $1 = descrição, $2 = trecho exigido, resto = comando.
exige_erro() {
	desc=$1
	trecho=$2
	shift 2
	if out=$("$@" 2>&1); then
		echo "$out"
		echo "gitleaks-vars-negative: FALHA, $desc passou"
		exit 1
	fi
	if ! echo "$out" | grep -q "$trecho"; then
		echo "$out"
		echo "gitleaks-vars-negative: FALHA, $desc reprovou sem a mensagem ($trecho)"
		exit 1
	fi
	echo "gitleaks-vars-negative: $desc reprovado (ok: $trecho)"
}

# Caso de OVERRIDE: a sobrescrita tem de ser ignorada, então o gitleaks roda com os args do gate e
# ACHA o segredo (leaks found: 1). Se passar, a sobrescrita chegou ao gitleaks. $1 = descrição, resto = comando.
exige_achado() {
	desc=$1
	shift
	if out=$("$@" 2>&1); then
		echo "$out"
		echo "gitleaks-vars-negative: FALHA, $desc passou: a sobrescrita chegou ao gitleaks"
		exit 1
	fi
	if ! echo "$out" | grep -q 'leaks found: 1'; then
		echo "$out"
		echo "gitleaks-vars-negative: FALHA, $desc reprovou sem o achado (leaks found: 1)"
		exit 1
	fi
	echo "gitleaks-vars-negative: $desc ignorado pelo override, achado mantido (ok)"
}

# Controle positivo: o valor aceito de GITLEAKS_VERBOSE tem de passar num repo limpo.
if ! out=$("$MK" -C "$REPO" -s gitleaks GITLEAKS_VERBOSE=--verbose GITLEAKS_TARGET="$tmp/limpo" 2>&1); then
	echo "$out"
	echo "gitleaks-vars-negative: FALHA, GITLEAKS_VERBOSE=--verbose (valor aceito) foi reprovado"
	exit 1
fi
echo "gitleaks-vars-negative: controle GITLEAKS_VERBOSE=--verbose aceito"

# GITLEAKS_VERBOSE: só vazio ou --verbose. Um valor com flag tem de parar a receita.
exige_erro "GITLEAKS_VERBOSE=--config=x" 'aceita só vazio ou --verbose' \
	"$MK" -C "$REPO" -s gitleaks GITLEAKS_VERBOSE=--config=x GITLEAKS_TARGET="$tmp/limpo"

# GITLEAKS_TARGET: sem - no início, senão vira flag do gitleaks (log-opts reduz a varredura).
exige_erro "GITLEAKS_TARGET=--log-opts=--max-count=0" 'não pode começar com -' \
	"$MK" -C "$REPO" -s gitleaks GITLEAKS_TARGET=--log-opts=--max-count=0

# GITLEAKS_TARGET: exatamente uma palavra. Duas palavras viram dois alvos ou um argumento solto.
exige_erro "GITLEAKS_TARGET='a b'" 'exatamente uma palavra' \
	"$MK" -C "$REPO" -s gitleaks GITLEAKS_TARGET='a b'

# GITLEAKS_ARGS na linha de comando: esvaziar a lista tira --ignore-gitleaks-allow. O override tem de segurar.
exige_achado "GITLEAKS_ARGS= na linha de comando (repo allow)" \
	"$MK" -C "$REPO" -s gitleaks GITLEAKS_ARGS= GITLEAKS_TARGET="$tmp/allow"

# O mesmo por MAKEFLAGS (vale para o make que roda por dentro de outro, como o ci): tem de segurar.
exige_achado "MAKEFLAGS=GITLEAKS_ARGS= (repo allow)" \
	env MAKEFLAGS=GITLEAKS_ARGS= "$MK" -C "$REPO" -s gitleaks GITLEAKS_TARGET="$tmp/allow"

# O mesmo com o repo nu: o achado tem de continuar, e a receita não pode sair verde com a sobrescrita.
exige_achado "MAKEFLAGS=GITLEAKS_ARGS= (repo nu)" \
	env MAKEFLAGS=GITLEAKS_ARGS= "$MK" -C "$REPO" -s gitleaks GITLEAKS_TARGET="$tmp/nu"

# GITLEAKS na linha de comando: trocar o binário por true faria o gate passar sem varrer nada.
exige_achado "GITLEAKS=true na linha de comando (repo allow)" \
	"$MK" -C "$REPO" -s gitleaks GITLEAKS=true GITLEAKS_TARGET="$tmp/allow"

echo "gitleaks-vars-negative: ok (controle passou; GITLEAKS_VERBOSE, GITLEAKS_TARGET reprovados pela receita; GITLEAKS_ARGS e GITLEAKS ignorados pelo override)"

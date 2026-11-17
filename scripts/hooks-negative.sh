#!/bin/sh
# Negativo plantado do hook pre-commit. O gate só vale se reprovar pelo motivo certo:
# um hook que reprova tudo também "reprova" e não prova nada. Por isso há um controle
# positivo primeiro, e cada negativo exige a mensagem da própria checagem.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

cd "$tmp"
git init -q .
git config user.name negativo
git config user.email negativo@localhost
git config commit.gpgsign false
# Hook apontado do repo real: o teste exercita o .githooks/pre-commit de verdade, não uma cópia.
git config core.hooksPath "$root/.githooks"
# O hook chama `go tool -modfile=tools/gitleaks/go.mod gitleaks`: o módulo da ferramenta tem
# de estar no repo temporário, senão o go não acha o modfile e o hook quebra antes do gitleaks.
# Copiar go.mod, go.sum e o módulo da ferramenta faz a versão pinada resolver, sem install global.
cp "$root/go.mod" "$root/go.sum" .
mkdir tools && cp -R "$root/tools/gitleaks" tools/

# Controle positivo: código limpo tem de passar. Sem ele, um hook quebrado que reprova
# tudo faria os dois negativos abaixo parecerem válidos.
printf 'package main\n\nfunc main() {}\n' > ok.go
git add ok.go
if ! out=$(git commit -q -m controle 2>&1); then
	echo "$out"
	echo "hooks-negative: FALHA, controle limpo foi reprovado"
	exit 1
fi

# (i) .go mal formatado: o gofmt tem de reprovar. Sem segredo aqui, para isolar a causa.
printf 'package main\nfunc  main( ) {}\n' > bad.go
git add bad.go
if out=$(git commit -q -m fmt 2>&1); then
	echo "hooks-negative: FALHA, commit com .go mal formatado passou"
	exit 1
fi
if ! echo "$out" | grep -q 'gofmt reprova bad.go'; then
	echo "$out"
	echo "hooks-negative: FALHA, reprovou mas não pelo gofmt"
	exit 1
fi
echo "hooks-negative: gofmt reprovou bad.go (ok)"
git rm -q --cached bad.go
rm -f bad.go

# (ii) segredo falso: o gitleaks tem de reprovar. Chave AWS = "AKIA" + 16 chars de base32
# (A-Z e 2-7; a regra do gitleaks exige esse alfabeto, por isso não usar 8 ou 0).
# O literal não existe em nenhum arquivo do repo: as partes são concatenadas em runtime,
# senão o gitleaks do histórico acusaria este próprio script.
p1=AKIA
p2=ZQ3PLM2N
p3=RXVDKTJ7
printf 'aws_access_key_id = "%s%s%s"\n' "$p1" "$p2" "$p3" > segredo.txt
git add segredo.txt
if out=$(git commit -q -m seg 2>&1); then
	echo "hooks-negative: FALHA, commit com segredo passou"
	exit 1
fi
# A mensagem do próprio hook não basta: ela sai mesmo se o gitleaks falhar por outro motivo
# (binário ausente, erro de módulo). Exige o achado do gitleaks, `leaks found: 1`, na saída.
if ! echo "$out" | grep -q 'leaks found: 1'; then
	echo "$out"
	echo "hooks-negative: FALHA, reprovou mas o gitleaks não achou o segredo (leaks found: 1)"
	exit 1
fi
echo "hooks-negative: gitleaks reprovou segredo.txt (ok)"
echo "hooks-negative: ok (controle passou; gofmt e gitleaks reprovaram)"

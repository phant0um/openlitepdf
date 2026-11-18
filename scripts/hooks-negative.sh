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
# O hook lê as flags de scripts/gitleaks-args (fonte única, ver o comentário no hook). O repo
# temporário precisa do mesmo arquivo; sem ele o cat falharia e o controle limpo cairia antes.
mkdir scripts && cp "$root/scripts/gitleaks-args" scripts/
# O hook também chama scripts/gitleaks-config.sh (achado 8: atributo de diff). Sem a cópia o controle
# limpo cairia com "can't open", e os negativos abaixo passariam por motivo errado.
cp "$root/scripts/gitleaks-config.sh" scripts/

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

# (iii) segredo com gitleaks:allow na linha, pelo hook real. O comentário é o bypass que a flag
# --ignore-gitleaks-allow fecha: com ela o hook tem de reprovar. Exige o achado, não a frase do
# hook. Tira o segredo.txt do índice antes, para o commit só ter o caso (iii).
git rm -q --cached segredo.txt
rm -f segredo.txt
printf 'aws_access_key_id = "%s%s%s" # gitleaks:allow\n' "$p1" "$p2" "$p3" > allow.txt
git add allow.txt
if out=$(git commit -q -m allow 2>&1); then
	echo "hooks-negative: FALHA, commit com gitleaks:allow passou pelo hook"
	exit 1
fi
# O hook roda sem --verbose, então a saída traz `leaks found: 1` mas não a RuleID. O achado é
# o que se exige aqui; a regra aws-access-token é provada pelo negativo do gitleaks-negative.sh.
if ! echo "$out" | grep -q 'leaks found: 1'; then
	echo "$out"
	echo "hooks-negative: FALHA, reprovou o caso allow sem o achado (leaks found: 1)"
	exit 1
fi
echo "hooks-negative: gitleaks:allow reprovado pelo hook com o achado (ok)"

# (iv) allowlist pelo AMBIENTE no hook real. GITLEAKS_CONFIG com allowlist que libera segredo.txt
# tem de NÃO soltar o segredo: o hook tira a variável com env -u antes de chamar o gitleaks. Sem o
# env -u, o gitleaks leria a allowlist e o commit passaria. O caso (iii) já foi tirado do índice.
git rm -q --cached allow.txt
rm -f allow.txt
printf 'aws_access_key_id = "%s%s%s"\n' "$p1" "$p2" "$p3" > segredo.txt
git add segredo.txt
printf '%s\n' '[allowlist]' "paths = ['''segredo\\.txt''']" > "$tmp/liberal.toml"
if out=$(GITLEAKS_CONFIG="$tmp/liberal.toml" git commit -q -m env 2>&1); then
	echo "hooks-negative: FALHA, GITLEAKS_CONFIG do ambiente soltou o segredo pelo hook"
	exit 1
fi
if ! echo "$out" | grep -q 'leaks found: 1'; then
	echo "$out"
	echo "hooks-negative: FALHA, reprovou o caso de ambiente sem o achado (leaks found: 1)"
	exit 1
fi
echo "hooks-negative: GITLEAKS_CONFIG no ambiente reprovado pelo hook (env -u ativo)"

# (v) achado 8: commit de .gitattributes com -diff + segredo. Com -diff o gitleaks não vê o segredo,
# então o único motivo de reprovar é o gate gitleaks-config. Exige a mensagem de atributo, não a do gitleaks.
git rm -q --cached segredo.txt
rm -f segredo.txt
printf '%s\n' '*.txt -diff' > .gitattributes
git add .gitattributes
printf 'aws_access_key_id = "%s%s%s"\n' "$p1" "$p2" "$p3" > segredo.txt
git add segredo.txt
if out=$(git commit -q -m attr 2>&1); then
	echo "hooks-negative: FALHA, commit com .gitattributes -diff e segredo passou pelo hook"
	exit 1
fi
if ! echo "$out" | grep -q 'gitleaks-config: FALHA, atributo de diff'; then
	echo "$out"
	echo "hooks-negative: FALHA, reprovou o caso -diff sem o gate de atributo"
	exit 1
fi
echo "hooks-negative: .gitattributes com -diff reprovado pelo hook (gate de atributo)"
echo "hooks-negative: ok (controle passou; gofmt, segredo, gitleaks:allow, GITLEAKS_CONFIG e .gitattributes -diff reprovados)"

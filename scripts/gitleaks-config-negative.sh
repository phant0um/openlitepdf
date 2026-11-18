#!/bin/sh
# Negativo plantado do gate gitleaks-config. Controle primeiro: diretório vazio passa. Depois,
# cada arquivo de bypass plantado tem de reprovar pela mensagem do próprio gate. Sem o controle,
# um gate que reprova tudo pareceria provar alguma coisa.
# Achado 8: cada atributo de diff plantado tem de reprovar pela mensagem de ATRIBUTO (não a de
# bypass), e os controles de comentário e de atributo sem efeito no diff têm de passar. Cada caso
# usa um diretório próprio, para um não contaminar o outro.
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

# Reprova um diretório pela mensagem de atributo. $1 = descrição do caso, $2 = diretório.
reprova_attr() {
	if out=$(sh "$root/scripts/gitleaks-config.sh" "$2" 2>&1); then
		echo "$out"
		echo "gitleaks-config-negative: FALHA, gate passou com $1"
		exit 1
	fi
	if ! echo "$out" | grep -q 'gitleaks-config: FALHA, atributo de diff'; then
		echo "$out"
		echo "gitleaks-config-negative: FALHA, reprovou $1 mas não pelo atributo de diff"
		exit 1
	fi
	echo "gitleaks-config-negative: $1 reprovado (ok)"
}

mkdir "$tmp/raiz"
printf '%s\n' '*.txt -diff' > "$tmp/raiz/.gitattributes"
reprova_attr ".gitattributes com -diff na raiz" "$tmp/raiz"

mkdir "$tmp/binario"
printf '%s\n' '*.txt binary' > "$tmp/binario/.gitattributes"
reprova_attr ".gitattributes com binary" "$tmp/binario"

mkdir -p "$tmp/sub/dir"
printf '%s\n' '*.txt -text' > "$tmp/sub/dir/.gitattributes"
reprova_attr ".gitattributes com -text em subdiretório" "$tmp/sub"

mkdir "$tmp/caps"
printf '%s\n' '*.txt diff=x' > "$tmp/caps/.GitAttributes"
reprova_attr ".GitAttributes (grafia trocada) com diff=" "$tmp/caps"

mkdir "$tmp/crlf"
printf '*.txt -diff\r\n' > "$tmp/crlf/.gitattributes"
reprova_attr ".gitattributes com -diff e CRLF" "$tmp/crlf"

mkdir -p "$tmp/info/.git/info"
printf '%s\n' '* -diff' > "$tmp/info/.git/info/attributes"
reprova_attr ".git/info/attributes com -diff" "$tmp/info"

# Controle dos atributos: comentário e atributo que não muda o diff (eol, text) têm de PASSAR.
# Se reprovarem, o gate reprova qualquer .gitattributes e a regra de atributo deixa de ser precisa.
mkdir "$tmp/ok"
printf '%s\n' '# *.txt -diff so comentario' '*.go text eol=lf' > "$tmp/ok/.gitattributes"
if ! out=$(sh "$root/scripts/gitleaks-config.sh" "$tmp/ok" 2>&1); then
	echo "$out"
	echo "gitleaks-config-negative: FALHA, .gitattributes só com comentário e eol foi reprovado"
	exit 1
fi
echo "gitleaks-config-negative: .gitattributes com comentário e eol passou (controle)"

echo "gitleaks-config-negative: ok (controles passaram; .gitleaksignore, .gitleaks.toml e atributos de diff reprovados)"

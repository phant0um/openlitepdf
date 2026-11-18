#!/bin/sh
# Gate de bypass do gitleaks: o repo não pode ter .gitleaksignore nem .gitleaks.toml.
# Cada um é uma saída de emergência que o gitleaks respeita: o .gitleaksignore lista
# fingerprints que somem do relatório, e o .gitleaks.toml pode afrouxar regra ou allowlist.
# Um deles no repo deixa o segredo "passar" sem que nenhum gate reprove. Por isso o gate
# acusa a presença, e não o conteúdo: qualquer arquivo desses já é o problema.
# Sem argumento, confere a raiz do repo. Com argumento, confere o diretório dado (o negativo
# usa isso num diretório temporário, sem tocar a árvore real).
#
# Atributos de diff (achado 8): com `*.txt -diff` (ou binary, -text) o git mostra o arquivo como
# binário, e o gitleaks lê `git log -p` e `git diff --staged`: o segredo some sem erro nenhum.
# Por isso o gate também reprova .gitattributes (qualquer grafia, em qualquer diretório) e
# .git/info/attributes que mudem o diff. Atributo sem efeito no diff (eol, text) e comentário passam.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
dir="${1:-$root}"

# -prune no .git: o histórico não tem arquivo de trabalho, e varrer .git atrasa o gate.
achados=$(find "$dir" -name .git -prune -o \( -iname .gitleaksignore -o -iname .gitleaks.toml \) -print)
if [ -n "$achados" ]; then
	echo "$achados"
	echo "gitleaks-config: FALHA, config de bypass do gitleaks no repo (remova o arquivo acima)"
	exit 1
fi

# Atributos que mudam o diff: -diff e !diff tiram o diff; binary é o macro de -diff -merge -text;
# -text e !text tiram o texto; diff=<driver> troca o diff por um driver, que pode esconder o conteúdo.
attr_diff='^(-diff|!diff|diff=.*|binary|-text|!text)$'

# Confere só os atributos, não o padrão (primeira coluna). tr tira o CR do CRLF, senão o
# `-diff\r` não casaria com o `$` da regex. Comentário sai antes, então `# *.txt -diff` passa.
tem_attr_diff() {
	tr -d '\r' < "$1" | grep -v '^[[:space:]]*#' | awk '{ for (i = 2; i <= NF; i++) print $i }' | grep -i -E -q "$attr_diff"
}

# -iname: pega .GitAttributes também. find -prune mantém o .git fora, e o info/attributes é
# olhado à parte, porque o prune o exclui da busca.
attr_achados=$(
	find "$dir" -name .git -prune -o -iname .gitattributes -print | while IFS= read -r a; do
		if tem_attr_diff "$a"; then echo "$a"; fi
	done
	if [ -f "$dir/.git/info/attributes" ] && tem_attr_diff "$dir/.git/info/attributes"; then
		echo "$dir/.git/info/attributes"
	fi
)
if [ -n "$attr_achados" ]; then
	echo "$attr_achados"
	echo "gitleaks-config: FALHA, atributo de diff em .gitattributes ou info/attributes (o gitleaks não vê o conteúdo; remova a linha acima)"
	exit 1
fi

echo "gitleaks-config: ok (sem .gitleaksignore, .gitleaks.toml nem atributo de diff em $dir)"

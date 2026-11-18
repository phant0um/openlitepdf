#!/bin/sh
# Gate de allowlist de scripts/gitleaks-args. O arquivo é a fonte única dos args do gitleaks
# (make, hook e negativos leem dele). Sem esta checagem, uma flag acrescentada ali afrouxa os
# quatro ao mesmo tempo: `--config x.toml` troca a regra, `--log-opts=--since=...` reduz o
# histórico varrido, `--baseline-path` esconde achado. Um arquivo vazio também passava.
# Por isso o gate exige o conjunto exato: cada flag obrigatória presente, nenhuma a mais,
# nenhuma repetida. Qualquer outra forma (valor, posicional, flag nova) reprova.
# Sem argumento, confere scripts/gitleaks-args da raiz. Com argumento, confere o arquivo dado
# (o negativo usa isso com arquivos temporários, sem tocar o arquivo real).
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
arquivo="${1:-$root/scripts/gitleaks-args}"

if [ ! -f "$arquivo" ]; then
	echo "gitleaks-args-check: FALHA, arquivo ausente: $arquivo"
	exit 1
fi

# Flags obrigatórias e únicas permitidas. Ver o comentário do Makefile sobre cada uma.
obrigatorias="--redact --no-banner --ignore-gitleaks-allow"

# CRLF: o CR ficaria grudado no fim do token (`--redact\r`) e o gate reprovaria por "flag fora da
# lista" sem dizer que a causa é o fim de linha. Por isso o CR é reprovado à parte, com o motivo.
cr=$(printf '\r')
if grep -q "$cr" "$arquivo"; then
	echo "gitleaks-args-check: FALHA, CRLF (carriage return) em $arquivo: use só LF"
	exit 1
fi

# set -f: os tokens vêm de `cat` sem aspas. Sem ele, um `*` no arquivo expandiria em nomes de
# arquivo do diretório atual e o gate leria a lista errada sem avisar.
set -f
tokens=$(cat "$arquivo")

# Passo 1: nenhum token fora da lista. Um `--config x.toml` é dois tokens; ambos são olhados,
# então o valor solto também reprova (é o que o gitleaks leria como posicional).
for t in $tokens; do
	case " $obrigatorias " in
	*" $t "*) ;;
	*)
		echo "gitleaks-args-check: FALHA, flag fora da lista em $arquivo: $t"
		exit 1
		;;
	esac
done

# Passo 2: cada obrigatória aparece exatamente uma vez. Repetição reprova mesmo sendo da lista,
# porque duplicata esconde edição: quem lê o arquivo não vê que o conjunto mudou.
for f in $obrigatorias; do
	n=0
	for t in $tokens; do
		if [ "$t" = "$f" ]; then
			n=$((n + 1))
		fi
	done
	if [ "$n" -eq 0 ]; then
		echo "gitleaks-args-check: FALHA, falta a flag obrigatória $f em $arquivo"
		exit 1
	fi
	if [ "$n" -gt 1 ]; then
		echo "gitleaks-args-check: FALHA, flag $f repetida $n vezes em $arquivo"
		exit 1
	fi
done

echo "gitleaks-args-check: ok (conjunto exato: $obrigatorias)"

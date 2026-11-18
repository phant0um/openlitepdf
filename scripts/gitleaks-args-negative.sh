#!/bin/sh
# Negativo plantado do gate scripts/gitleaks-args-check.sh. Um gate que aceita tudo também
# "passa", então cada arquivo ruim tem de reprovar pelo MOTIVO certo: a mensagem exata da
# checagem que o pegaria. Reprovar por outro motivo (arquivo ausente, erro de sintaxe no
# script) não prova nada, e por isso a mensagem é comparada, não só o código de saída.
# O controle positivo vem primeiro: o arquivo real tem de passar, senão o gate reprova tudo.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

check="$root/scripts/gitleaks-args-check.sh"

# Controle positivo: o arquivo real do repo tem de passar.
if ! out=$(sh "$check" "$root/scripts/gitleaks-args" 2>&1); then
	echo "$out"
	echo "gitleaks-args-negative: FALHA, o arquivo real foi reprovado pelo gate"
	exit 1
fi

# Arquivo vazio: sem flags, o gitleaks roda sem --redact e sem a allowlist de bypass. Tem de
# reprovar pela falta da primeira obrigatória.
: > "$tmp/vazio"
if out=$(sh "$check" "$tmp/vazio" 2>&1); then
	echo "$out"
	echo "gitleaks-args-negative: FALHA, arquivo vazio passou"
	exit 1
fi
if ! echo "$out" | grep -q 'falta a flag obrigatória --redact'; then
	echo "$out"
	echo "gitleaks-args-negative: FALHA, arquivo vazio reprovou sem o motivo (falta --redact)"
	exit 1
fi
echo "gitleaks-args-negative: arquivo vazio reprovado (falta --redact)"

# Flag extra com valor separado: `--config x.toml` trocaria a regra do gitleaks. Tem de reprovar
# pelo token --config, que é o primeiro fora da lista.
printf '%s\n' "--redact --no-banner --ignore-gitleaks-allow --config x.toml" > "$tmp/config"
if out=$(sh "$check" "$tmp/config" 2>&1); then
	echo "$out"
	echo "gitleaks-args-negative: FALHA, flag --config passou"
	exit 1
fi
if ! echo "$out" | grep -q 'flag fora da lista em .*: --config$'; then
	echo "$out"
	echo "gitleaks-args-negative: FALHA, --config reprovou sem o motivo (flag fora da lista)"
	exit 1
fi
echo "gitleaks-args-negative: --config x.toml reprovado (flag fora da lista)"

# Flag com valor colado: --log-opts=--since reduz o histórico varrido, e o achado antigo some.
# Tem de reprovar com o token inteiro na mensagem, não só o nome da flag.
printf '%s\n' "--redact --no-banner --ignore-gitleaks-allow --log-opts=--since=2026-01-01" > "$tmp/logopts"
if out=$(sh "$check" "$tmp/logopts" 2>&1); then
	echo "$out"
	echo "gitleaks-args-negative: FALHA, --log-opts passou"
	exit 1
fi
if ! echo "$out" | grep -q 'flag fora da lista em .*: --log-opts=--since=2026-01-01$'; then
	echo "$out"
	echo "gitleaks-args-negative: FALHA, --log-opts reprovou sem o motivo (flag fora da lista)"
	exit 1
fi
echo "gitleaks-args-negative: --log-opts=--since reprovado (flag fora da lista)"

# Obrigatória removida: sem --redact o segredo vai para o terminal e o log. Tem de reprovar
# pela falta de --redact, com as outras duas presentes (isola a causa).
printf '%s\n' "--no-banner --ignore-gitleaks-allow" > "$tmp/semredact"
if out=$(sh "$check" "$tmp/semredact" 2>&1); then
	echo "$out"
	echo "gitleaks-args-negative: FALHA, arquivo sem --redact passou"
	exit 1
fi
if ! echo "$out" | grep -q 'falta a flag obrigatória --redact'; then
	echo "$out"
	echo "gitleaks-args-negative: FALHA, sem --redact reprovou sem o motivo certo"
	exit 1
fi
echo "gitleaks-args-negative: sem --redact reprovado (falta a flag obrigatória --redact)"

# Cada caso abaixo exige a mensagem EXATA da checagem que o pegaria. $1 = arquivo, $2 = regex da
# mensagem, $3 = descrição. Reprovar por outro motivo (ex.: erro de sintaxe no script) não conta.
exige() {
	if out=$(sh "$check" "$1" 2>&1); then
		echo "$out"
		echo "gitleaks-args-negative: FALHA, $3 passou"
		exit 1
	fi
	if ! echo "$out" | grep -q "$2"; then
		echo "$out"
		echo "gitleaks-args-negative: FALHA, $3 reprovou sem o motivo certo"
		exit 1
	fi
	echo "gitleaks-args-negative: $3 reprovado (ok)"
}

# --redact=0: valor colado numa obrigatória. Não é --redact; o token inteiro tem de sair na mensagem.
printf '%s\n' "--redact=0 --no-banner --ignore-gitleaks-allow" > "$tmp/redact0"
exige "$tmp/redact0" 'flag fora da lista em .*: --redact=0$' "--redact=0"

# Flag duplicada: está na lista, mas repetida esconde que o conjunto mudou.
printf '%s\n' "--redact --redact --no-banner --ignore-gitleaks-allow" > "$tmp/dup"
exige "$tmp/dup" 'flag --redact repetida 2 vezes' "--redact duplicado"

# CRLF: a checagem do fim de linha tem de sair antes do parse de tokens.
printf '%s\r\n' "--redact --no-banner --ignore-gitleaks-allow" > "$tmp/crlf"
exige "$tmp/crlf" 'FALHA, CRLF (carriage return)' "linha com CRLF"

# Flag entre aspas: as aspas fazem parte do token, então "--redact" não é --redact.
printf '%s\n' '"--redact" --no-banner --ignore-gitleaks-allow' > "$tmp/aspas"
exige "$tmp/aspas" 'flag fora da lista em .*: "--redact"$' '"--redact" entre aspas'

echo "gitleaks-args-negative: ok (controle passou; vazio, --config, --log-opts, falta de --redact, --redact=0, duplicado, CRLF e aspas reprovados)"

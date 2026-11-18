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

echo "gitleaks-args-negative: ok (controle passou; vazio, --config, --log-opts e falta de --redact reprovados)"

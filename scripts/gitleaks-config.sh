#!/bin/sh
# Gate de bypass do gitleaks: o repo não pode ter .gitleaksignore nem .gitleaks.toml.
# Cada um é uma saída de emergência que o gitleaks respeita: o .gitleaksignore lista
# fingerprints que somem do relatório, e o .gitleaks.toml pode afrouxar regra ou allowlist.
# Um deles no repo deixa o segredo "passar" sem que nenhum gate reprove. Por isso o gate
# acusa a presença, e não o conteúdo: qualquer arquivo desses já é o problema.
# Sem argumento, confere a raiz do repo. Com argumento, confere o diretório dado (o negativo
# usa isso num diretório temporário, sem tocar a árvore real).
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
echo "gitleaks-config: ok (sem .gitleaksignore nem .gitleaks.toml em $dir)"

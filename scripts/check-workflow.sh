#!/bin/sh
# Checagem própria dos workflows do CI. O actionlint valida sintaxe; não obriga pin por SHA
# nem permissões mínimas. Essas duas regras são política do projeto, por isso moram aqui.
# POSIX sh e awk puro: sem python e sem dependência nova.
set -eu

# Sem argumento, confere todo workflow do repo. Com argumento, confere só o arquivo dado
# (o workflow-negative usa isso para checar uma cópia mutada sem tocar o ci.yml real).
if [ "$#" -eq 0 ]; then
	set -- .github/workflows/*.yml
fi

status=0

for f in "$@"; do
	# Regra 1: todo `uses:` fixado em SHA de 40 hex e com comentário da versão.
	# Tag pode ser movida por quem publica; SHA não muda sem alterar o próprio commit.
	# O comentário "# vX" existe para o humano ler a versão sem consultar o SHA.
	# awk em vez de regex com {40}: o awk do macOS não é garantido com intervalo.
	if ! awk '
		/^[[:space:]]*(-[[:space:]]+)?uses:/ {
			ref = $0
			sub(/.*uses:[[:space:]]*/, "", ref)
			comment = ref
			sub(/^[^#]*#/, "", comment)
			sub(/[[:space:]]*#.*/, "", ref)
			n = split(ref, parts, "@")
			sha = (n == 2) ? parts[2] : ""
			if (length(sha) != 40 || sha !~ /^[0-9a-f]+$/) {
				print FILENAME ":" NR ": uses não fixado em SHA de 40 hex: " ref
				bad = 1
			} else if (comment !~ /^[[:space:]]*v[0-9]/) {
				print FILENAME ":" NR ": uses sem comentário da versão (# vX)"
				bad = 1
			}
		}
		END { exit bad }
	' "$f"; then
		status=1
	fi

	# Regra 2: bloco `permissions:` no topo (coluna zero). Sem ele o GITHUB_TOKEN herda
	# permissão de escrita do repo, e a regra do mínimo vira opção esquecida.
	if ! grep -q '^permissions:' "$f"; then
		echo "$f: sem bloco permissions: no topo (coluna zero)"
		status=1
	fi
done

if [ "$status" -ne 0 ]; then
	echo "check-workflow: FALHA"
	exit 1
fi
echo "check-workflow: ok ($# arquivo(s))"

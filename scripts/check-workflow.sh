#!/bin/sh
# Checagem própria dos workflows do CI. O actionlint valida sintaxe; não obriga pin por SHA
# nem permissões mínimas. Essas regras são política do projeto, por isso moram aqui.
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

	# Regras 2 a 6: permissões e gatilhos, numa passada. Cada regra tem a própria mensagem,
	# porque o negativo exige a mensagem da regra violada, e não só um "FALHA" genérico.
	# A allowlist é o motivo da forma: lista de permissões proibidas cresce sem fim; lista de
	# permitidas (só contents: read) fecha a porta para qualquer permissão nova.
	# Comentário sai antes de casar (cópia em `l`), para uma menção no comentário não reprovar.
	if ! awk -v F="$f" '
		function ind(s) { match(s, /^[[:space:]]*/); return RLENGTH }
		function vazia(s) { return s ~ /^[[:space:]]*(#.*)?$/ }
		BEGIN { seen = 0; emblk = 0; st = 0; pind = 0; ck = 0; pc = 0; bad = 0 }
		{
			l = $0
			sub(/#.*/, "", l)
		}
		# Regra 3: nenhum write em nível algum. Vem ANTES da regra 2, que faz `next` na linha
		# `permissions:` e esconderia `permissions: write-all` deste teste.
		l ~ /:[[:space:]]*write(-all)?[[:space:]]*$/ {
			print F ":" NR ": write em permissions (só contents: read é permitido)"
			bad = 1
		}
		# Regra 2: bloco permissions no topo (coluna zero), só com contents: read.
		/^permissions:/ {
			seen++
			emblk = 1
			if (l !~ /^permissions:[[:space:]]*$/) {
				print F ":" NR ": permissions de topo fora da allowlist (use bloco com só contents: read)"
				bad = 1
			}
			next
		}
		emblk && /^[^[:space:]#]/ { emblk = 0 }
		emblk && !vazia($0) {
			if ($0 !~ /^  contents: read[[:space:]]*(#.*)?$/) {
				print F ":" NR ": permissions de topo fora da allowlist (só contents: read)"
				bad = 1
			}
		}
		# Regra 4: permissions de job só com contents: read, e nada mais no bloco.
		# st: 0 fora de bloco, 1 logo após a chave, 2 já aceitou contents: read.
		/^[[:space:]]+permissions:/ {
			pind = ind($0)
			st = 1
			if (l !~ /^[[:space:]]+permissions:[[:space:]]*$/) {
				print F ":" NR ": permissions de job fora da allowlist (job só pode contents: read)"
				bad = 1
				st = 0
			}
			next
		}
		st > 0 && vazia($0) { next }
		st > 0 && ind($0) > pind {
			if (st == 1 && $0 ~ /^[[:space:]]+contents: read[[:space:]]*(#.*)?$/) {
				st = 2
			} else {
				print F ":" NR ": permissions de job fora da allowlist (job só pode contents: read)"
				bad = 1
			}
			next
		}
		st > 0 { st = 0 }
		# Regra 5: gatilhos que dão ao PR de fora acesso com segredo ou token de escrita.
		l ~ /(pull_request_target|workflow_run)/ {
			print F ":" NR ": gatilho proibido (pull_request_target/workflow_run)"
			bad = 1
		}
		# Regra 6: checkout sem persist-credentials: false grava o token no .git do runner.
		# Um passo novo começa com "- " na mesma indentação: fecha o passo anterior antes.
		/^[[:space:]]*- / {
			if (ck && !pc) {
				print F ":" ckline ": actions/checkout sem persist-credentials: false"
				bad = 1
			}
			ck = 0
			pc = 0
		}
		l ~ /uses:[[:space:]]*actions\/checkout@/ { ck = 1; ckline = NR }
		l ~ /persist-credentials:[[:space:]]*false[[:space:]]*$/ { pc = 1 }
		END {
			if (ck && !pc) {
				print F ":" ckline ": actions/checkout sem persist-credentials: false"
				bad = 1
			}
			if (seen == 0) {
				print F ": sem bloco permissions: no topo (coluna zero)"
				bad = 1
			}
			exit bad
		}
	' "$f"; then
		status=1
	fi
done

if [ "$status" -ne 0 ]; then
	echo "check-workflow: FALHA"
	exit 1
fi
echo "check-workflow: ok ($# arquivo(s))"

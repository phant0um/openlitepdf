#!/bin/sh
# Gera e confere o NOTICE do binário. Uso:
#   sh scripts/notice.sh gerar <saida>             escreve o NOTICE
#   sh scripts/notice.sh check <NOTICE commitado>  regenera em temp e confere
# Relatório de entrada: se NOTICE_REPORT estiver definido, usa esse arquivo no lugar do
# go-licenses. Existe para o negativo injetar uma dependência falsa e provar que o gate reprova.
# POSIX sh. Sem data no texto: o NOTICE tem de ser idêntico em toda geração.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

modo=${1:-}
alvo=${2:-}
if [ -z "$modo" ] || [ -z "$alvo" ]; then
	echo "uso: notice.sh gerar|check <arquivo>" >&2
	exit 2
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Relatório do go-licenses sobre os pacotes do binário. --ignore openlitepdf: o próprio módulo
# é nosso e já tem cabeçalho próprio; sem o ignore, o go-licenses consulta a rede por ele,
# e o resultado mudaria conforme a máquina (determinismo quebrado).
# A ferramenta vem do módulo tools/go-licenses (modfile próprio, motivo no Makefile).
if [ -n "${NOTICE_REPORT:-}" ]; then
	cp "$NOTICE_REPORT" "$tmp/report.csv"
else
	go tool -modfile=tools/go-licenses/go.mod go-licenses report ./... --ignore openlitepdf > "$tmp/report.csv"
fi
# Ordem estável: LC_ALL=C é ordem de bytes, não depende do locale da máquina.
LC_ALL=C sort -o "$tmp/report.csv" "$tmp/report.csv"

gerar() {
	out=$1
	{
		cat <<'EOF'
OpenLitePDF
Copyright 2026 Michel Csasznik
Licensed under the Apache License, Version 2.0

Este arquivo lista as atribuições de terceiros do binário. A seção gerada abaixo sai do
go-licenses; as seções estáticas vêm de third_party/notices/ e ficam fixas na versão
declarada nelas.

==== Dependências do binário (go-licenses report ./...) ====
EOF
		if [ -s "$tmp/report.csv" ]; then
			echo "pacote,url,licença"
			cat "$tmp/report.csv"
		else
			echo "(nenhuma dependência de terceiro no binário nesta versão)"
		fi
		echo
		echo "==== pdfium.wasm embutido no go-pdfium v1.21.4 ===="
		cat third_party/notices/pdfium-wasm.txt
		echo
		echo "==== wazero v1.12.0 ===="
		cat third_party/notices/wazero-NOTICE.txt
	} > "$out"
}

case "$modo" in
gerar)
	gerar "$alvo"
	echo "notice: gerado em $alvo"
	;;
check)
	regen="$tmp/NOTICE"
	gerar "$regen"
	status=0

	# Conferência 1: o NOTICE commitado é exatamente o que o gerador produz hoje.
	if ! diff -u "$alvo" "$regen" > "$tmp/diff.txt"; then
		cat "$tmp/diff.txt"
		echo "notice-check: FALHA, NOTICE commitado diverge da geração"
		status=1
	fi

	# Conferência 2: todo pacote listado pelo go-licenses aparece no NOTICE commitado.
	# Pega dependência que entrou no binário sem atribuição, mesmo que a diff seja ignorada.
	# Campo 1 do CSV é o caminho do pacote; o nome procurado é esse caminho exato.
	while IFS=, read -r pkg _rest; do
		[ -n "$pkg" ] || continue
		if ! grep -qF "$pkg" "$alvo"; then
			echo "notice-check: FALHA, módulo sem atribuição no NOTICE: $pkg"
			status=1
		fi
	done < "$tmp/report.csv"

	if [ "$status" -ne 0 ]; then
		exit 1
	fi
	echo "notice-check: ok (NOTICE idêntico à geração; todo módulo do relatório tem atribuição)"
	;;
*)
	echo "modo desconhecido: $modo" >&2
	exit 2
	;;
esac

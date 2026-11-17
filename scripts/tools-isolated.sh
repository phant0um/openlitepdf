#!/bin/sh
# Gate de isolamento de ferramentas: o go.mod principal não pode ter diretiva `tool`.
# A diretiva `tool` põe a ferramenta no grafo MVS do produto, e as deps dela (versões que
# o produto ainda nem usa) viram requisitos do binário. Ferramenta vai em tools/<nome>/go.mod.
# Sem argumento, confere o go.mod da raiz. Com argumento, confere o arquivo dado (o negativo
# usa isso para checar uma cópia mutada sem tocar o go.mod real).
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
mod="${1:-$root/go.mod}"

# Casa `tool path` numa linha e o bloco `tool (`. Espaço ou parêntese depois da palavra, para
# não reprovar um pacote cujo nome começa com "tool" (ex.: `toolchain`).
if grep -En '^[[:space:]]*tool([[:space:]]|\()' "$mod"; then
	echo "tools-isolated: FALHA, $mod tem diretiva tool (mova a ferramenta para tools/<nome>/go.mod)"
	exit 1
fi
echo "tools-isolated: ok (sem diretiva tool em $mod)"

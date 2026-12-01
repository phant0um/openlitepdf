#!/bin/sh
# Gate do bundle do app (AC8.6). Recebe o caminho do .app e confere o que o macOS confere ao
# abrir: assinatura, plist, executável e o tipo PDF declarado.
# WHY recebe o caminho: o app-negative roda este mesmo gate sobre uma cópia adulterada. Se o
# gate lesse um caminho fixo, o negativo testaria a árvore boa e não a cópia que ele mexeu.
set -eu

app="${1:?uso: app-check.sh <caminho do .app>}"
plist="$app/Contents/Info.plist"
exe_dir="$app/Contents/MacOS"

falha() {
	echo "app-check: FALHA, $1"
	exit 1
}

[ -d "$app" ] || falha "bundle ausente: $app"
[ -f "$plist" ] || falha "Info.plist ausente em $plist"

# WHY plutil antes de ler chaves: um plist quebrado faz o plutil -extract falhar com mensagem
# pouco clara; lint primeiro dá o motivo certo.
plutil -lint "$plist" >/dev/null || falha "plutil -lint reprovou $plist"

# WHY --strict: sem ele o codesign aceita assinatura incompleta, que o Gatekeeper recusa.
out=$(codesign --verify --strict "$app" 2>&1) || falha "codesign --verify reprovou $app: $out"

exe=$(plutil -extract CFBundleExecutable raw -o - "$plist" 2>/dev/null || true)
[ -n "$exe" ] || falha "CFBundleExecutable ausente no plist"
[ -x "$exe_dir/$exe" ] || falha "executável $exe_dir/$exe ausente ou sem bit de execução"

# WHY índice 0 e não varredura: o plist do projeto declara um único tipo de documento. Se um
# dia declarar mais, este gate precisa ser reescrito, e isso é melhor do que aceitar em silêncio.
tipo=$(plutil -extract CFBundleDocumentTypes.0.LSItemContentTypes.0 raw -o - "$plist" 2>/dev/null || true)
[ "$tipo" = "com.adobe.pdf" ] || falha "CFBundleDocumentTypes sem com.adobe.pdf (achou: '$tipo')"

echo "app-check: ok ($app, executável $exe, tipo $tipo)"

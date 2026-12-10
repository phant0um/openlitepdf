# ADR 0006 — Confinamento do worker em produção

- **Status:** Aceito
- **Data:** 2026-11-17
- **Decisor:** Michel

## Contexto

App Sandbox exige `.app` com entitlements. O worker do pdfcpu lê PDF hostil. Na v0.1 o `.app` é ad-hoc (sem notarização). O perfil SBPL do A13 era só gate de teste e não negava rede.

## Decisão

- O worker roda sob `/usr/bin/sandbox-exec` em produção e em teste.
- Perfil embutido no binário: allowlist de `file-read-data` do A13 com `(with send-signal SIGKILL)`, mais `(deny network*)`, `(deny file-write*)` sem exceção de caminho, `(deny process-exec*)` e `(deny process-fork)` (Emenda 1). O worker escreve só em fd herdado [verificar na T032 se escrita por fd herdado passa pelo SBPL].
- Se `sandbox-exec` não existir, `annotate` recusa com exit 3 (dependência ausente) e nada é gravado. `doctor` mostra.

## Alternativas

- (a) App Sandbox agora: exige entitlements e assinatura. Adiado para quando houver distribuição.
- (b) Sem confinamento, risco aceito: rejeitada pelo humano.

## Consequências

- (+) Parser hostil sem rede e sem leitura fora da allowlist.
- (−) `sandbox-exec` é deprecated pela Apple. Pode sumir numa versão futura do macOS. Por isso exit 3 e `doctor`.
- (+) Exit 3 deixa de ser reservado sem uso (atualiza ADR 0002 por referência, não editar ADR 0002).

## Critério de revisão

- macOS sem `sandbox-exec`, ou distribuição pública (migrar para App Sandbox).

## Emenda 1 (2026-11-17, aprovada por Michel)

- O perfil nega `file-write*` sem exceção de caminho: o worker escreve só em fd herdado. [verificar na T032: escrita em fd herdado passa pelo SBPL]. Se algum caminho precisar entrar no perfil, usar `sandbox-exec -D chave=valor` com `(param "chave")`; nunca concatenar caminho no texto do perfil. Negativo plantado: diretório com `"` e `)` no nome.
- O perfil acrescenta `(deny process-exec*)` e `(deny process-fork)`. Negativo plantado: gancho de teste (só sob `integration`) tenta executar `/usr/bin/true` e é negado. [hyp] o runtime Go do worker não precisa de fork/exec; confirmar na T032.
- Risco residual aceito: a allowlist de leitura inclui `/private/var/folders` inteiro (temp e cache de outros apps do mesmo usuário), exigido pelo runtime.
- Exit 3 (dependência ausente) passa a ter caso na v0.1: `sandbox-exec` ausente.

## Emenda 2 (2026-12-09, aprovada por Michel)

- Contexto: a libsystem lê `/Library/Preferences/Logging/com.apple.diagnosticd.filter.plist` na partida do processo quando o arquivo existe. O diagnosticd cria o arquivo quando alguém liga um filtro de log (Console, `log stream`). Com ele presente, a allowlist de leitura do A13 matava o worker com SIGKILL e todo save falhava.
- Decisão, camada 1: o ambiente do worker leva `OS_ACTIVITY_MODE=disable` fixo, nunca herdado. Medido: o binário real sob o perfil sem exceção para o plist sai normalmente com a variável e morre sem ela. O log não serve ao worker, porque `mach-lookup com.apple.logd` já é negado.
- Decisão, camada 2: a allowlist ganha `(literal "/Library/Preferences/Logging/com.apple.diagnosticd.filter.plist")`. WHY as duas: a variável é comportamento não documentado da Apple; se mudar, o literal mantém o save funcionando.
- Risco residual aceito: um worker comprometido pode ler esse arquivo (root:wheel, 644, world-readable; conteúdo é nome de subsistema e máscara de log). O único canal de saída é o PDF no fd herdado e o detalhe de erro de 200 runas.
- Negativos: `TestSandbox_LeituraVizinhaDoPlistDeLog` (literal, não subpath) e `TestWorkerEnv_DesligaLogDoSistema`. Sem as duas camadas, `TestSupervisor_Feliz` reprova numa máquina onde o plist existe. Em máquina sem o plist esse positivo não reproduz.

## Emenda 3 (2026-12-09, proposta, aguarda aprovação de Michel)

- Contexto: em 2026-12-09 à tarde todo save passou a morrer com SIGKILL (crash report com `termination: SANDBOX`), no app e no CLI. Não era código: o build de `a58cc47`, que salvava de manhã, também morria. O filtro de log (`com.apple.diagnosticd.filter.plist`) mudou no mesmo dia; o gatilho exato no macOS não foi isolado [hyp].
- Medido com o perfil sem SIGKILL, em que o kernel registra cada negação: a partida do processo lê a pasta do executável e, dentro de um `.app`, a pasta `.app`, `Contents` e `Contents/Info.plist` (descoberta do bundle principal). `/etc/passwd` e a pasta atual também aparecem negados, mas o worker salva sem eles (medido no CLI e no app), então ficam fora.
- Por que os testes não pegaram: `buildBinario` põe o binário em `t.TempDir()`, sob `/private/var/folders`, que a allowlist libera inteira.
- Decisão: bloco `bundleSBPL`, somado ao perfil só em `sandbox.Command`, com `(allow file-read-data (literal (param ...)))` para `EXEDIR`, `APPDIR`, `CONTENTS` e `INFOPLIST`. Fora de um `.app` os quatro apontam para a pasta do executável. Os caminhos entram por `-D`, como manda a Emenda 1. O bloco fica à parte porque um `(param)` sem `-D` faz o `sandbox-exec` recusar o perfil, e a sonda de sinal roda `Profile()` só com `-D SELF`.
- Risco residual aceito: um worker comprometido pode listar os nomes da pasta do executável e do `.app` (literal de diretório, não o conteúdo dos arquivos) e ler o `Info.plist` do próprio app. Canal de saída igual ao da Emenda 2.
- Negativos: `TestSandbox_BinarioForaDaPastaTemporaria` (binário solto e em `.app` sob `/private/tmp`) reprova sem o bloco; `TestSandbox_VizinhoDoExecutavelContinuaNegado` reprova se o literal virar subpath; `TestParamsDeBundle` reprova sem o ramo `.app`. Em máquina sem esse estado do macOS o positivo não reproduz.

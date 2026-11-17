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

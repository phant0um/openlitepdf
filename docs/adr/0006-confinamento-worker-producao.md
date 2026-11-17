# ADR 0006 — Confinamento do worker em produção

- **Status:** Aceito
- **Data:** 2026-11-17
- **Decisor:** Michel

## Contexto

App Sandbox exige `.app` com entitlements. O worker do pdfcpu lê PDF hostil. Na v0.1 o `.app` é ad-hoc (sem notarização). O perfil SBPL do A13 era só gate de teste e não negava rede.

## Decisão

- O worker roda sob `/usr/bin/sandbox-exec` em produção e em teste.
- Perfil embutido no binário: allowlist de `file-read-data` do A13 com `(with send-signal SIGKILL)`, mais `(deny network*)` e `(deny file-write*)` fora do temporário [verificar na T032 se escrita por fd herdado passa pelo SBPL].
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

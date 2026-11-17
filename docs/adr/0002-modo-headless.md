# ADR 0002 — Modo headless de verificação

- **Status:** Proposto — aguarda aprovação humana
- **Data:** 2026-11-16
- **Decisor:** Nexus (proposta); aprovação humana pendente

## Contexto

Os critérios de aceitação precisam ser verificáveis por comando. A UI não é.
Teste de UI automatizado é frágil e caro.

## Decisão

O binário tem modo headless: `openlitepdf doctor | info | render | search | annotate`.
Ele usa o mesmo núcleo da UI. A UI é camada fina sobre esse núcleo.

Regras obrigatórias:

- `render` escreve PNG só em stdout.
- Nenhum subcomando grava fora do escopo de constitution §1.
- O subcomando interno do worker não é exposto. Chamado direto, sai com exit 2.
  Só aceita handshake por pipe herdado do processo pai.
- Saída sem `--json` remove caracteres de controle C0/C1.
- Caminho que começa com `-` exige `--`.
- Exit 3 reservado. Nenhum caso na v0.1, porque o WASM é embutido.

## Alternativas

- **Só teste de UI automatizado.** Rejeitada: frágil e caro.

## Emenda da constitution

Repo sem remoto nem tracker. Este ADR substitui a issue de emenda exigida pela constitution. Aprovação humana: PENDENTE (nome, data). F3 não inicia sem ela.

# ADR 0004 — Motor WASM e nova meta de RSS

- **Status:** Aceito
- **Data:** 2026-11-17
- **Decisor:** Michel

## Contexto

O ADR 0001 mandava abrir um ADR do plano B se a meta de RSS furasse.
O spike F3 (`docs/spike/f3-engine.md`) mediu o PDF real de 264 páginas:

| Motor | Pág. 1 | Todas as páginas |
|---|---|---|
| WASM (PDFium via wazero) | 209 MB | 516 MB |
| cgo multi-threaded | 165 MB | 259 MB |

Nenhuma configuração ficou abaixo de 150 MB.

## Decisão

- Manter PDFium em WASM. O ADR 0001 continua válido.
- Revisar a meta de RSS, conforme a seção Nova meta abaixo.

## Motivo

- O isolamento in-process do WASM, sem acesso a disco nem rede, é o critério de segurança do ADR 0001.
- cgo expõe o PDFium nativo ao processo e aumenta o binário em ~19 MB.

## Nova meta

- RSS menor que 250 MB ao abrir e renderizar a página 1.
- Pico menor que 600 MB rolando o documento inteiro.
- Abrir em menos de 1 s com cache de compilação quente.
- Primeira abertura a frio em menos de 1,5 s.

## Alternativa rejeitada

- cgo em subprocesso com sandbox. Mede cerca de metade da memória, mas abre a superfície nativa do PDFium.

## Achados do spike

- Uma instância WASM por Documento, sem reciclar. Reciclar aumentou o pico em 32%.
- Cache de compilação corrompido falha por checksum e não se recupera.
  O app apaga o cache e recompila.

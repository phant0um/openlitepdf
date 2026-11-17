# ADR 0005 — Idempotência de anotação

- **Status:** Aceito
- **Data:** 2026-11-17
- **Decisor:** Michel

## Contexto

O AC4.15 original confiava em `/NM`. O shield (F4) mostrou abuso: um PDF hostil pré-planta anotação oculta com `/NM olp-<chave>` ou com os mesmos campos. O save do usuário vira "já existe" e a marca some.

## Decisão

- Chave = 32 hex do sha256 da forma canônica, sempre calculada dos campos reais lidos.
- `/NM = olp-<chave>` é só rótulo. Nunca entra na decisão.
- Só anotação visível conta como duplicata: sem flags Invisible(1), Hidden(2), NoView(32); `/CA` ausente ou > 0; Rect dentro do CropBox.
- Duplicata pulada gera aviso visível: stderr no headless, aviso na UI.
- Forma canônica: `página|subtipo|geometria|texto`.
  - Página é 1-based.
  - Geometria: highlight e underline usam QuadPoints; nota usa Rect.
  - Cada coordenada é quantizada a 0,01 pt, com arredondamento half-away-from-zero e formato `%.2f`. `-0.00` vira `0.00`.
  - Pontos na ordem gravada. Quads separadas por `;`.
  - Texto em NFC.
- O app quantiza as coordenadas antes de gravar. A comparação com o lido tolera ≤ 0,01 pt.

## Alternativas

- (a) Confiar em `/NM`: rejeitada pelo abuso acima.
- (b) Chave com segredo (HMAC): rejeitada. Não reconhece duplicata vinda de outro app e não resolve marca oculta.
- (c) Sem idempotência: rejeitada. A constitution §5 exige.

## Consequências

- (+) PDF hostil não suprime marca visível.
- (−) Duplicata quase igual (≥ 0,02 pt) grava de novo.
- (−) [hyp] PDFium devolve QuadPoints em float32; a tolerância cobre, a verificar na T011/T037.

## Critério de revisão

- Falso "já existe" em uso real, ou falha dos vetores golden.

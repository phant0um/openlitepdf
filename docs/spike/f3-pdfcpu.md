# F3 spike: medições pdfcpu e go-pdfium (onda 2b)

Descartável. Os números alimentam o ADR/spec; a decisão fica fora deste arquivo.
Probe: `spike/pdfcpu/cmd/probe/main.go`. Fixtures: `spike/pdfcpu/testdata/`.

## Ambiente

- Go: go1.26.4 darwin/arm64
- pdfcpu: v0.16.4 (`spike/pdfcpu/go.mod`)
- go-pdfium: v1.21.4 (WASM via wazero v1.12.0)
- macOS: Darwin 27.2.0
- Commit base: 5e25b1d

## Tabela de vereditos

| Suposição | Comando | Resultado medido | Veredito | Impacto provável |
|---|---|---|---|---|
| A8: anotação incremental preserva o arquivo | `probe annot testdata/basic.pdf $TMP/annot3.pdf` | Prefixo `%PDF-1.7` nos dois. `%%EOF`: 1 antes, 4 depois (2132 B → 4749 B). pdfcpu lista 3 anotações (`{"0":1,"8":1,"9":1}`, chave ambígua: subtipo ou página). PDFium: `annotcount: 6: incorrect page`, contagem 0, subtipos null. | parcial | Escrita incremental funciona no pdfcpu. Leitura por PDFium não foi medida: o probe pediu página errada. Sem essa leitura, a A8 não fecha. |
| A7: worker com cap de RSS | `probe worker testdata/<f>.pdf --cap-mb 1024` e `--cap-mb 128` | bomb.pdf: accepted, 6 ms, pico 0 MB (amostragem de 50 ms não pega filho de 6 ms). circular.pdf: rejected, 5,4 ms. circular-2.pdf: rejected, 5,9 ms. big-parse.pdf: accepted, 143 ms, pico 86,2 MB (cap 1024) e 95,1 MB (cap 128). Motivo de fim: `reason: ok` em todos; nenhum estouro de cap. | parcial | O cap de 128 MB não foi acionado por nenhum fixture. Para medir o estouro, falta fixture que consuma memória de verdade. O bomb.pdf de 2 MB não exerceu o caminho. |
| A12: cancelamento por contexto | `probe ctx testdata/big-parse.pdf --cancel-ms 5` (e `0`, sem flag) | Com 5 ms: retorno em 5,67 ms com `context deadline exceeded`; parse completo leva 135,5 ms. Sem cancelamento: 138 ms, sem erro. | confirmada (retorno) | O retorno é imediato. Se o parse continua em background depois do retorno, não foi medido. |
| A13: sandbox nega leitura externa e reporta | `probe extref testdata/extref.pdf` e `--plant` | Primeira rodada: sandbox-exec recusou o perfil (`report modifier does not apply to deny action`, exit 65). Nada rodou; a rodada inválida parecia verde. Após a correção (ver Surpresas): child panic em `main.go:252` (dentro de `api.ReadContext`), exit 2, `external_read_try: false`, `plant_detected: false`. Nenhuma tentativa de leitura externa foi confirmada. | null | Não dá para afirmar que o sandbox nega leitura externa. Próximo passo: fazer o child de teste rodar sem panic e planta um arquivo fora da allowlist. |
| AC6.8: `log show` sem root | `probe extref ...` (chama `/usr/bin/log show --last 1m`) e `log show --last 1m --style compact` direto | Sem sudo: rc 0 e linhas de log do sistema (mDNSResponder, dasd, etc.) dentro do último minuto. Atribuição de linhas ao child não foi confirmada. | parcial | `log show` lê sem root. Ainda não há prova de que o evento do sandbox aparece com o PID do child. |
| A14: assinatura de PDF | não medido | Sem PDF assinado no conjunto de fixtures. | null | Sem dado. |

## Surpresas

1. **Perfil de sandbox inválido no macOS 27.** O perfil tinha `(deny file-read* (with report) ...)`. O `sandbox-exec` recusa `with report` em qualquer deny (testado com `file-read*`, `file-read-data` e `file-read-data file-read-metadata`). A primeira rodada de A13 não executou o child e o relatório parecia ter dados. Correção no probe: removi `(with report)`. Commit traz essa mudança.
2. **Flags de `worker` precisam vir depois do caminho.** `probe worker <in> --cap-mb N` funciona. A ordem inversa (`worker --cap-mb N <in>`) trata a flag como posicional e dá `accepted/rejected` errado. A primeira tentativa usou `--cap-mb` depois do caminho sem aspas e recebeu `flag provided but not defined`; a segunda rodada, com a ordem trocada, também saiu errada. Só a terceira (caminho primeiro, cap depois) ficou correta.
3. **`annotcount: incorrect page` no PDFium.** O probe chama `Page.ByIndex` e recebeu erro de página. Pode ser bug do probe ou do uso de índice. Sem corrigir, a contagem PDFium de A8 é zero e não significa "sem anotação".
4. **Child do extref panica.** Sob sandbox, o child de `extref-inner` panica em `api.ReadContext`. Causa não isolada: pode ser leitura negada de config ou fonte fora da allowlist. Isso bloqueia A13.
5. **Pico de RSS com amostragem de 50 ms** não captura filhos abaixo de ~50 ms. Para bomb.pdf e circular, o campo `peak_rss_mb` é 0 e não diz nada.
6. **Correções de código no probe:** uma (perfil de sandbox). Dentro do limite de duas.

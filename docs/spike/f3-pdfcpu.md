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

## Onda 2c

Correções de A7 e A8 e remedição. Saída literal em `$TMPDIR/pp2.txt`.
Fixture nova: `spike/pdfcpu/testdata/bomb-objstm.pdf` (1,57 MB; `cmd/genhostile`).

### Saída literal

```
## annot
{"cmd":"annot","prefix_bytes_ok":true,"eof_before":1,"eof_after":4,"add_errors":{},"pdfcpu_annots":{"0":1,"8":1,"9":1},"pdfium_annots":3,"pdfium_subtypes":[9,10,1],"subtype_legend":"FPDF_ANNOT_SUBTYPE: 1=TEXT 9=HIGHLIGHT 10=UNDERLINE (enum do PDFium, fpdf_annot.h)"}
## worker bomb-objstm cap1024
{"cap_mb":1024,"child_err_tail":"","child_status":"accepted","cmd":"worker","elapsed_ms":173.874,"peak_rss_mb":1034.359375,"reason":"killed-rss","ru_maxrss_mb":1037.515625,"timeout_s":5}
## worker bomb-objstm cap128
{"cap_mb":128,"child_err_tail":"","child_status":"accepted","cmd":"worker","elapsed_ms":25.407,"peak_rss_mb":133.78125,"reason":"killed-rss","ru_maxrss_mb":137.515625,"timeout_s":5}
## worker big-parse cap128
{"cap_mb":128,"child_err_tail":"","child_status":"accepted","cmd":"worker","elapsed_ms":138.381,"peak_rss_mb":95.75,"reason":"ok","ru_maxrss_mb":95.8125,"timeout_s":5}
## child-parse bomb-objstm (motivo)
{"cmd":"child-parse","err":"root version: object stream decode exceeds 536870912-byte limit: stream filter[0] \"FlateDecode\": decode: filter decode limit exceeded","ok":false}
```

(`rss_note` e `child_err_tail` omitidos aqui; o JSON completo está no arquivo.)

### Correções

- **A8, causa do erro 6.** A hipótese do briefing (índice 1-based) não se sustenta: `Index: 0` já estava no código. A causa real: `openPdfium` passava um `*os.File` e fechava com `defer f.Close()`. O PDFium carrega páginas de forma preguiçosa, então `FPDF_LoadPage` rodava com o handle fechado e falhava com erro 6 (`FPDF_ERR_PAGE`). Correção: `os.ReadFile` + `requests.OpenDocument{File: &data}`. Só essa mudança levou a contagem de 0 para 3. Atribuição feita por efeito de troca única, não por instrumentação.
- **A8, comparação de prefixo.** O código já usava `bytes.HasPrefix(after, orig)` sobre o arquivo inteiro, não só o cabeçalho. Mantido e documentado. Chaves JSON renomeadas para `prefix_bytes_ok`, `eof_before`, `eof_after`, `pdfcpu_annots`, `pdfium_annots`, `pdfium_subtypes`.
- **Legenda de subtipo.** `UNDERLINE` é 10 (`enums.FPDF_ANNOT_SUBTYPE_UNDERLINE = 10` no go-pdfium v1.21.4), não 15 como estava escrito.
- **A7, fixture.** `bomb.pdf` (FlateDecode em content stream) continua aceito em ~6 ms: o pdfcpu não infla content stream no parse. `bomb-objstm.pdf` põe catálogo, `/Pages` e página num `/Type /ObjStm` de 1,5 GiB descomprimido, com xref stream sem filtro. Primeira versão tinha 6 linhas de xref para 12 objetos e falhava com `missing root dict` (bug do gerador, corrigido: uma linha por objeto 0..11).
- **A7, worker.** Amostragem de RSS em 10 ms. `ru_maxrss_mb` do filho via `ProcessState.SysUsage()` (darwin em bytes, convertido).

### Vereditos revisados

- **A8: confirmada.** Escrita incremental preserva o prefixo (`prefix_bytes_ok: true`), `%%EOF` 1 → 4, e a leitura PDFium agora enxerga as 3 anotações (subtipos 9, 10, 1) que o pdfcpu escreveu. Pendência: a comparação de subtipos usa o enum, não o conteúdo visual.
- **A7: confirmada para o cap (o cap dispara), com ressalva de classificação.** Com `bomb-objstm.pdf` o worker mata o filho por RSS nos dois caps: 1037,5 MB (cap 1024) e 137,5 MB (cap 128). Isso é a primeira vez que o caminho `killed-rss` é exercido. Ressalvas:
  1. Com o filho morto, `child_status` sai `accepted`. Bug de reporte, pré-existente (lógica em `cmdWorker`: só `reason` é tratado quando a morte é por cap). Não corrigido nesta onda (escopo). Quem ler `child_status` sozinho ganha falso verde.
  2. O estouro em 1024 MB passa de 13 MB por causa da amostragem; o `ru_maxrss` é a fonte primária.
  3. Sem o cap, o pdfcpu recusa o arquivo sozinho: `child-parse` dá `object stream decode exceeds 536870912-byte limit` (limite de 512 MiB do decode do pdfcpu). Ou seja, o pdfcpu infla até 512 MiB antes de recusar; o pico de ~1 GB vem do inflar mais a cópia.
  4. `big-parse.pdf` a 128 MB: aceito, `ru_maxrss` 95,8 MB, sem estouro. O cap de 128 MB não é atingido por parse legítimo medido aqui.
- **Não medido com fixture que passe pelo limite de 512 MiB.** Não sei o comportamento de cap abaixo de 512 MiB em um arquivo que o pdfcpu aceite. Próxima medição: um ObjStm que fique logo abaixo do limite.

### Fora desta onda

- A13 e A14: não tocados.
- Bug de `child_status` no worker: registrado, não corrigido.

## A13 (bounded)

**Veredito A13: CONFIRMADA (com escopo).** Sob sandbox que mata o processo no primeiro `file-read-data` fora da allowlist, `testdata/extref.pdf` passou limpo: pdfcpu (parse+validate), pdfcpu `AddAnnotationsAsIncrement` e PDFium WASM (render pág. 1 com `FPDF_RENDER_FLAG_ANNOT`) terminaram sem SIGKILL. Nenhuma tentativa de ler `/tmp/olp-extref-target.pdf` (GoToR), `/usr/bin/true` (Launch), `/etc/hosts` (URI file://) ou fonte externa. Escopo: só leitura de conteúdo (`file-read-data`); `stat`/metadata não é detectado.

**Achado lateral:** pdfcpu, por padrão, lê/cria `~/Library/Application Support/pdfcpu/config.yml` (panic se não consegue). O probe usa `model.ConfigPath = "disable"`; o worker de produção deve fazer o mesmo.

**Método de detecção (AC6.8, sem root):** o perfil usa `(deny file-read-data (with send-signal SIGKILL) ...)`. O pai testa `WaitStatus.Signaled() && Signal()==SIGKILL`. Descartados, medidos: `(deny ... (with report))` é rejeitado por `sandbox-exec` (exit 65); deny não aparece em `log show` sem root (testado com `cat /etc/passwd` negado: `cat` recebeu EPERM, log vazio); `fs_usage` exige root; `DYLD_INSERT_LIBRARIES` não serve para binário Go. `file-read*` inteiro mata o runtime Go no `stat` de componentes de caminho (exit 137 já no start), por isso o escopo é `file-read-data`. Pegadinha: literal precisa do caminho real (`/private/etc/passwd`); `/etc/passwd` não casa (symlink) e o `cat` leu o arquivo.

**Perfil final (literal, gerado por `sandboxProfile`):**
```
(version 1)
(allow default)
(deny file-read-data (with send-signal SIGKILL)
  (require-not
    (require-any
      (literal "<executável do probe>")
      (subpath "/private/tmp/olp-work-<rand>")   ; cópia da entrada
      (subpath "/usr/lib")
      (subpath "/System/Library/Frameworks")
      (subpath "/System/Library/PrivateFrameworks")
      (subpath "/System/Volumes/Preboot/Cryptexes")
      (subpath "/private/var/db")
      (subpath "/private/var/folders")
      (subpath "/dev")
      (literal "/")
    )
  )
)
```
`/private/var/db` e `/private/var/folders` são ambos necessários (bisseção: sozinho nenhum basta). Ficam permitidos, mas não contêm os alvos do fixture.

**Saídas literais** (`go build -o $TMPDIR/pp ./cmd/probe; pp extref <pdf> [--plant]`, `sandbox_profile_out` omitido):
```
basic.pdf:
{"child_exit_err":"","child_ms":1252.78,"child_out":"{\"cmd\":\"extref-inner\",\"pdfcpu_err\":\"\",\"pdfcpu_increment_err\":\"\",\"pdfcpu_ok\":true,\"pdfium_render_err\":\"\"}","cmd":"extref","killed_by_sandbox":false,"plant":false,"verdict":"PASS_CLEAN"}
extref.pdf:
{"child_exit_err":"","child_ms":1225.296,"child_out":"{\"cmd\":\"extref-inner\",\"pdfcpu_err\":\"\",\"pdfcpu_increment_err\":\"\",\"pdfcpu_ok\":true,\"pdfium_render_err\":\"\"}","cmd":"extref","killed_by_sandbox":false,"plant":false,"verdict":"PASS_CLEAN"}
extref.pdf --plant:
{"child_exit_err":"signal: killed","child_ms":1249.5,"child_out":"","cmd":"extref","killed_by_sandbox":true,"plant":true,"verdict":"PLANT_DETECTED(ok)"}
```
O plant morre após ~1,25 s (depois de todo o trabalho), logo o negativo é pego no ponto da leitura plantada e não no start. Antes do ajuste de perfil, todo caso morria em ~8 ms: esse resultado seria falso verde para o plant, e o passo clean o desmascara.

**Recomendação AC6.8:**
- Prefira allowlist (usada aqui): detecta qualquer leitura de conteúdo nova, não só os alvos do fixture. Custo: lista dependente do SO/runtime (revalidar a cada versão de macOS ou Go). Denylist só provaria os alvos conhecidos.
- Gate = clean sem SIGKILL + plant com SIGKILL, nos mesmos binário e perfil. Os dois lados são obrigatórios.
- `sandbox-exec` é deprecated pela Apple, sem garantia de estabilidade do SBPL. Serve como teste/gate de dev em macOS. Para produção, usar App Sandbox (entitlements) no worker empacotado; não depender de `sandbox-exec`. Em Linux, o equivalente seria seccomp/Landlock (não testado aqui).
- Limite: A13 vale para este fixture e esta versão de pdfcpu/go-pdfium; metadata (`stat`) e rede (`(allow default)` não nega rede) não foram cobertos.

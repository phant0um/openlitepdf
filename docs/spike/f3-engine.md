# Spike F3: motor go-pdfium WASM (medições)

Status: medições concluídas com o código existente em `spike/engine/`. Nenhum código foi alterado nesta etapa. A decisão de arquitetura fica com o Nexus/ADR.

## Ambiente

| Item | Valor |
|---|---|
| Máquina | MacBook Pro (Mac17,9), Apple M5 Pro, 24 GiB RAM |
| SO | Darwin 27.2.0 (arm64) |
| `go version` | go1.26.4 darwin/arm64 |
| go-pdfium | v1.21.4 (`github.com/klippa-app/go-pdfium`) |
| wazero | v1.12.0 (`github.com/tetratelabs/wazero`) |
| pdfium.wasm embutido | 5 828 543 bytes (`internal/pdfium_wasm/pdfium.wasm` no módulo) |
| Fixtures | `basic.pdf`, `giant-page.pdf`, `perf-300p.pdf` (298 KB, 300 páginas); PDF real somente leitura (264 páginas) |

Convenções das medições: `ru_maxrss` em bytes (macOS). Mediana sobre amostras após aquecimento, cada execução em subprocesso (`probe bench`). O `init` inclui `webassembly.Init`, `GetInstance`. Os números são deste ambiente; não extrapole para outras máquinas.

## Tabela de vereditos

Os textos literais das suposições não foram repassados junto com o pacote. Abaixo, a suposição é a pergunta de cada item, conforme o briefing. Quando a suposição tiver outra formulação, o veredito deve ser relido contra ela.

| Suposição | Comando | Resultado medido | Veredito | Impacto provável |
|---|---|---|---|---|
| A1: FSConfig vazio não-nil abre por FileReader e extrai texto | `probe a1 ok basic.pdf` | `open_result: OK`; página 2 = "termo-conhecido na pagina 2"; `termo_encontrado: true` | confirmada | FileReader funciona com FSConfig vazio. Sem montagem de disco. |
| A1 negativo: FilePath `/etc/hosts` com FSConfig vazio falha | `probe a1 neg basic.pdf` | `ERRO: 2: unable to read file` | confirmada | O motor não lê caminho do host com FSConfig vazio. |
| A1 contraprova: FSConfig nil lê o host | `probe a1 contra basic.pdf` | `ERRO: 3: incorrect format` (o arquivo foi lido e rejeitado por formato) | confirmada | Com nil, o caminho do host é acessível. Por isso o FSConfig vazio é o que deve ir para produção. |
| A1 contraprova real: FSConfig nil + caminho absoluto do basic.pdf | `probe a1 contra-real basic.pdf` | `OK`; texto encontrado | confirmada | Nil abre por caminho. Confirma que a diferença é só a permissão de FS. |
| A2: símbolos FXJS_, v8 e XFA no pdfium.wasm | `probe wasm pdfium.wasm` | Exports: 497. Custom section `name`: ausente (`custom_sections: null`, 0 funções). FXJS_ = 0 (sensível e insensível). v8 = 0. XFA = 4 (sensível e insensível), todas em exports | parcial | Não há JS engine (FXJS_/v8) exposta. Há 4 símbolos XFA; não avalie a remoção sem listar esses 4 nomes. A busca não viu nomes internos porque não há section `name`. |
| A3 (parcial): binário mínimo `cmd/minimal` | `go build -ldflags="-s -w" -o /tmp/olp-min ./cmd/minimal` | 11 MB (11.6M no `ls -l`) | parcial | Medido o tamanho. Sem alvo numérico no briefing, não há veredito de meta. |
| A4: init+open+render pág. 1 a 144 DPI, sem cache | `probe bench --n 5 --warm 1 --pages 1 --dpi 144` | perf-300p: init 1 205,5 ms; open 0,45 ms; render 3,2 ms; total 1 209,1 ms. PDF real: init 1 206,0 ms; open 1,35 ms; render 79,4 ms; total 1 286,0 ms | confirmada parcial | O init domina (~1,2 s por processo novo). Se cada requisição sobe um subprocesso, esse custo entra em toda chamada. |
| A4: com cache de compilação | idem com `--cache DIR` | perf-300p: init 37,6 ms; total 41,3 ms. PDF real: init 38,4 ms; render 80,8 ms; total 120,5 ms | confirmada | Cache corta o init ~32x (perf) e o total do PDF real ~10,7x. Render do PDF real não muda. |
| A5: RSS filho, abrir + render pág. 1, sem cache | `bench ... --pages 1` | perf-300p: 342 MB (máx. das 5 amostras); PDF real: 505 MB (máx.) | medido | Pico de RSS de um processo com uma página. |
| A5: RSS filho, abrir + render pág. 1, com cache | idem com `--cache` | perf-300p: 70 MB; PDF real: 208 MB | medido | O cache reduz o RSS de pico (ver Surpresas). |
| A5: RSS filho, abrir + render todas as páginas | `bench --n 3 --warm 0 --pages all` | perf-300p (300 pág.): 357 MB, total mediano 1 708 ms. PDF real (264 pág.): 516 MB, total mediano 5 866 ms | medido | Render de todas as páginas quase não aumenta o pico em relação à pág. 1. |
| A6: WithMemoryLimitPages reduzido, giant-page.pdf | `run --file giant-page.pdf --dpi 144 --mem {0,256,1024}` e `--dpi 600 --mem {0,1024}` | Sem limite: `render: the image to render is too large` a 144 e 600 DPI. Limite 256 páginas: `init: could not compile ... min 289 pages (18 Mi) over limit of 256 pages`. Limite 1024: mesmo erro de imagem grande | confirmada (erro controlado, sem crash) | O giant-page já falha sem limite, pelo próprio pdfium (imagem excede o limite do bitmap). Não serve de teste de limite de memória. |
| A6: página normal em DPI alto, com e sem limite | `run --file REAL --dpi 300 --mem {0,512,128}` | Sem limite: OK, render 195,9 ms, RSS 867 MB. Limite 512: `render: could not create bitmap, the image to render is most likely too large`. Limite 128: erro de compilação (min 289 pages) | confirmada (erro controlado, sem crash) | Com limite abaixo do mínimo do módulo (289 páginas = 18 MiB), o init falha. Com limite acima do mínimo, o render falha com erro legível. Nenhum caso derrubou o processo. |
| A11: WithCloseOnContextDone + timeout 50 ms em render pesado | `run --file REAL --dpi 600 --pages 1 --ctxcancel 50`; `--dpi 300 --pages all --ctxcancel 50` | `render: module closed with context canceled` nos dois casos. `next_instance_ok: true` nos dois. Controle sem cancelamento a 600 DPI: OK, render 652 ms | confirmada | O cancelamento vira erro. Ressalva: a "próxima instância" é um pool novo com `context.Background()`, não reuso do pool cancelado. |
| A15: corromper o cache de compilação e reexecutar | `probe cache DIR basic.pdf` | Corrompido (bytes trocados): `init: could not compile ... compilationcache: checksum mismatch`. Truncado: `unexpected EOF`. Não recompilou. Original restaurado: OK, init 36 ms | refutada (se a hipótese era autorrecuperação) | Cache inválido derruba toda execução até alguém apagar o diretório. Ver Surpresas. |
| A16: 3 passadas, mesma instância vs recriar a cada 100 páginas (perf-300p) | `bench --n 2 --warm 0 --pages all --passes 3` com e sem `--recycle 100` | Mesma instância: RSS máx. 346 MB; total 2 525 ms. Recriar a cada 100: RSS máx. 457 MB; total 2 718 ms. Ambos 900 pág. renderizadas | refutada | Recriar instância aumentou o pico de RSS em ~32% e o tempo em ~8%. Não reduz memória neste motor. |
| A16: mesmo teste com PDF real (264 páginas x 3 = 792) | idem | Mesma instância: RSS máx. 465 MB; total 15 307 ms. Recriar a cada 100: RSS máx. 523 MB; total 15 259 ms | refutada | Mesmo padrão: recriar não reduz o pico. Não investigado por que; a hipótese provável é que o runtime antigo ainda ocupa memória quando o novo é criado. Não medido. |
| A7-A10, A12-A14 | não estavam no briefing de medição | não medidas | null | Sem medição, sem veredito. |

## Surpresas

1. **Cache de compilação reduz RSS, não só tempo.** Com cache, o pico de RSS de uma página caiu de 342 MB para 70 MB (perf-300p) e de 505 MB para 208 MB (PDF real). Não era a hipótese original; medida em `bench` com e sem `--cache`.
2. **Cache corrompido não se recupera sozinho.** Após corromper ou truncar o arquivo de cache, toda execução falha com erro de checksum ou EOF e não recompila. Consequência: o código que usa cache precisa detectar a falha e apagar o diretório (ou usar um diretório por versão) antes de tentar de novo.
3. **giant-page.pdf falha sem limite de memória.** O pdfium recusa a imagem (`the image to render is too large`) em 144 e 600 DPI. Não serve para testar `WithMemoryLimitPages`. Para esse teste, é preciso uma página normal em DPI alto (PDF real a 300 DPI).
4. **Piso de memória do módulo: 289 páginas (18 MiB).** Qualquer `WithMemoryLimitPages` abaixo disso impede a compilação do módulo, com erro legível. Um limite que serve de teste precisa ficar acima de 289 páginas e abaixo do pico de render.
5. **Recriar instância aumenta o pico.** A16 refutou a hipótese de que recriar reduz memória. Pico subiu 32% no perf-300p. Não usar recycle como mitigação de memória sem nova medição.
6. **O wasm não tem section `name`.** A busca de símbolos ficou restrita aos 497 exports. FXJS_ e v8 zerados nos exports; XFA tem 4 exports. Não listei os 4 nomes; a lista deve ser feita antes de qualquer decisão de remoção.
7. **O init é o custo dominante sem cache.** ~1,2 s por processo novo. Se o produto usar subprocesso por requisição, esse custo é pago em cada uma.
8. **Render de 264 páginas quase não aumenta o pico.** RSS de 505 MB (pág. 1) para 516 MB (todas). O pico vem do init e da primeira renderização a 144 DPI, não do número de páginas.

## Null e motivo

- A7 a A10 e A12 a A14: não estavam no briefing de medição deste passo. Não foram medidas e não recebem veredito.
- A16 (causa do aumento de RSS com recycle): não investigada. Apenas a medição foi feita.
- Nenhum caso de medição travou. Nenhum timeout de 5 min estourou.

## Plano B (cgo multi-threaded)

Medido pelo Nexus em 2026-11-17. Motor alternativo: go-pdfium com cgo, em vez de WASM.

**Fontes e binário**

- PDFium nativo: `bblanchon/pdfium-binaries`, tag `chromium/8165`, asset `pdfium-mac-arm64.tgz`. SHA-256 `112e74d717f3e0310273b70f3c8780e8a61ff11b34834124465c8305c841d350`, igual ao `digest` da API do GitHub (verificado).
- `libpdfium.dylib`: 7,2 MB. Licença em `spike/engine-cgo/_pdfium/LICENSE` (não commitado; diretório ignorado).
- Modo: go-pdfium v1.21.4 `multi_threaded`. O go-plugin relança o próprio binário como worker; o PDFium roda no worker.
- Binário `spike/engine-cgo/_bin/engine-cgo`: 23,1 MB (sem `-s -w`; tamanho com strip null).

**Método**

- Comando: `engine-cgo run --file F --pages 1|all` (DPI 144). 1 aquecimento + 5 execuções, mediana.
- `main_rss_bytes` e `worker_rss_bytes` são lidos pelo próprio `run` ao final. Isso é RSS corrente no fim da execução, não pico garantido. Ressalva: o valor pode subestimar o pico.
- O subcomando `bench` está quebrado: o go-plugin escreve log no stdout e quebra o JSON. Bug do spike, não corrigido.

**Comparativo WASM × cgo (mediana)**

| Caso | WASM total | WASM RSS | cgo total | cgo RSS main+worker |
|---|---|---|---|---|
| perf-300p pág. 1 | 41 ms | 70 MB | 48 ms | 45+59 = 104 MB |
| perf-300p todas | — | 357 MB | 2.945 ms | 77+103 = 180 MB |
| PDF real pág. 1 | 120 ms | 209 MB | 85 ms | 60+105 = 165 MB |
| PDF real todas | — | 516 MB | 4.210 ms | 95+164 = 259 MB |
| Init a frio | 1.205 ms (sem cache) | — | ~9 ms | — |
| Binário | 11,6 MB | — | 23,1 MB + 7,2 MB dylib | — |

WASM "total" e "RSS" da coluna de pág. 1 vêm da seção A4/A5 acima (com cache).

**Conclusão**

- Nenhuma das duas abordagens atinge RSS < 150 MB no PDF real pág. 1 (WASM 209 MB, cgo 165 MB).
- Decisão WASM × cgo e meta de RSS: aguardando decisão humana.

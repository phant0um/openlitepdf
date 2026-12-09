# Relatório de verificação — OpenLitePDF v0.2

**Data:** 2026-12-09
**Commit:** `2b619f8 fix(domain): refuse Obsidian marks in the wikilink label (T114)` (`git log -1 --oneline`)
**Máquina:** Apple Silicon, macOS (Darwin 27.2.0)
**Escopo:** T115 de `.specify/specs/002-v02-citacao-export/tasks.md`. Os 20 AC de `spec.md` (AC10.1–10.7, AC11.1–11.8, AC12.1–12.5). Commits da v0.2: `git log --oneline 6c45ac8..HEAD` (18 commits).

## Resumo

- 17 AC com status "automático PASS".
- 1 AC com status "parcial" (AC12.4).
- 2 AC com status "manual pendente" (AC10.6, AC11.7).
- 0 AC "não coberto".
- Gates rodados hoje, todos com exit 0: `make lint` (0 issues), `make ci` (28 pacotes ok), `make integration` (24 pacotes ok, inclui `internal/ui/render` com os testes de perf e agendador da v0.2), `go test -race ./... -count=1` (24 pacotes ok).
- Goldens `cite-simples.md`, `cite-obsidian.md` e `export-annots.md`: **pendente revisão humana**. Não estão aprovados.
- Pendências que mais limitam o relatório: revisão humana dos goldens; checklist manual de UI (AC10.6, AC11.7); render real dos escapes no Obsidian; NSSavePanel real; App Sandbox; 5 s por página e teto de memória das vizinhas (AC12.4).

## Como ler a tabela

- **automático PASS:** existe teste que cobre o AC e passou no run de 2026-12-09 (`make integration`, `make ci`, `go test -race`, todos exit 0). A coluna "o que falta" diz o que ainda não tem prova automática ou revisão humana.
- **parcial:** o teste cobre parte do AC. A coluna evidência diz o que falta.
- **manual pendente:** só humano verifica (ver seção 3). Testes automáticos que existem para a parte de lógica estão listados, mas não tornam o AC PASS.
- Nomes de teste conferidos com `grep -rn '^func NAME('` no código. Os arquivos estão entre parênteses.

## 1. Tabela por AC

| AC | Resumo | Evidência | Status |
|---|---|---|---|
| AC10.1 | `cite` formato simples: `> ` por linha, `>` vazia, `> — basic.pdf, p. P`; página 1-based | `TestCiteSimplesGolden` (`internal/cli/cmd_cite_test.go`); `TestFormataCitacaoTabela` (`internal/domain/citacao_test.go`). Commits 836e1e6, 5cec2ad. Falta: golden `cite-simples.md` pendente revisão humana | automático PASS (golden pendente revisão humana) |
| AC10.2 | formato Obsidian dentro do vault com `[[REL#page=P\|basic, p. P]]`; fora do vault cai no simples com aviso e exit 0 | `TestCiteObsidianGolden`, `TestCitePdfForaDoVaultCaiNoSimplesComAviso` (`internal/cli/cmd_cite_test.go`); `TestCiteSymlinkParaForaNaoContaComoDentro` (mesmo arquivo). Falta: golden `cite-obsidian.md` pendente revisão humana | automático PASS (golden pendente revisão humana) |
| AC10.3 | texto hostil: quebra de linha, C0/C1/bidi, `[[ ]] \| #`, `<` `>`, nome de arquivo com `]]`, `\|`, `#`; negativo plantado | `TestTabelaHostilMarkdown`, `TestTabelaHostilAlvoWikilink`, `TestTabelaHostilAspasYAML`, `TestVerificadorReprovaFuncaoSemEscape`, `TestVerificadorReprovaAlvoSempreOK` (`internal/domain/markdown_test.go`); `TestCiteTextoHostilNaoQuebraACitacao` (`internal/cli/cmd_cite_test.go`); `TestReferenciaPaginaNomeComQuebraFicaEmUmaLinha` (`internal/domain/citacao_test.go`). Commits ade5753, T114 (8b174e3, 2b619f8) | automático PASS |
| AC10.4 | texto acima de 4.096 runas cortado com `…`; referência continua | `TestFormataCitacaoTabela` (`internal/domain/citacao_test.go`). Caso de corte conferido só pelo nome do teste; não li a linha da tabela | automático PASS |
| AC10.5 | `cite --annot KEY` usa o texto dos quads e `> Nota: ...`; chave inexistente → exit 2; ID curto ambíguo → exit 2 | `TestCiteAnotacaoComNota`, `TestCiteChaveInexistenteExit2` (`internal/cli/cmd_cite_test.go`); `TestCiteIDCurtoAchaAMesmaAnotacao`, `TestCiteIDCurtoInexistenteExit2`, `TestCiteIDCurtoAmbiguoExit2` (`internal/cli/cmd_cite_id_test.go`). Commits 836e1e6, 3438d4b (T116) | automático PASS |
| AC10.6 | UI: Cmd+Shift+C copia a Seleção como citação; "Copiar como citação" no painel; clipboard só texto puro | Parte automática (não basta para PASS): `TestCmdShiftCDisparaCitacao`, `TestCmdShiftCNoCampoNaoChegaAoApp`, `TestCitacaoSemShiftColideComCopiar` (keymap, commit 2d1afc5); `TestCmdCContinuaCopia`; `TestMontaCitacaoObsidianComPdfDentro`, `TestMontaCitacaoSemVaultViraSimples`, `TestMontaCitacaoTextoHostilNaoQuebra` (`internal/ui/citacao_copia_test.go`); `TestDecideCopia` (`internal/ui/copia_test.go`). Falta: atalho e item de menu na UI, e clipboard real | manual pendente |
| AC10.7 | UI escolhe o formato sobindo do PDF até `.obsidian/` (diretório); `.obsidian` como arquivo não conta; link simbólico para fora não conta | `TestAcha`, `TestRelativo` (`internal/vault/vault_test.go`). Commit 36d0e67 (T108). Consumo na UI: `internal/ui/citacao_acao.go` | automático PASS |
| AC11.1 | `export-annots` gera `.md` com título e seção por Anotação na ordem do painel; PDF anotado pelo próprio teste | `TestIntegExportAnotacoesGolden` (`internal/cli/cmd_export_integration_test.go`); `TestExportAnotacoes`, `TestExportaAnotacoesOrdemPreservada` (`internal/domain/exportmd_test.go`). Commits fe45b9b, 7ace355 (T103, T106). Falta: golden `export-annots.md` pendente revisão humana | automático PASS (golden pendente revisão humana) |
| AC11.2 | mesmo escape do AC10.3 em trecho e comentário | `TestExportaAnotacoesCorpoHostilExato`, `TestEscapaMarkdownAutolinkExato`, `TestEscapaMarkdownQuebraAutolink` (`internal/domain/exportmd_test.go` e `markdown_test.go`). Ver achados T114 | automático PASS |
| AC11.3 | sem Anotações → `.md` com título e "Sem anotações.", exit 0 | `TestExportSemAnotacoesSaiComZero` (`internal/cli/cmd_export_test.go`); `TestExportaSemTextoDizIndisponivel` (`internal/domain/exportmd_test.go`) | automático PASS |
| AC11.4 | acima de 10.000 Anotações para em 10.000 com aviso em stderr | `TestMontaTetoDe10000ComAviso`, `TestLinhasTetoDocumentoInteiroComAviso`, `TestLinhasExatamenteNoTetoNaoAvisa` (`internal/anotacoes/anotacoes_test.go`); `TestExportCorteAvisaEmStderrEExitZero` (`internal/cli/cmd_export_test.go`). Commit e760dcc (T104) | automático PASS |
| AC11.5 | `--format obsidian --vault DIR` usa a referência do AC10.2 em cada seção | `TestExportObsidianDentroDoVaultUsaWikilink`, `TestExportObsidianForaDoVaultCaiNoSimples` (`internal/cli/cmd_export_test.go`) | automático PASS |
| AC11.6 | frontmatter YAML: `source`, `pages`, `exported` entre aspas duplas com escape de `"` e `\`; nome hostil | `TestExportaAnotacoesFrontmatterHostil` (`internal/domain/exportmd_test.go`); `TestAspasYAMLExato` (`markdown_test.go`); `TestExportDataVemDoRelogioInjetado` (`cmd_export_test.go`) | automático PASS |
| AC11.7 | UI: Arquivo > Exportar Anotações… abre NSSavePanel com `<Documento> - anotações.md`; escrita atômica; cancelar não grava | Parte automática (não basta para PASS): `TestNomePadraoExport`, `TestNomePadraoExportCorta`, `TestGarantiaMd` (`internal/ui/exporta_test.go`); `TestGravaAtomicoCriaArquivo`, `TestGravaAtomicoFalhaNoMeioNaoDeixaParcial`, `TestFinalizaExportCancelaNaoGrava`, `TestFinalizaExportGravaComExtensao` (`internal/ui/exporta_test.go`); `TestGravaAtomicoRespeitaUmask`, `TestGravaAtomicoUsaPermissaoDoDestino` (`internal/ui/exporta_umask_test.go`); `TestFinalizaExportNaoSobrescreveComExtensaoAusente` (`internal/ui/exporta_sobrescrita_test.go`). Commit bb60d63 (T110). Falta: NSSavePanel real e menu na UI | manual pendente |
| AC11.8 | cada seção mostra `ID: xxxxxxxx` (8 hex do SHA-256 da chave canônica) | `TestExportaTemIDDeCadaLinha`, `TestExportaIDLogoDepoisDaReferencia` (`internal/domain/exportmd_test.go`); `TestCiteIDCurtoAchaAMesmaAnotacao` (`internal/cli/cmd_cite_id_test.go`). Commit 3438d4b (T116). Decisão de Michel, 2026-12-09 | automático PASS |
| AC12.1 | após render de k ficar ocioso, k−1 e k+1 entram no cache | `TestIntegAC121AgendadorPoeVizinhasNoCache` (`internal/ui/render/v02_agendador_integration_test.go`, tag integration, passou). Commits c206684 (T112), 4e9b1d0 (T113) | automático PASS |
| AC12.2 | render de vizinha não atrasa a visível; pedido da visível cancela vizinha sem marcar falha | `TestVisivelFuraFilaDeVizinhas`, `TestVisivelCancelaVizinhaEmAndamento`, `TestVizinhaNaoCancelaVisivel` (`internal/ui/render/render_prioridade_test.go`); `TestRenderCanceladoNaoViraFalha` (`internal/ui/render/render_cancela_test.go`). Commit 22ff3c9 (T111) | automático PASS |
| AC12.3 | vizinhas respeitam o orçamento do cache; visível nunca despejada por vizinha | `TestVizinhaNaoExpulsaVisivelDoCache`, `TestVizinhaEntraQuandoHaEspacoSemTocarVisivel` (`internal/ui/render/vizinha_protegida_test.go`); `TestPutProtegidoRecusaQuandoDespejaChaveProtegida`, `TestPutProtegidoAceitaQuandoDespejoNaoTocaProtegida` (`internal/pagecache/protegido_test.go`) | automático PASS |
| AC12.4 | limites da v0.1 valem para vizinhas: 64 MP, 5 s por página e teto de memória | 64 MP: `TestVizinhasRespeitaLimites` (`internal/ui/render/vizinhas_test.go`); `TestIntegAC124VizinhaUsaOMesmoTetoDePixels` (`v02_agendador_integration_test.go`, passou). Não medido: 5 s por página para vizinha; teto de memória para vizinhas | parcial: só 64 MP provado; 5 s por página e teto de memória não medidos |
| AC12.5 | rolar `perf-300p.pdf` com pausa de 300 ms: ≥ 90% dos passos com a próxima Página no cache; RSS de pico < 600 MB | `TestPerfV02RolagemPaginaAPagina` (`internal/ui/render/v02_perf_integration_test.go`, tag integration, passou em `make integration`, 92,6 s no pacote); negativo `TestPerfV02NegativoPlantado` (mesmo arquivo: 89% reprova, 90% passa; 700 MiB reprova). Commit 4e9b1d0 (T113). Medido com `-v` na T113: 299/299 passos com a próxima Página no cache (1,0000); RSS de pico do filho 419,6 MiB | automático PASS |

Contagem: automático PASS 17, parcial 1, manual pendente 2, não coberto 0.

## 2. Números medidos

### 2.1 Gates (2026-12-09)

| Comando | Exit | Resultado |
|---|---|---|
| `make lint` | 0 | `golangci-lint run ./...`: 0 issues |
| `make ci` | 0 | 28 pacotes `ok`, 0 FAIL |
| `make integration` | 0 | 24 pacotes `ok`, 0 FAIL (`internal/cli` 144,1 s; `internal/ui/render` 92,6 s; `internal/domain`, `internal/pagecache`, `internal/vault` ok) |
| `go test -race ./... -count=1` | 0 | 24 pacotes `ok`, 0 FAIL; 2 pacotes sem arquivo de teste |

Os números de perf da v0.2 (passos com cache, RSS de pico do filho) não aparecem sem `-v`. Os asserts de 90% e 600 MiB passaram. Para registrar os valores medidos, rodar `go test -count=1 -v -tags integration -run PerfV02 ./internal/ui/render/`.

### 2.2 Achados da revisão de segurança T114 e correções

| Achado | Correção | Commit | Teste |
|---|---|---|---|
| Export sobrescrevia em silêncio. O NSSavePanel não exigia `.md` | Painel exige `.md` (UTType). Se o sufixo é acrescentado depois do painel e o arquivo já existe, nada é gravado | 8b174e3 | `TestFinalizaExportNaoSobrescreveComExtensaoAusente`, `TestFinalizaExportGravaComExtensaoAusenteSemDestino` (`internal/ui/exporta_sobrescrita_test.go`) |
| Nome de arquivo com quebra de linha quebrava a linha da citação | `Sanitize SingleLine` antes do escape | 8b174e3 | `TestReferenciaPaginaNomeComQuebraFicaEmUmaLinha`, `TestCiteTextoHostilNaoQuebraACitacao` |
| URLs (`scheme://`, `www.`) e campos Dataview `chave::` no texto do PDF viravam link ou campo | Escape de autolink e de `::` | 8b174e3 | `TestEscapaMarkdownQuebraAutolink`, `TestEscapaMarkdownAutolinkExato` (`internal/domain/markdown_test.go`) |
| Permissão do arquivo exportado: umask aplicada por `syscall.Umask` (janela de corrida) | Arquivo novo usa 0666 menos umask na criação pelo kernel; substituir arquivo mantém o modo | 8b174e3 | `TestGravaAtomicoRespeitaUmask`, `TestGravaAtomicoUsaPermissaoDoDestino` (`internal/ui/exporta_umask_test.go`) |
| Regra de lock não cobria o diálogo de salvar, `finalizaExport`, a escrita atômica nem `vault.Acha`/`Relativo` | Esses primitivos entram na regra de que nunca rodam com `e.mu` travado. Edição do teste commitado feita por Michel | 3ee82df | Testes de trava em `internal/ui/trava_test.go`. Negativo plantado: chamar `finalizaExport` ou `vault.Acha` sob o lock reprova |
| Marcas do Obsidian no rótulo do wikilink (`` ` ``, `%%`, `==`, `$`, `<`, `>`, `~~`, `*`) formavam código, comentário, realce, math ou HTML | `RotuloWikilinkSeguro` recusa essas marcas; a citação cai no formato simples. `_` e `%` isolados seguem aceitos. `AlvoWikilink` não mudou | 2b619f8 | `TestAlvoWikilinkRecusaCadaMarca` (`internal/domain/markdown_test.go`) |

### 2.3 Não medido (pendente, ver seção 4)

- Render real dos escapes no Obsidian (se as marcas recusadas e os autolinks escapados aparecem como texto no app).
- NSSavePanel real, incluindo o aviso de substituição do sistema.
- App Sandbox: escrita do export e leitura de `.obsidian` sob sandbox.

## 3. Checklist manual (humano)

Itens que só o Michel verifica no app. Nenhum está marcado como PASS.

- [ ] **AC10.6:** com um PDF aberto e texto selecionado, Cmd+Shift+C copia a citação. Colar no Obsidian e conferir o texto puro, sem formatação do app.
- [ ] **AC10.6:** painel de Anotações tem o item "Copiar como citação"; o clipboard recebe só texto.
- [ ] **AC10.6:** Cmd+C continua copiando texto puro, sem referência (AC9.8).
- [ ] **AC11.7:** Arquivo > Exportar Anotações… abre o diálogo do sistema com nome padrão `<Documento> - anotações.md`.
- [ ] **AC11.7:** cancelar o diálogo não cria arquivo.
- [ ] **AC11.7:** salvar grava só no caminho escolhido; conferir que o arquivo abre no Obsidian e que `ID:` aparece em cada seção.
- [ ] **Escapes T114:** abrir uma nota exportada com nome de PDF hostil (aspas, `]]`, `|`, `#`, marcas do Obsidian) e conferir que nada vira link, realce, campo ou HTML.
- [ ] **Goldens (revisão humana):** aprovar ou reprovar `testdata/golden/cite-simples.md`, `testdata/golden/cite-obsidian.md` e `testdata/golden/export-annots.md`. Até lá, estão **pendente revisão humana**.
- [ ] **AC12 (visual):** rolar `testdata/perf-300p.pdf` no app e ver que a página seguinte aparece sem "carregando".

## 4. Pendências conhecidas

- **Goldens (T105, T106, T116).** Revisão humana dos três goldens. T116 regenerou o golden do export para incluir `ID:`; a nova versão também depende de revisão.
- **AC12.4 (parcial).** Medir 5 s por página e teto de memória para vizinhas. Hoje só o teto de 64 MP está provado.
- **AC10.6 e AC11.7 (manual).** Checklist da seção 3.
- **T114, itens não medidos.** Render real dos escapes no Obsidian; NSSavePanel real; App Sandbox.
- **T115 depende de T114.** Os três achados de T114 foram corrigidos em commits próprios. Não há item aberto de código no escopo da v0.2.

## Desvios declarados

- **Texto do export.** `export-annots` usa o texto completo do trecho (`PanelRow.Texto`, teto de 4.096 runas), não o trecho do painel (excerpt de 80 runas). Testes: `TestExportaUsaTextoNaoExcerpt`, `TestMontaPreencheTextoCompleto`. Commit 3438d4b e anteriores da v0.2.
- **ID curto (AC11.8).** Decisão de Michel, 2026-12-09: o ID aparece no export (não em `info --annots`), e `cite --annot` aceita o ID curto (AC10.5). Commit 2e3fae7 (spec) e 3438d4b (código).
- **Vault na CLI.** A CLI importa `vault.Relativo` para calcular o caminho relativo do `--vault`. `vault.Acha` (descoberta pela pasta `.obsidian/`) só é usado pela UI. Commit 9911d93 (T107).

## Dúvidas

- Os nomes de teste listados foram conferidos com `grep`, não linha a linha. Casos específicos (AC10.4 no limite de 4.096 runas, AC10.7 com `.obsidian` como arquivo e link simbólico, AC10.3 com cada marca) passaram no run, mas não confirmei que cobrem o caso exato de cada linha da spec.
- `TestAlvoWikilinkRecusaCadaMarca` é o teste que cobre `RotuloWikilinkSeguro` no commit 2b619f8. O nome foi conferido por grep; o corpo não foi lido.
- AC12.5 passou em `make integration` e `go test -race`, com um único run nesta rodada. Os números (299/299 e 419,6 MiB) vêm do run com `-v` da T113, no mesmo código de render.

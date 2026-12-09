# Relatório de verificação — OpenLitePDF v0.1

**Data:** 2026-12-02
**Commit:** `e9e45fc fix(security): close T091 shield findings, batch 2` (`git log --oneline -1`)
**Máquina:** Apple M5 Pro (`sysctl -n machdep.cpu.brand_string`), macOS 27.2.1 (`sw_vers -productVersion`), 24 GiB de RAM (`sysctl -n hw.memsize` = 25769803776)
**Escopo:** T092 de `.specify/specs/001-v01-leitor-anotador/tasks.md`. Os 63 AC de `spec.md`.

## Resumo

- 48 AC com status "automático PASS".
- 13 AC com status "parcial".
- 2 AC com status "manual pendente".
- 0 AC "não coberto".
- Gates rodados hoje: `make perf`, `make size`, `make size-negative`, `make app`, `make app-negative`, e 178 testes Go por nome (`go test -tags integration -run`). Todos passaram.
- Pendência que mais limita o relatório: T008 (`testdata/annots-preview.pdf` não existe). Ela bloqueia o golden de AC5.2 e parte de AC5.1 e AC4.x de interop com o Preview.

## Como ler a tabela

- **automático PASS:** existe teste que cobre o AC e passou no run de 2026-12-02 (lote `go test -tags integration -v -run`, exit 0, 347 linhas `--- PASS`, 0 FAIL, 0 SKIP). Também vale para gate do Makefile que passou hoje.
- **parcial:** o teste cobre parte do AC. A coluna evidência diz o que falta.
- **manual pendente:** só humano verifica (ver seção de checklist).
- Os nomes de teste foram conferidos com `grep -rn '^func NAME('` no código. Os arquivos estão entre parênteses.

## 1. Tabela por AC

| AC | Resumo | Evidência | Status |
|---|---|---|---|
| AC1.1 | render basic p1 144 dpi: exit 0, PNG com dimensões do golden, só stdout | `TestRenderBasicBateComGolden` (`internal/cli/cmd_integration_test.go`) | automático PASS |
| AC1.2 | PNG bate com golden; tolerância ≤2/canal e ≤0,1% px; wasm fixado | `TestRenderBasicP1BateComGolden` (`internal/engine/pdfium/golden_integration_test.go`); `TestWasmHashFixado` (mesmo arquivo) | automático PASS |
| AC1.3 | perf: quente <1 s (mediana 5), frio <1,5 s | `TestPerfRenderPagina1` (`internal/cli/perf_integration_test.go`); números na seção 2 | automático PASS |
| AC1.4 | RSS pág. 1 <250 MB; pico 300 pág. <600 MB; PDF real via `OLP_REAL_PDF` | `TestPerfRenderPagina1`, `TestPerfNegativoPlantado` (`perf_integration_test.go`). Falta: o teste de PDF real pulou (env `OLP_REAL_PDF` não definido, saída do `-v` abaixo) | parcial: PDF real fora do repo não medido hoje |
| AC1.5 | `make size` reprova ≥40 MB; negativo com limiar 1 | `make size` exit 0; `make size-negative` exit 0 (gate) | automático PASS |
| AC1.6 | cache LRU com orçamento em bytes; teste unitário de despejo; RSS rolando na UI <600 MB | `TestCacheRespeitaOrcamentoSobRajada`, `TestOnEvictPodeChamarCacheSemTravar` (`internal/pagecache/cache_test.go`). Falta: RSS rolando na UI (manual) | parcial: unitário PASS; RSS na UI manual pendente |
| AC2.1 | `info --json` com `pages` correto | `TestInfoJSONPages` (`internal/cli/cmd_integration_test.go`); `TestInfoJSONTemPages` (`cmd_unit_test.go`) | automático PASS |
| AC2.2 | `info --json` lista bookmarks de `outline.pdf` | `TestInfoJSONOutline` (`cmd_integration_test.go`); `TestOutlineDoOutlinePdf` (`internal/engine/pdfium/pdfium_integration_test.go`) | automático PASS |
| AC2.3 | `--page 0` e `N+1` → exit 2, stdout vazio | `TestRenderUso` (tabela, inclui `--page 3` e 0; `cmd_unit_test.go`); `TestRenderPaginaZeroBinarioReal` (binário real) | automático PASS |
| AC2.4 | `--dpi 100000` → exit 2 antes de alocar; limite 64 MP | `TestRenderDpiEnormeBinarioReal` (`cmd_integration_test.go`); `TestRenderRecusaAntesDeAlocar` (`pdfium_integration_test.go`); `TestPixelSizeEChecagemDeTeto` (`pdfium_test.go`) | automático PASS |
| AC3.1 | busca `termo-conhecido` bate com `search.json` | `TestSearchBateComGolden` (`cmd_integration_test.go` e `internal/engine/pdfium/search_integration_test.go`) | automático PASS |
| AC3.2 | busca case-insensitive | `TestSearchIgnoraCaixaBinarioReal` (`cmd_integration_test.go`); `TestSearchIgnoraCaixa` (`pdfium/search_integration_test.go`) | automático PASS |
| AC3.3 | termo ausente → exit 0, lista vazia | `TestSearchTermoAusenteBinarioReal` (`cmd_integration_test.go`); `TestSearchTermoAusente` (`pdfium/search_integration_test.go`) | automático PASS |
| AC4.1 | annotate highlight exit 0; `info --annots` lista página, tipo, quads | `TestIntegAnnotateTresTiposNoInfo` (`internal/cli/cmd_annotate_integration_test.go`) | automático PASS |
| AC4.2 | underline e note com `--text` | `TestIntegAnnotateTresTiposNoInfo` (`cmd_annotate_integration_test.go`) | automático PASS |
| AC4.3 | gravação incremental: prefixo exato e um `%%EOF` a mais | `TestIntegAnnotateGravacaoEBackup` (`cmd_annotate_integration_test.go`, assert em `anEOFs`) | automático PASS |
| AC4.4 | backup em `backups/<sha256>` com dir 0700 e arquivo 0600, HOME temporário | `TestIntegAnnotateGravacaoEBackup` (`cmd_annotate_integration_test.go`, asserts de modo 0700/0600); `TestBackupCaminhoPadraoEmHOMETemporario` (`internal/store/backup_test.go`) | automático PASS |
| AC4.5 | v13 sem `--rewrite` → exit 1 com mensagem; com `--rewrite` reescreve e cria backup | `TestIntegAnnotateVersaoAntiga` (`cmd_annotate_integration_test.go`); `TestAnnotate_V13SemRewriteRecusa` (`internal/worker/annotate_rewrite_test.go`); `TestIntegracaoAC45V13` (`internal/store/save_rewrite_integration_test.go`) | automático PASS |
| AC4.6 | assinado <1.4: `--rewrite` recusa sem `--force`; com `--force` reescreve; aviso de invalidação | `TestIntegAnnotateAssinadoV13` (`cmd_annotate_integration_test.go`); `TestAnnotate_AssinadoV13SemForceRecusa` (`worker/annotate_rewrite_test.go`); `TestAnnotateRewriteComForceAvisaAssinatura` (`internal/cli/cmd_annotate_test.go`); `TestIntegracaoAC46AssinadoV13` (`store/save_rewrite_integration_test.go`) | automático PASS |
| AC4.7 | symlink grava no alvo, symlink preservado, modo preservado | `TestIntegAnnotateSymlink` (`cmd_annotate_integration_test.go`); `TestSaveSymlinkGravaNoAlvoEPreservaModo` (`internal/store/save_test.go`) | automático PASS |
| AC4.8 | anotação lida por PDFium e por `pdfcpu annotations list` | `TestIntegInteropAnnotationsPdfiumEPdfcpu` (`internal/worker/interop_integration_test.go`) | automático PASS |
| AC4.9 | `--quads` NaN/Inf ou não múltiplo de 8, `--text` >4096, >1024 quads, fora do MediaBox → exit 2 | `TestAnnotateErroDeUsoNaoChamaSave` (tabela em `cmd_annotate_test.go`: NaN, não múltiplo de 8, >1024, >4096, fora da MediaBox); `TestParseQuads` (`internal/domain/annotation_test.go`, inclui +Inf e -Inf). `TestAnnotateInfNaoChamaSave` (`cmd_annotate_inf_test.go`, +Inf e -Inf com exit 2, Save não chamado e causa de finitude no stderr) | automático PASS |
| AC4.10 | assinado ≥1.4: annotate incremental e ByteRange íntegra | `TestIntegAnnotateAssinadoIncremental` (`cmd_annotate_integration_test.go`); `TestIntegracaoAC410AssinadoIncremental` (`store/save_rewrite_integration_test.go`) | automático PASS |
| AC4.11 | SIGKILL no worker no meio do save: sha inalterado, sem temporário; gancho só sob `integration` | `TestSaveIntegracaoWorkerMortoNoMeio` (`internal/store/save_integration_test.go`); `TestGanchoForaDaProducao` (`internal/writer/writer_integration_test.go`). Histórico: flake de temporização registrado em `docs/progress.md` (2026-12-01, T090) | automático PASS (ver flake no histórico) |
| AC4.12 | SIGTERM no annotate: sem `*.tmp`, original intacto | `TestIntegAnnotateSIGTERMNaoDeixaTmp` (`cmd_annotate_integration_test.go`); `TestSignalsIntegracaoSaveInterrompido` (`internal/store/signals_integration_test.go`) | automático PASS |
| AC4.13 | 6 saves geram 5 backups; symlink e caminho real no mesmo subdiretório | `TestIntegAnnotateSeisSavesCincoBackups` (`cmd_annotate_integration_test.go`); `TestRotacaoSeisSavesSeguidosMantemCinco` e `TestCaminhoSymlinkECaminhoRealCaemNoMesmoSubdiretorio` (`internal/store/backup_test.go`) | automático PASS |
| AC4.14 | Documento aberto enquanto há páginas carregadas | `TestDocumentoSobreviveAoFechamentoDoLeitor` (`internal/engine/pdfium/pdfium_integration_test.go`) | automático PASS |
| AC4.15 | 2º annotate igual é duplicata (exit 0, sha igual, aviso); negativos (a), (b), (c) gravam | `TestIntegAnnotateDuasVezesEhDuplicata` (`internal/store/duplicate_integration_test.go`); `TestAnnotateDuplicataAvisaSemGravar` (`cmd_annotate_test.go`); `TestIntegAnnotateDuplicataPontaAPonta` (`cmd_annotate_integration_test.go`); `TestIntegFixturesHostisGravam` (`store/duplicate_integration_test.go`, três negativos); `TestSalvarParaNaDuplicata` (`internal/ui/edicao/editor_test.go`) | automático PASS |
| AC4.16 | (a) sha mudado → exit 1; (b) 0444 → exit 1; (c) xattrs; (d) prefixo; (e) reload do núcleo | (a) `TestSaveSHADiferenteNaoGravaNada`; (b) `TestSaveSomenteLeituraRecusa`; (c) `TestSaveCopiaXattrs`; (d) `TestSaveNaoIncrementalRecusa`; (e) `TestSaveIntegracaoDoisSavesReaberturaPeloMotor`. Todos em `internal/store/save_test.go` ou `save_integration_test.go` | automático PASS |
| AC5.1 | `info --annots --json` em `annots-preview.pdf` (anotado no Preview) | `TestInfoAnnotsJSONListaAnotacao` (`cmd_unit_test.go`, fixture sintética). Falta: `testdata/annots-preview.pdf` não existe (T008) | parcial: sem o fixture do Preview (T008) |
| AC5.2 | render desenha anotações (`FPDF_RENDER_FLAG_ANNOT`); golden e negativo | `TestRenderAnotacaoMudaPixels` (`internal/engine/pdfium/pdfium_integration_test.go`, prova que anotação muda pixel). Falta: golden de `annots-preview` (T008, T027) e o negativo "sem flag reprova" não conferido | parcial |
| AC6.1 | 5 fixtures hostis: exit 1, causa, sem crash | `TestHygieneAC61FixturesHostisBinario`, `TestHygieneAC61ArquivoAcimaDe500MB` (`internal/cli/hygiene_integration_test.go`); `TestCircularPagina2DevolveMalformado` (`internal/engine/pdfium/traduzcarga_integration_test.go`); `TestRenderPaginaGiganteComDPIAltoDaUm` (`cmd_unit_test.go`); `TestPageCountRecusaMuitasPaginas` (`pdfium_integration_test.go`) | automático PASS |
| AC6.2 | wasm sem `FXJS_`, `v8`, `XFA` (exceção `LoadXFA` com prova) | `TestMotorNaoExecutaJS`, `TestWasmSemSimboloJS` (`internal/engine/pdfium/jsproof_integration_test.go`); `TestLoadXFAEhStub` (cujo arquivo não conferi; ver dúvidas) | automático PASS |
| AC6.3 | configuração de produção sem FS montado; negativo plantado | `TestConfigDeProducao` (`internal/engine/pdfium/config_default_test.go`, tag `!integration`; rodei separado, PASS); `TestIsolamentoEmProducao`, `TestIsolamentoNegativoPlantado` (`pdfium_integration_test.go`) | automático PASS |
| AC6.4 | worker pdfcpu >1 GB RSS morto; app devolve exit 1 com mensagem | `TestSupervisor_RSSEstourado` (`internal/writer/writer_integration_test.go`) prova o kill no supervisor. `TestIntegAC64RSSEstouradoDevolveExit1ComMensagem` e negativo `TestIntegAC64SemTetoReduzidoSaiZero` (`internal/cli/ac64_teto_rss_integration_test.go`): exit 1, mensagem do catálogo, original intacto, sem temporário | automático PASS |
| AC6.5 | render >5 s cancelado, exit 1; render seguinte funciona | `TestRenderEstouraPrazoEDepoisRecupera` (`pdfium_integration_test.go`); `TestRenderPesadoPassaComPrazoNormal` (mesmo arquivo) | automático PASS |
| AC6.6 | allowlist: só GoTo interno e URI permitida acionáveis; OpenAction/AA nunca abrem URI; sem processo filho | `TestLinksActionsPdf` (`pdfium_integration_test.go`, 9 links, OpenAction e AA fora); `TestDecideAction` (`internal/domain/uri_test.go`). "Nenhum processo filho": `TestAC66CaminhoDeLinkNaoCriaProcesso` (`internal/ui/sem_processo_filho_test.go`: sem `os/exec`, `syscall.ForkExec`, `os.StartProcess` em `internal/ui` e `internal/domain`; sem NSTask, posix_spawn, system( e popen( no ObjC; abrir URL por NSWorkspace) e `TestAC66VerificadorReprovaNegativosPlantados` | automático PASS |
| AC6.7 | política de URI: javascript/file/smb bloqueados; https/http/mailto liberados; case-insensitive; espaço e tab | `TestURIAllowed` (`internal/domain/uri_test.go`). Casos de espaço/tab e caixa não conferidos linha a linha por mim; cobertura extra em `FuzzURIAllowed` (`domain/fuzz_test.go`) | automático PASS |
| AC6.8 | sandbox SBPL: caso limpo sem SIGKILL; `/etc/hosts` com SIGKILL | `TestSandbox_Limpo`, `TestSandbox_ExternalRefs`, `TestSandbox_LeituraPlantada`, `TestSandbox_Escrita`, `TestSandbox_Exec`, `TestSandbox_Rede`, `TestSandbox_SandboxAusente` (`internal/writer/sandbox_integration_test.go`) | automático PASS |
| AC6.9 | `info`, `render`, `search` não alteram sha de nenhuma fixture | `TestHygieneAC69SHAInalteradoTodasFixtures`, `TestHygieneAC69NegativoUmByteAlterado` (`internal/cli/hygiene_integration_test.go`) | automático PASS |
| AC6.10 | teto de memória reduzido → exit 1 sem crash; negativo sem teto | `TestRenderTetoDeMemoriaDevolveErro`, `TestTetoDeMemoriaReduzidoDevolveErro`, `TestTetoDeMemoriaNegativoPlantado`, `TestRenderSemTetoPassaMesmoRender` (`pdfium_integration_test.go`). Prova no CLI: `TestIntegAC610TetoDeMemoriaReduzidoDevolveExit1` e negativo `TestIntegAC610SemTetoRenderSai0` (`internal/cli/ac610_teto_motor_integration_test.go`); mensagem do catálogo `engine_memory` no CLI: `TestIntegAC610TetoDeMemoriaMensagemDoCatalogo` (`internal/cli/ac610_mensagem_teto_motor_integration_test.go`) | automático PASS |
| AC6.11 | worker pdfcpu acima do timeout morto, exit 1 | `TestSupervisor_Timeout`, `TestSupervisor_KillPorTamanho` (`writer_integration_test.go`) | automático PASS |
| AC6.12 | >10.000 anotações: lista para em 10.000 com aviso; timeout de 5 s por página | `TestAnotacoesTetoAC612` (`pdfium_integration_test.go`); `TestAnnotationsTetoDe10000ComAviso` (`internal/engine/fake/fake_test.go`). Prazo por página: `TestAnnotationsEstouraPrazoDePagina` e negativo `TestAnnotationsPrazoDeProducaoPassa` (`pdfium/annotations_prazo_integration_test.go`) | automático PASS |
| AC7.1 | `doctor --json` com versões, WASM, cache, backup, 5 limites, `sandbox_exec` | `TestDoctorJSONReal` (`internal/cli/cmd_doctor_integration_test.go`); `TestDoctorTudoOK` (`cmd_doctor_test.go`) | automático PASS |
| AC7.2 | cache 0755 → doctor aponta config e comando, exit 1 | `TestDoctorCache0755Real` (`cmd_doctor_integration_test.go`); `TestDoctorCache0755` (`cmd_doctor_test.go`) | automático PASS |
| AC7.3 | HOME novo cria cache 0700 dono uid; dono alheio recusa; cache corrompido é recompilado | `TestEnsureCriaComPermissao0700`, `TestEnsureRecusaDonoDiferente` (`internal/cache/cache_integration_test.go`); `TestDoctorCacheDonoAlheio`, `TestDoctorRecuperaCacheCorrompido`, `TestDoctorRecuperacaoAvisa` (`internal/cli/cmd_doctor_test.go` e `cmd_doctor_integration_test.go`) | automático PASS |
| AC7.4 | `__worker` direto → exit 2; `\x1b` no título sanitizado; `render -x.pdf` exit 2 e `-- -x.pdf` exit 0; handshake | `TestCaminhoComTracoNoInicio` (`cmd_integration_test.go`); `TestInfoTextoSanitizaTitulo` (`cmd_unit_test.go`); `TestSanitize` (`internal/domain/sanitize_test.go`); `TestWorkerProcesso_Feliz` (`internal/worker/worker_integration_test.go`). `TestWorkerDiretoBinarioReal` (`internal/cli/worker_direto_integration_test.go`, binário real, `__worker` sem handshake sai com 2) | automático PASS |
| AC7.5 | render e annotate sem arquivo novo fora do esperado | `TestHygieneAC75RenderEAnnotateSemArquivoExtra`, `TestHygieneAC75NegativoArquivoPlantado`, `TestHygieneDiffSnapshotRegras` (`internal/cli/hygiene_integration_test.go`) | automático PASS |
| AC8.1 | abrir por diálogo nativo e por arrastar; drop pela ponte ObjC | nenhum teste automatizado. Checklist manual | manual pendente |
| AC8.2 | rolar 300 páginas sem travar; zoom Cmd+/Cmd- | nada automático para comportamento de UI. `TestAcoesDoKeymap` (`internal/ui/viewer/model_test.go`) só cobre a tabela de ações. Checklist manual | manual pendente |
| AC8.3 | arrasto seleciona texto; aplica highlight, underline ou nota | `TestSelectionDuasLinhas`, `TestSelectionTermoConhecido`, `TestTextQuadsCruzaDuasLinhas` (`internal/engine/pdfium/selection_integration_test.go`). Falta: arrasto na UI e aplicação pela UI (manual) | parcial |
| AC8.4 | Cmd+S salva; fechar com alteração pergunta antes | `TestSairPassaPeloGo` (`internal/ui/macbridge/sair_test.go`) cobre Cmd+Q. Falta: Cmd+S e pergunta ao fechar janela (manual) | parcial |
| AC8.5 | link URI pede confirmação com URL inteira; só https/http/mailto; escape de Cf e bidi; punycode; teste da função de exibição | `TestDisplayURL` (`internal/domain/uri_test.go`); `TestDecideCliqueURIPermitidaPedeConfirmacaoComURLEscapada` (`internal/ui/link_test.go`). Falta: diálogo real na UI (manual) | parcial |
| AC8.6 | `make app` gera `.app` com Info.plist de PDF; `codesign --verify`; "Abrir com" do Finder | `make app` exit 0 (codesign verify passou); `TestPlistDeclaraPDFComoEditor` (`internal/cli/app_plist_test.go`); `make app-negative` exit 0. Falta: "Abrir com" no Finder (manual) | parcial |
| AC8.7 | impressão: (a) render de impressão 300 dpi, 64 MP reduz; (b) pergunta "Salvar e imprimir"; (c) Cmd+P real | (a) `TestPrintGiganteReduzDentroDoTeto` (`internal/engine/pdfium/print_integration_test.go`); (b) `TestFluxoImprimeSalvaAntesDoPainel`, `TestFluxoImprimeCancelar`, `TestFluxoImprimeFalhaDoSaveNaoImprime`, `TestDecidePrint` (`internal/ui/imprime_test.go`). (c) manual | parcial |
| AC9.1 | pilha de desfazer/refazer: 3 anotações, desfazer 2, refazer 1 → 2; ramo apagado; save zera. Cmd+Z na UI manual | `TestEditStackCenarioAC91`, `TestEditStackPushApagaRamoDeRefazer`, `TestEditStackSavedZera` (`internal/domain/editstack_test.go`); `TestSalvarTudoZeraRefazer` (`internal/ui/edicao/editor_salvar_refazer_test.go`). Falta: atalhos Cmd+Z e Cmd+Shift+Z (manual) | parcial |
| AC9.2 | indicador `n / total`; marca de não salvo (`setDocumentEdited:`); loading >200 ms | `TestDeveMostrarCarregando`, `TestInstanteDoLimiarEAgendado` (`internal/ui/aparencia_test.go`); `TestAplicaAcaoSincronizaMarcaDeNaoSalvo` (`internal/ui/sincroniza_edicao_test.go`). Falta: indicador `n / total` e `setDocumentEdited:` na janela (manual) | parcial |
| AC9.3 | cada ação com atalho principal único; aliases declarados; sem atalho para duas ações | `TestAtalhoPrincipalDeCadaAcaoAC93`, `TestDefaultKeymapTemAsVinteECincoAcoes`, `TestValidateKeymapNegativoPlantado`, `TestEdicaoNoCampoNaoChegaAoApp` (`internal/domain/keymap_test.go` e `keymap_ac93_test.go`); `TestMenusBatemComKeymap` (`internal/ui/macbridge/itens_test.go`) | automático PASS |
| AC9.4 | painel: ordena por página, topo, x, chave, posição em /Annots; linha com página, tipo, trecho ≤80 runes sanitizado | `TestMontaPainelOrdenaPorPagina` (`internal/ui/painel_test.go`) prova ordem por página; `TestPanelExcerptCortaEmRunesComAcento`, `TestPanelLinhaComComentarioSemTrechoNaoUsaComentario`, `TestMontaPainelSemTrechoNuncaUsaComentario`. Desempate: `TestSortPanelCascata*` (`internal/domain/panel_cascata_test.go`, cada critério contra o seguinte) | automático PASS |
| AC9.5 | microcopy: sem OK/Sim/Não/Yes/No; erro com causa e próximo passo; tela vazia com texto | `TestCatalogoDeTextosValido`, `TestTelaVaziaTextoExato`, `TestValidateUITextsNegativoPlantado` (`internal/domain/strings_test.go`); `TestErroSemProximoPassoCaiNoPadrao`, `TestTelaVaziaVemDoCatalogo` (`internal/ui/window_test.go`); `TestValidateCatalogNegativoPlantado` (`internal/domain/errors_test.go`) | automático PASS |
| AC9.6 | aparência segue claro/escuro; pixels da página não mudam; reduzir movimento | `TestPaletaParaClaroEEscuro`, `TestUsaAnimacao` (`internal/ui/aparencia_test.go`). Falta: visual de claro/escuro e "Reduzir movimento" na UI (manual) | parcial |
| AC9.7 | (a) round trip de posição; arquivo 0600; sem caminho em claro; corrompido descartado → pág. 1. (b) pilha de saltos. | `TestRoundTripPreservaPosicao`, `TestArquivoTemModo0600`, `TestArquivoNaoContemCaminhoNemNome`, `TestEstadoCorrompidoDescartado`, `TestDiretorioCriadoCom0700` (`internal/readstate/state_test.go`); `TestNavStackVoltaEAvancaNaOrdem` (`internal/domain/navstack_test.go`); `TestSaltoEmpilhaEVoltaExata` (`internal/ui/leitura_test.go`) | automático PASS |
| AC9.8 | (a) texto sob quads de Seleção em basic.pdf, com quebra de linha; (b) remove C0/C1/bidi, sem texto não altera clipboard; (c) Cmd+C manual | (a) `TestSelectionDuasLinhas`, `TestSelectionTermoConhecido` (`pdfium/selection_integration_test.go`); (b) `TestTextoParaCopiar` (`internal/domain/copia_test.go`), `TestDecideCopia` (`internal/ui/copia_test.go`). Falta: (c) Cmd+C com Obsidian (manual) | parcial |

Contagem: automático PASS 48, parcial 13, manual pendente 2, não coberto 0.

## 2. Números medidos

### 2.1 `make perf` (rodado hoje)

- `make perf` exit 0 (log local da sessão, não versionado). Tempo real 10,1 s. A saída do `make` só mostra `ok` por pacote; os números não aparecem sem `-v`.
- Para ter os números, rodei o mesmo filtro com `-v`, exit 0: `go test -count=1 -v -tags integration -run Perf ./internal/cli/` (log local, não versionado; trecho abaixo). Saída medida:

```
perf_integration_test.go:231: AC1.3 mediana (5 amostras, 1 aquecimento descartado) = 94.395916ms; amostras = [95.271916ms 93.689417ms 94.7925ms 94.395916ms 93.897666ms]
perf_integration_test.go:235: AC1.4 RSS pág. 1 (pico entre as amostras) = 79.5 MiB
perf_integration_test.go:249: AC1.3 frio: mediana de 3 aberturas = 605.869416ms; amostras = [612.962209ms 605.869416ms 600.380167ms]
perf_integration_test.go:268: informativo: pico do filho com cache vazio (compilação + render) = 474.5 MiB
perf_integration_test.go:270: AC1.4 pico RSS renderizando todas as páginas (filho, 300 pág.) = 465.9 MiB
perf_integration_test.go:279: OLP_REAL_PDF não definido: RSS no PDF real fora do repo pulado
```

Leitura: quente 94 ms (teto 1 s), frio 606 ms (teto 1,5 s), RSS pág. 1 79,5 MiB (teto 250 MiB), pico 300 pág. 465,9 MiB (teto 600 MiB). Tudo medido nesta máquina, hoje, pelo `TestPerfRenderPagina1` e `TestPerfNegativoFilho`.

Observação: o pico de 300 páginas é medido num filho do teste (`cli.OpenDocument` e um engine), não no binário headless (ver `docs/progress.md`, 2026-12-01 — T043 e T045). Não é a medida literal do AC1.4.

### 2.2 Gates de tamanho e app (rodados hoje)

- `make size`: `tamanho: 33553026 bytes (limite 41943040)`, exit 0. Medido hoje.
- `make size-negative`: exit 0, reprovou com limite 1 (gate ok).
- `make app`: exit 0, `codesign --verify --strict` passou.
- `make app-negative`: exit 0, reprovou 1 byte alterado (gate ok).

### 2.3 Números já registrados em `docs/progress.md` (não medidos hoje)

| Número | Valor | Fonte |
|---|---|---|
| Binário da CLI | 32,9 MB, abaixo de 40 MB | entrada `2026-11-30 — T050` (linha 577) |
| Binário | 2.492.770 bytes | entrada `2026-11-17 — sessão 16` (linha 148). Já superado pelo binário com pdfcpu |
| Binário | 15,3 MB (limite 41,9 MB) | entrada `2026-11-29 — sessão 19` (linha 293) |
| Quente mediana / frio / RSS pág. 1 / pico 300 pág. | 96 ms / ~0,62 s / 79 MiB / ~450 MiB | entrada `2026-12-01 — T043 e T045` (linhas 701-705), medido no M5 |
| PDF real fora do repo (18 MB): pág. 1 / todas | 132 MiB / 446 MiB | entrada `2026-12-01 — T043 e T045` (linha 705) |
| Frio com 1 worker de compilação | 1,85 s; com 1,9 s no spike | entrada `2026-12-01 — T043 e T045` (linhas 706 e 719) |
| Pico oscilando sem limite macio | 410 a 660 MiB | entrada `2026-12-01 — T043 e T045` (linha 707) |
| Mediana quente e frio no run de T090 | `make integration` rodada 2 exit 0; perf 6,8 s | entrada `2026-12-01 — T090` (linha 1015) |

Os valores da linha de T045 são históricos: a medida de hoje (seção 2.1) é a referência do verify-report.

## 3. Checklist manual (humano)

Nenhum item foi marcado. Só o humano marca.

### 3.1 US8 — UI (spec: seção US8)

- [ ] AC8.1: abrir um PDF pelo diálogo nativo (Cmd+O). Depois arrastar um PDF para a janela. Os dois devem abrir o documento.
- [ ] AC8.2: rolar um documento de 300 páginas (`testdata/perf-300p.pdf`) sem travar. Testar Cmd+= e Cmd+- para zoom.
- [ ] AC8.3: arrastar sobre um trecho de texto e aplicar highlight, sublinhado e nota. Os três devem aparecer.
- [ ] AC8.4: Cmd+S salva. Com alteração não salva, fechar a janela pergunta antes.
- [ ] AC8.5: clicar num link URI pede confirmação e mostra a URL inteira. Testar um link `https`, um `http`, um `mailto`. A URL mostrada escapa o caractere U+202E (em vez de exibi-lo cru). O host aparece em punycode quando for IDN.
- [ ] AC8.6: `make app` e `codesign --verify` (já passou hoje). Depois, no Finder, clicar com o botão direito num PDF, "Abrir com", escolher OpenLitePDF.app. O documento deve abrir.
- [ ] AC8.7 (c): Cmd+P abre o painel de impressão. Imprimir ou gerar PDF do `testdata/basic.pdf`. Conferir que a página sai em branco ou inteira.

### 3.2 US9 — Ergonomia (spec: seção US9)

- [ ] AC9.1: Cmd+Z desfaz a última anotação e Cmd+Shift+Z refaz.
- [ ] AC9.2: o indicador `n / total` aparece e atualiza ao mudar de página. Marca de não salvo aparece no botão de fechar da janela após uma anotação. Indicador de carregamento aparece quando o render passa de 200 ms.
- [ ] AC9.3: testar os atalhos da tabela de ações; PgDn e Cmd++ como aliases. Nenhum atalho deve disparar duas ações.
- [ ] AC9.4: abrir o painel de anotações com um documento que tenha anotações externas. Conferir a ordem na tela (página, topo, x).
- [ ] AC9.5: a tela vazia mostra "Arraste um PDF para cá ou use Cmd+O". Nenhum botão com OK, Sim, Não, Yes ou No.
- [ ] AC9.6: mudar o sistema entre claro e escuro. A interface segue. Os pixels da página não mudam. Com "Reduzir movimento" ligado, rolagem e zoom não animam.
- [ ] AC9.7 (b): saltar por sumário, busca e link, depois Cmd+[ volta para a posição anterior.
- [ ] AC9.8 (c): selecionar um trecho e Cmd+C. Colar num Obsidian. O trecho deve aparecer com quebras de linha.

### 3.3 RSS rolando um documento grande na UI (AC1.6)

Limite do spec: RSS < 600 MB.

1. Abrir o app: `build/OpenLitePDF.app` (`make app`).
2. Abrir `testdata/perf-300p.pdf` (300 páginas).
3. Descobrir o PID: `pgrep -x OpenLitePDF` ou ver no Activity Monitor (aba Memória, coluna "Memória Real").
4. Medir RSS em KB com `ps -o rss= -p <pid>`. Dividir por 1024 para MiB.
5. Rolar do início ao fim, devagar, depois rápido. Medir a cada 30 páginas e no fim.
6. Registrar o maior valor: ______ MiB. Limite: 600 MiB.

Resultado: [ ] abaixo de 600 MiB   [ ] acima. Observação: ____

### 3.4 Impressão real e ponte Objective-C (F-02, F-06/F-07 da T091)

Origem: `docs/progress.md`, entrada `2026-12-02 — T091 (lote 1)` (F-02) e `2026-12-02 — T091 (lote 2)` (F-06/F-07, "checklist manual").

- [ ] F-02: abrir `testdata/basic.pdf`, Cmd+P, imprimir ou salvar PDF. Conferir que as páginas não saem em branco. Testar também o `testdata/perf-300p.pdf`.
- [ ] F-06/F-07: disparar um alerta com caminho hostil (nome de arquivo com caracteres de controle ou bidi) e conferir que o texto sai escapado.
- [ ] F-06/F-07: conferir os menus da ponte (Arquivo, Editar, Janela) rodando no app. Os itens devem chamar as ações certas.

### 3.5 Comparação com o Foxit (mesmos PDFs)

Preencher à mão. Medir com `ps -o rss= -p <pid>` e cronômetro. Usar os mesmos PDFs para os dois apps: `testdata/basic.pdf` e `testdata/perf-300p.pdf`.

| Medida | openlitepdf | Foxit | Observação |
|---|---|---|---|
| Abrir a frio (após reiniciar o app) | | | |
| Abrir a quente (segunda vez) | | | |
| Tempo até a primeira página visível | | | |
| Percorrer o documento inteiro: RSS máximo | | | |
| Percorrer o documento inteiro: tempo total | | | |
| RSS após fechar o documento | | | |
| RSS após fechar o app | | | |

## 4. Pendências conhecidas

Copiadas de `docs/progress.md`. Os itens em aberto estão nas entradas indicadas.

- **T008 (humano).** Criar `testdata/annots-preview.pdf` anotado no Preview.app. Pendência em todas as entradas de sessão 14 em diante, por exemplo `2026-11-17 — sessão 14` (linha 130) e `2026-11-29 — sessão 19` (linha 210). Bloqueia AC5.1, AC5.2 e o caso de integração de T090.
- **T027 (parcial, golden).** Revisão humana dos goldens. A parte de `annots-preview` depende de T008. Entrada `2026-11-17 — sessão 14` (linha 130) e entrada de T027 (commit 9544880, linha 274).
- **T090 (parcial).** `T090 segue [ ]`. Fuzz e mutantes feitos. A parte com `annots-preview.pdf` não foi feita. Entrada `2026-12-01 — T090` (linhas 983-1019). Achados abertos na mesma entrada: `edicao.Localiza` sem teste (depois fechado pelo coordenador com `TestLocalizaRecusaCliqueNaoFinito`); `renderFlags` sem fuzz; `FuzzURIAllowed` e `FuzzParseQuads` com "0/sec" em alguns segundos.
- **M9 (vivo).** Mutante sobrevivente no teto de área em `rasterValido`. A checagem de comprimento do buffer cobre o caso. Entrada `2026-12-01 — T060` (linha 936). Repetido em `2026-12-02 — T091 (lote 2)`, "Itens de lotes anteriores seguem: M9 vivo".
- **T091 lote 2, "Em aberto (não bloqueante)"**, entrada `2026-12-02 — T091 (lote 2 ...)`:
  - `PageInfo` chama `PageCount` a cada página. Decisão pendente de contrato do Engine.
  - `AbreURL` não devolve sucesso ao Go. Exige mudar `ponte_outros.go`.
  - `PATH` e `HOME` na allowlist do worker, por exigência de `TestWorkerEnv_UmSoGOMEMLIMIT`. Tirar pede sentinela humano.
  - `iokit-open` negado sem medida isolada.
  - Mutante de F-14 (teto do temporário) não rodado.
  - Gate de trava não lista `ed.Responde`. Seguro hoje, mas frágil.
  - Ramo `ErrSyncDiretorio` de `gravacao.go` sem teste unitário (também em `2026-12-02 — T091 (lote 1)`).
- **T091 lote 1, "Em aberto (próximo lote)"** (entrada `2026-12-02 — T091 (lote 1 ...)`). Itens já corrigidos no lote 2, exceto os que seguem listados acima. Achado de segunda passada F-22 (pin do wasm só com `-tags integration`) foi corrigido por `TestWasmPinSemTag`.
- **Flake de temporização.** `TestPerfRenderPagina1/AC1.3-frio` e `TestSaveIntegracaoWorkerMortoNoMeio` falharam em rodadas de `make integration` (entradas `2026-12-01 — T057` e `2026-12-01 — T090`). Hoje passaram nos runs de `make perf` e no `go test -run` deste relatório. Não rodei `make integration` inteiro.

## Dúvidas

- `make perf` não imprime os números sem `-v`. Usei o mesmo filtro com `-v` para capturá-los. A saída do `make` está no log.
- AC6.2 cita `TestLoadXFAEhStub`. Vi o nome, mas não conferi o arquivo; passou no run.
- Alguns casos listados em AC6.7 (espaço, tab, caixa) e AC9.7/AC9.4 (desempate) não foram conferidos linha a linha. Os testes passaram, mas não confirmei que cobrem esses casos exatos.
- AC4.11 e AC1.3-frio têm histórico de flake. O run de hoje passou, mas um run só não prova estabilidade.
- AC1.4 precisa do PDF real (`OLP_REAL_PDF`). Não há PDF real indicado no repo; o pico 446 MiB do T045 usou um PDF de 18 MB fora do repo.

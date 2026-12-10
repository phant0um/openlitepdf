# Relatório de verificação — OpenLitePDF v0.4 (spec 004, Barra v2)

**Data:** 2026-12-10
**Commit:** `13a0d89 fix(security): T407 review findings for annotation delete` (`git log -1 --oneline` antes do commit deste relatório)
**Máquina:** Apple Silicon, macOS (Darwin 27.2.0)
**Escopo:** T407 de `.specify/specs/004-barra-v2/tasks.md`. Todos os AC de US14 a US19 da `spec.md` (AC14.1–AC14.3, AC15.1–AC15.6, AC16.1–AC16.4, AC17.1–AC17.5, AC18.1–AC18.4, AC19.1–AC19.7). Commits da 004: `git log --oneline 4baacd5..HEAD` (11 commits).

## Resumo

- 15 AC com status "automático PASS".
- 13 AC com status "parcial".
- 1 AC com status "manual pendente" (AC16.1).
- 0 AC "não coberto".
- Gates rodados em 2026-12-10, todos com exit 0: `make lint` (0 issues), `make ci` (28 pacotes ok), `make integration` (24 pacotes ok), `go test -race ./... -count=1` (24 pacotes ok).
- Revisão de segurança T407: PASS com ressalvas depois dos fixes de 5 achados. O achado 5 (TOCTOU do cache, BAIXO) ficou aberto (seção 2.2).
- Checklist manual: 7 itens abertos, nenhum marcado pelo agente.
- Goldens e ADR 0006 Emenda 3: aguardam aprovação humana.
- Pendências que mais limitam o relatório: checklist manual visual (ícones, cores, contorno de seleção, painel, busca, Shift+Enter, Delete/Backspace); contador de busca e cor da ocorrência atual sem teste; golden do export sem revisão humana.

## Como ler a tabela

- **automático PASS:** existe teste que cobre o AC. Assume-se que passa no run de gates; a coluna "o que falta" diz o que ainda depende de rodar o gate ou de revisão humana.
- **parcial:** o teste cobre parte do AC. A coluna evidência diz o que falta.
- **manual pendente:** item visual ou de UI que só humano verifica (ver seção 3). Os testes listados cobrem a lógica, não tornam o AC PASS.
- **não coberto:** nenhum teste encontrado para o AC.
- Nomes de teste conferidos com `grep` no código (`^func NOME(`). Os arquivos estão entre parênteses.
- Verificação feita pelo agente no app com cópia de PDF real está em 2.3 e na seção 3. Não conta como checklist humano.

## 1. Tabela por AC

| AC | Resumo | Evidência | Status |
|---|---|---|---|
| AC14.1 | `anotacoes.Monta` descarta `Popup` e `Link` | `TestMontaRealcePopupLinkVirouUmaLinha`, `TestMontaLinkSozinhoNaoVira` (`internal/anotacoes/filtro_test.go`). Commit 4fdbb4c (T401) | automático PASS |
| AC14.2 | export usa a mesma lista e perde as mesmas linhas; golden muda | Export chama `anotacoes.Linhas` (`internal/cli/cmd_export.go`, linha 82), então herda o filtro. Falta: teste de export que prove a ausência de Popup e Link; golden `export-annots.md` pendente revisão humana | parcial |
| AC14.3 | `MaxAnnotsListed` conta só as linhas que ficam | `TestMontaTetoConsomeSoLinhasQueFicam`, `TestLinhasTetoContaSoLinhasQueFicam` (`internal/anotacoes/filtro_test.go`) | automático PASS |
| AC15.1 | contador `i / n`, botões Anterior e Próxima, `0 / 0` e botões desabilitados sem resultado | `TestAcoesDeBuscaHabilitamComDocumento` (`internal/ui/busca_navegacao_test.go`) cobre só a habilitação dos botões. Falta: teste do texto do contador `i / n` e do `0 / 0` | parcial |
| AC15.2 | Enter avança, Shift+Enter volta, termo novo refaz a busca | `TestDecideEnterTresCasos`, `TestDecideEnterIgnoraEspacoDasBordas` (`internal/ui/busca/enter_test.go`). Commit f46ed2c (T402) | automático PASS |
| AC15.3 | Visualizar ganha "Próxima ocorrência" (Cmd+G) e "Ocorrência anterior" (Cmd+Shift+G) | `TestMenuVisualizarTemProximaEAnterior` (`internal/ui/macbridge/itens_busca_test.go`); `TestMenusBatemComKeymap` (`internal/ui/macbridge/itens_test.go`) | automático PASS |
| AC15.4 | salto põe a ocorrência na vista; sem movimento se já está visível | `TestDeslocamentoParaVerTresCasos`, `TestDeslocamentoParaVerBordaCabe`, `TestDeslocamentoParaVerSemAltura` (`internal/ui/viewer/vista_test.go`) | automático PASS |
| AC15.5 | ocorrência atual com cor diferente das outras | `TestFormasDaBuscaEstiloDaAtual` (`internal/ui/edicao/busca_desenho_test.go`): a atual recebe `EstiloBuscaAtual` e as outras `EstiloBusca`. Falta: o teste prova estilo diferente, não cor diferente na tela; conferência visual | parcial |
| AC15.6 | Próxima depois da última volta à primeira; Anterior depois da primeira vai à última | `TestProximaDaUltimaVoltaPrimeira`, `TestAnteriorDaPrimeiraVaiUltima` (`internal/ui/busca/volta_circular_test.go`) | automático PASS |
| AC16.1 | cada botão mostra ícone no lugar do texto; dica mantém nome e atalho | `TestTodoItemDaBarraTemIcone` (`internal/ui/barra_icones_test.go`) prova que todo item tem ícone, não o resultado visual. Commit 995d044 (T403). Falta: conferir no app | manual pendente |
| AC16.2 | ícones Material Symbols em IconVG, copiados como dado para `internal/ui/icones`, com aviso Apache 2.0; sem módulo novo no `go.mod` | `TestTodoIconeDoPacoteDecodifica` (`internal/ui/barra_icones_test.go`) prova decodificação. Licença em `internal/ui/icones/LICENSE`. Nenhum teste confere o `go.mod` | parcial |
| AC16.3 | todo item de `domain.ToolbarItems` tem ícone; todo ícone decodifica; negativo plantado reprova | `TestTodoItemDaBarraTemIcone`, `TestTodoIconeDoPacoteDecodifica` (`internal/ui/barra_icones_test.go`). Falta: negativo plantado (item sem ícone reprova) não encontrado | parcial |
| AC16.4 | indicadores `P / N` e `Z%` continuam texto | `TestFormataIndicadorPagina`, `TestFormataZoom` (`internal/domain/toolbar_test.go`) | automático PASS |
| AC17.1 | quatro cores em `domain` como dado; teste confere as quatro | `TestCoresDestaqueQuatroValores` (`internal/domain/cor_destaque_test.go`). Commit 3ef6f43 (T405) | automático PASS |
| AC17.2 | quatro amostras ao lado de Destacar; clique escolhe a cor e a ferramenta; amostra escolhida fica marcada | `TestCliqueNaAmostraEscolheCorEDestaca` (`internal/ui/barra_amostras_clique_test.go`). Falta: marca visual da amostra escolhida | parcial |
| AC17.3 | cor vale até trocar, dentro da sessão; padrão amarelo | `TestCorPadraoEAmarelaAntesDeEscolher` (`internal/ui/barra_amostras_clique_test.go`) cobre o padrão. Falta: teste de que a escolha dura a sessão | parcial |
| AC17.4 | worker grava `/C` com a cor da Anotação pendente | `TestAnnotate_RealceVerdeGravaCorVerde`, `TestAnnotate_RealceSemCorGravaAmarelo` (`internal/worker/annotate_cor_test.go`); `TestPedidoLevaACorDoRealce` (`internal/ui/gravacao/cor_pedido_test.go`) | automático PASS |
| AC17.5 | Sublinhar continua com uma cor | `TestAnnotate_CorEmSublinhadoReprova` (`internal/worker/annotate_cor_test.go`) | automático PASS |
| AC18.1 | botão na barra e item Visualizar > "Painel de Anotações" alternam o painel; Cmd+Option+A | `TestTogglePanelResolveCmdOptionA`, `TestTogglePanelNomeEAtalhoDeMenu` (`internal/domain/keymap_painel_test.go`); `TestAlternaPainelInverte` (`internal/ui/painel_visivel_test.go`). Falta: teste do botão na barra. Commit 4b4e4c3 (T404) | parcial |
| AC18.2 | painel escondido: Página ocupa a largura toda | `TestColunaPainelEscondidoNaoOcupaLargura` (`internal/ui/painel_visivel_test.go`) | automático PASS |
| AC18.3 | estado vale na sessão; ao abrir o painel aparece | `TestAlternaPainelInverte` cobre a troca. Falta: teste de que o estado dura a sessão e de que o painel abre visível | parcial |
| AC18.4 | teste: largura da Página é a largura da janela com painel escondido | `TestColunaPainelEscondidoNaoOcupaLargura` (`internal/ui/painel_visivel_test.go`) | automático PASS |
| AC19.1 | botão Selecionar = ferramenta da tecla Escape; arrastar seleciona texto; Cmd+C copia | Nenhum teste do botão. Copiar já existia (`copia.go`). Falta: teste do botão e conferir no app | parcial |
| AC19.2 | clicar sobre marcação com Selecionar seleciona a Anotação; contorno e linha do painel; clique fora tira a seleção | `TestAcertoGravadoClique`, `TestAcertoGravadoIgnoraSubtipoNaoSelecionavel` (`internal/ui/seleciona_anotacao_test.go`); `TestAcertoGravadoSoSelecionaExcluivel` (`internal/ui/seleciona_excluivel_test.go`). Commit e217491 (T406 fase B). Falta: teste do contorno, da linha marcada no painel e do clique fora | parcial |
| AC19.3 | Delete ou Backspace exclui a Anotação selecionada; Editar > "Excluir Anotação" faz o mesmo | `TestTeclaSemCmdChegaAoKeymap` (`internal/ui/teclado_foco_test.go`); `TestEditorExclui_DesfazRefaz` (`internal/ui/edicao/editor_exclusao_test.go`); `TestMenusBatemComKeymap` (`internal/ui/macbridge/itens_test.go`). Commit c157cee. Falta: teste da tecla Delete. Backspace confirmado no app pelo usuário | parcial |
| AC19.4 | exclusão pendente entra na pilha de desfazer; Cmd+Z desfaz; arquivo muda só ao salvar | `TestEditorExclui_DesfazRefaz` (`internal/ui/edicao/editor_exclusao_test.go`); `TestExclusaoPendente` (`internal/ui/seleciona_excluivel_test.go`); `TestEditorSalvar_MandaPedidoDeExclusao` (`internal/ui/edicao/editor_exclusao_test.go`) | automático PASS |
| AC19.5 | ao salvar, worker remove Anotação e Popup filho; outras Anotações iguais; negativo plantado reprova | `TestExcluir_RemoveAnotacaoEPopup`, `TestExcluir_Removidas` (`internal/worker/excluir_test.go`); `TestVerifica_ExclusaoComPopupDeltaDois`, `TestVerifica_DeltaFixoMenosUmReprova` (`internal/store/verify_exclusao_test.go`). Commit 32c9d0b (T406 fase A) | automático PASS |
| AC19.6 | Anotação achada pela chave canônica, não pelo índice | `TestExcluir_ChaveSemCorrespondencia`, `TestExcluir_ChaveAmbiguaNaoExclui`, `TestExcluir_AchaPorCamposComNMDeOutroApp` (`internal/worker/excluir_test.go`). Falta: teste em que o índice muda porque outra Anotação saiu antes | parcial |
| AC19.7 | excluir a Anotação pendente tira ela da lista de pendentes | `TestEditorRemovePendente_CriacaoSaiDaLista` (`internal/ui/edicao/editor_exclusao_test.go`); `TestExcluiPendenteTiraDaFilaEDesfazRestaura` (`internal/ui/seleciona_anotacao_test.go`) | automático PASS |

Contagem: automático PASS 15, parcial 13, manual pendente 1, não coberto 0.

## 2. Números medidos

### 2.1 Gates (2026-12-10, depois dos fixes da T407)

| Comando | Exit | Resultado |
|---|---|---|
| `make lint` | 0 | `golangci-lint run ./...`: 0 issues |
| `make ci` | 0 | 28 pacotes `ok`, 0 FAIL |
| `make integration` | 0 | 24 pacotes `ok`, 0 FAIL (`internal/cli` 99,2 s; `internal/ui/render` 92,4 s; `internal/engine/pdfium` 31,1 s). `internal/writer`, `internal/worker` e `internal/store` rodados de novo com `-count=1`, porque o writer veio do cache e executa o worker alterado: ok em 63,6 s, 22,7 s e 39,0 s |
| `go test -race ./... -count=1` | 0 | 24 pacotes `ok`, 0 FAIL |

### 2.2 Achados da revisão de segurança

Revisão do shield sobre `4baacd5..c157cee`. A primeira passada deu FAIL, com 3 achados médios bloqueantes. A segunda passada, sobre os fixes, deu **PASS com ressalvas**. Toda a revisão foi leitura estática: o shield não rodou testes. Cada fix tem um teste novo, e o Nexus confirmou com mutante que esse teste reprova sem o fix.

| # | Severidade | Achado | Correção | Teste (mutante reprova) |
|---|---|---|---|---|
| 1 | MÉDIO | A exclusão era conferida só pela contagem. Um temporário que tirasse a anotação errada e declarasse 1 removida passava | `verificaChavesExclusao` (`internal/store/verify.go`) compara o multiconjunto de chaves canônicas do original e do temporário. A chave pedida vem do pedido, não do worker. Só pode sair a pedida, mais no máximo um Popup | `TestVerificaExclusaoRemoveAnotacaoErradaRecusa`, `TestVerificaExclusaoRemoveAnotacaoCertaPassa`, `TestVerificaExclusaoComPopupJuntoPassa` (`internal/store/verify_chaves_exclusao_test.go`) |
| 2 | MÉDIO | `popupDaAnotacao` conferia só o `/Parent`. Um `/Popup` hostil apontando para outro realce levava esse realce junto | Passa a exigir `/Subtype /Popup` (`internal/worker/excluir.go`) | `TestPopupDaAnotacao_RealceNaoEPopup`, `TestPopupDaAnotacao_PopupDeVerdadeSai` (`internal/worker/excluir_popup_subtipo_test.go`) |
| 3 | MÉDIO/BAIXO | Um Popup fora de `/Annots` fazia o pdfcpu cair no fallback por `/NM` numérico, que podia remover outra anotação | O Popup só entra na remoção se está em `/Annots` (`emAnnots`). O comentário enganoso também foi corrigido | `TestExcluir_PopupForaDeAnnotsNaoAcertaOutraAnotacao` (`internal/worker/excluir_popup_fora_annots_test.go`) |
| 4 | BAIXO | Uma anotação oculta sobreposta ganhava o clique de seleção | `acertoGravado` pula as bandeiras Hidden, Invisible e NoView (`internal/ui/seleciona_anotacao.go`) | `TestAcertoGravadoIgnoraOcultaSobreposta` (`internal/ui/seleciona_oculta_test.go`) |
| 5 | BAIXO | TOCTOU no render: o `cache.Put` roda fora de `r.mu` depois da checagem de versão. Uma imagem velha pode entrar no cache logo após `Esconde` | **Aberto.** Afeta só a tela, até o próximo `Clear`. Ver seção 4 | — |
| 6 | BAIXO | Um panic no render pulava a restauração da bandeira Hidden, e a impressão usa o mesmo motor | `comRestauro` restaura em `defer` (`internal/engine/pdfium/pdfium.go`) | `TestComRestauroRodaNoPanic`, `TestComRestauroJuntaErros` (`internal/engine/pdfium/com_restauro_test.go`) |

Sem achado, ou só INFO:
- O perfil SBPL não tem injeção de caminho, e a leitura de descoberta do bundle é só de listagem.
- Os ícones vêm do `x/exp/shiny` materialdesign, Apache-2.0, a mesma licença do projeto. `LICENSE` copiado.
- `exportmd` escapa o texto.
- `deltaEsperado` limita a contagem a 1..2.
- `/Annots` duplicado é recusado como ambíguo.

Resíduos aceitos:
- **BAIXO.** A conferência aceita a saída de um Popup qualquer, sem casar com o pai, porque o engine não expõe `/Parent`.
- **INFO.** A conferência não cobre `/F`, cor nem aparência das anotações que ficam, nem outras páginas. Já era assim antes da 004.
- **INFO.** A seleção não filtra marca transparente (CA=0).
- **INFO.** O worker não tem `recover`: um panic sai com exit 2, rotulado como handshake recusado. Falha fechada, mas a mensagem engana.

### 2.3 Não medido

- Verificado pelo agente no app com cópia de PDF real (2026-12-10 e 12-09). Não conta como checklist humano:
  - Botão Selecionar e clique selecionam: contorno azul e linha do painel.
  - Editar > Excluir Anotação remove da página e do painel. Desfazer restaura.
  - Salvar grava 34 → 33 Highlight e 34 → 33 Popup. Os bytes originais ficam intactos como prefixo.
  - Backspace apaga a marca selecionada. Confirmado pelo usuário após o fix c157cee.
- Render real das cores e dos ícones no app: não medido pelo agente.
- Contador `i / n` e cor da ocorrência atual: não medidos.
- Impressão: não medida. Print não passa Esconder, então a exclusão pendente aparece na impressão.
- Atalhos sem Cmd no teclado: não medidos (ver seção 4).

## 3. Checklist manual (humano)

Itens visuais da 004 que só o Michel verifica no app. Nenhum está marcado como PASS.

- [ ] **AC16.1, AC16.2:** os botões da barra mostram ícones legíveis, sem texto, e a dica mostra o nome e o atalho.
- [ ] **AC17.2:** as quatro amostras de cor aparecem ao lado de Destacar, com as cores certas, e a amostra escolhida fica marcada.
- [ ] **AC19.2:** com Selecionar, clicar numa marcação mostra contorno e marca a linha do painel. Clique fora tira a seleção.
- [ ] **AC18.1, AC18.2:** o painel recolhe e reabre pelo botão, e a Página ocupa a largura toda com o painel escondido.
- [ ] **AC15.1, AC15.5:** a busca mostra `i / n`, os botões Anterior e Próxima funcionam, e a ocorrência atual tem cor diferente.
- [ ] **AC15.2:** Enter vai à próxima ocorrência e Shift+Enter vai à anterior no app.
- [ ] **AC19.3:** Delete e Backspace excluem a Anotação selecionada no app. Backspace já foi confirmado pelo usuário; Delete falta.

Pendente de revisão humana, fora do checklist acima:

- **Goldens:** aprovar ou reprovar `testdata/golden/export-annots.md` (AC14.2). Até lá, está **pendente revisão humana**.
- **ADR 0006 Emenda 3:** aguarda aprovação humana.

## 4. Pendências conhecidas

- **Impressão não esconde exclusão pendente.** Print não passa Esconder.
- **Popup órfão no arquivo.** Com salvamento incremental, o objeto Popup de uma Anotação excluída pode ficar no arquivo. Fica inalcançável, mas não some.
- **Popup de terceiro.** Um Popup de outro app com `/Open true` pode continuar visível. [hyp] Não testado.
- **Fake engine.** O engine falso não honra Esconder. Os testes de exclusão no fake não provam esse caminho.
- **Descarte por `versao` no render.** O caminho de descarte por `versao` não tem teste.
- **Atalhos sem Cmd.** Corrigido depois deste relatório, em a00e08a. A UI traduz o nome-símbolo do Gio ("→", "⇱", "⎋") para o nome do keymap ("Right", "Home", "Escape"). O filtro da janela também passou a aceitar modificadores, e Cmd+↑ e Cmd+↓ chegam ao keymap. Teste: `TestTeclaEspecialDoGioChegaAoKeymap` (`internal/ui/teclado_setas_test.go`). Michel confirmou no app que setas, Home, End, PageUp/PageDown e Escape funcionam e que Cmd+O abre um diálogo só.
- **TOCTOU do cache (achado 5 da T407).** Em `internal/ui/render/render.go`, o `cache.Put` roda fora de `r.mu`, depois da checagem de `versao`. Uma imagem velha pode entrar no cache logo após `Esconde` e mostrar uma marca já excluída até o próximo `Clear`. Afeta só a tela. Fix: fazer o Put sob a trava, com nova checagem, ou pôr a versão na chave do cache.
- **Resíduos da revisão.** Ver seção 2.2: Popup removido sem casar com o pai, `/F` e cor das anotações que ficam não conferidos, marca transparente selecionável, worker sem `recover`.
- **ADR 0006 Emenda 3.** O código já está commitado (ce031a6). A emenda ainda aguarda aprovação humana.
- **Goldens e checklist manual.** Nenhum golden aprovado por humano. Nenhum item do checklist da seção 3 marcado.

## Desvios declarados

- **Fix fora das tasks: teclado.** O Backspace não apagava a marca selecionada no app. Causa: a tag da janela não registrava `key.FocusFilter`, e o Gio tira o foco, a cada quadro, de quem não se declara focável. Com isso, nenhuma tecla sem Cmd chegava ao keymap (Backspace, Delete, H, U, N). Corrigido em c157cee, com `TestTeclaSemCmdChegaAoKeymap` (`internal/ui/teclado_foco_test.go`), que reprova sem o fix. Michel confirmou no app que o Backspace apaga.
- **Fixes da revisão de segurança dentro da T407.** Os achados 1 a 4 e 6 foram corrigidos na própria T407, como os da T114 na v0.2.

## Dúvidas

- **AC15.5:** `TestFormasDaBuscaEstiloDaAtual` prova que a atual tem estilo próprio. Que esse estilo vira cor diferente na tela só a conferência visual mostra.
- **AC14.2:** o export herda o filtro de `anotacoes.Linhas`, mas não achei teste de export que prove a ausência de Popup e Link. Confirmar com o golden.
- **AC16.3:** o teste de ícones não tem o negativo plantado que a spec pede. Confirmar.
- **AC19.6:** não achei teste em que o índice muda. Confirmar se a chave basta para a prova.
- **AC15.4:** `TestRolagemParaTrechoUsaTopoDaPagina` tem nome que lembra o comportamento antigo. Li só o nome; o corpo não foi lido.
- **AC18.2 e AC18.4:** os dois ACs apontam para o mesmo teste. Confirmar se o teste cobre a largura da área da Página e não só a coluna do painel.
- **Nomes de teste:** conferidos com `grep '^func NOME('`. Não li o corpo de todos os testes; a cobertura real de cada AC depende de rodar o gate.

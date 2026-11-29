# Constitution — OpenLitePDF

Estas regras valem para toda feature. Mudar este arquivo exige issue própria, nunca dentro de uma feature.

## 1. Escopo

- OpenLitePDF abre, lê e anota um Documento PDF local por vez, e grava a Anotação no próprio arquivo.
- O que fica fora da v0.1: edição de conteúdo, assinatura, formulário e Export entram na v0.2. O Módulo IA entra na v0.3. Conversão externa (ex.: LibreOffice) entra só na v0.2, como opcional.
- A v0.1 grava só no arquivo aberto, nos temporários, no backup, no cache de compilação do motor em `~/Library/Caches/OpenLitePDF/wazero` (diretório 0700) e, só pela UI, no estado de leitura (§5). Da v0.2 em diante, o Export grava só no caminho escolhido no diálogo de salvar. O conversor externo é opcional e só é chamado se já estiver instalado.

## 2. Código

- Go, stdlib primeiro. Toda dependência externa precisa de justificativa escrita no `plan.md` da feature.
- Motor de render e extração: PDFium via `github.com/klippa-app/go-pdfium` (MIT). Gravação de Anotação: `github.com/pdfcpu/pdfcpu` (Apache-2.0).
- Licenças permissivas (MIT, BSD, Apache-2.0). AGPL e GPL proibidas.
- Trabalho pesado de PDF fica no motor; OpenLitePDF orquestra, não reimplementa parser.
- Cada dependência externa fica atrás de uma interface pequena. O domínio não faz I/O. Lint de imports (depguard) reprova import de I/O no domínio.
- Erros carregam contexto. Sem `panic` não tratado fora do ponto de entrada.
- Formatter, vet e lint limpos antes de commit.

## 3. Segurança (modelo de ameaça curto)

- Entrada não confiável:
  - arquivo PDF, malformado ou malicioso. Ele chega aos dois parsers: PDFium e pdfcpu;
  - texto extraído do PDF;
  - resposta do LLM (v0.3).
  Limites iniciais, calibrados no spike F3:
  - arquivo: 500 MB;
  - páginas: 10.000;
  - render: 64 MP por Página;
  - timeout: 5 s por Página;
  - memória do motor: 1 GB.
  Cada limite tem fixture de negativo plantado: bomba de compressão, referência circular, página gigante, arquivo de mais de 500 MB (gerado no teste, não versionado) e PDF com mais de 10.000 páginas.
- pdfcpu roda num subprocesso worker do próprio binário, com GOMEMLIMIT e kill no timeout. Crash do worker vira erro mostrado ao usuário. Fixture de referência circular prova que o app sobrevive. GOMEMLIMIT é limite mole; o pai mede o RSS do worker e mata acima de 1 GB. A fixture da bomba de compressão prova o kill. O worker grava só o temporário; o rename é feito pelo pai. O worker usa `model.ConfigPath = "disable"` (senão o pdfcpu grava `~/Library/Application Support/pdfcpu/config.yml`). O teto de RSS tem folga de 15% (amostragem de 10 ms ultrapassa o teto).
  - Motivo: `recover` não pega erro fatal do runtime, e GOMEMLIMIT vale para o processo inteiro. Por isso o isolamento é por processo, não por `recover`.
- JavaScript, XFA e ações de formulário nunca rodam. O build WASM (`pdfium.wasm`) do go-pdfium sem V8/XFA [verificar no spike F3]; o teste com `/JS` é a prova.
- Ações Launch, GoToR e ImportData são ignoradas.
- Link URI só abre com clique e confirmação que mostra a URL inteira. Esquemas aceitos: `https`, `http`, `mailto`.
- Anexos nunca são abertos nem executados. Salvar anexo exige ação explícita. Arquivo salvo recebe atributo `com.apple.quarantine`.
- Referências externas (arquivo remoto, fonte externa, URL) nunca são resolvidas.
- Isolamento do motor: PDFium roda em WebAssembly (wazero) via go-pdfium, nunca cgo in-process. Fato verificado: o modo WASM expõe o disco inteiro por padrão.
  - Regra: nenhum diretório montado no wazero; o Documento entra por `io.ReadSeeker`. Teste plantado: configuração do motor com FS montado reprova. Também: teto de memória; `WithCloseOnContextDone`.
  - Plano B: cgo multi-threaded em subprocesso.
  - Ver docs/adr/0001-isolamento-motor-wasm.md (aceito, revisão no spike F3).
- Texto do PDF enviado ao LLM é dado, nunca instrução.
- A IA não tem tools nem efeitos. Só devolve texto, exibido na tela.
  - Na v0.3, a resposta é texto puro, sem markdown nem links.
  - Citação só fica clicável depois de validada contra Página existente no Documento.
- Ollama só em 127.0.0.1. Nunca host remoto sem opt-in explícito.
- Conversor externo (v0.2) é opcional e só roda se já estiver instalado.
  - Caminhos sempre absolutos. O binário é resolvido por caminho absoluto.
  - Argumentos em lista. Nunca `sh -c`, nunca interpolação em string de shell.
  - LibreOffice roda com `--headless --norestore`, perfil temporário próprio (`-env:UserInstallation`), macros desligadas e timeout.
- Segredo: nenhum na v0.1. A chave privada da assinatura v0.2 [ABERTO: decisão humana na spec da v0.2]. Proposta: Keychain com acesso restrito ao app; arquivo 0600 proibido; PKCS#12 só para importar, sem persistir em disco.
- Nenhum segredo em log, saída ou mensagem de erro.
- Todo artefato baixado é verificado por SHA-256 antes do uso.
- gitleaks (`--redact`) no pre-commit e no CI desde o primeiro commit.

## 4. Testes

- Testes rodam offline e sem dependência externa, com fakes das interfaces.
- Teste primeiro (red → green → refactor) em cada seam.
- Integração real com o motor PDFium atrás de build tag `integration`, fora da suíte padrão.
- Todo gate novo prova que reprova um negativo plantado.

## 5. Arquivos e estado

- Escrita atômica de Anotação: temporário no mesmo diretório e depois rename.
- Symlink é resolvido antes de salvar. O modo do arquivo é preservado.
- Gravação é atualização incremental quando possível, para não invalidar assinatura existente. Se não der e o Documento tiver assinatura, avisar que ela será invalidada e exigir confirmação.
- Backup: antes do primeiro save da sessão, o original vai para `~/Library/Application Support/OpenLitePDF/backups/<sha256-do-caminho>/<timestamp>.pdf`, em subdiretório pelo hash do caminho canônico. Diretório 0700, arquivo 0600. Ficam os últimos 5 por subdiretório.
- Temporários removidos no fim e em SIGINT/SIGTERM.
- Estado de leitura (só UI): `~/Library/Application Support/OpenLitePDF/state.json`, arquivo 0600, escrita atômica. Guarda Página, rolagem e zoom por sha256 do caminho canônico; nunca o caminho em claro nem conteúdo do Documento. Arquivo corrompido é descartado e o Documento abre na Página 1. A CLI headless não lê nem grava esse arquivo. Emenda aprovada por Michel em 2026-11-18.
- Idempotência por Documento e Página: gravar a mesma Anotação duas vezes não duplica marca [ABERTO: decidir no plan.md da feature de Anotação].

## 6. UX do app

- App desktop. Modo headless de verificação conforme `docs/adr/0002-modo-headless.md`. Interface em Gio com ponte Objective-C para drop e menu nativo. Ver docs/adr/0003-ui-gio-ponte-objc.md.
- Abrir Documento por menu ou arrastar o arquivo para a janela.
- Ações visíveis: navegar páginas, buscar texto, copiar Seleção, highlight, nota, sublinhado, salvar e imprimir. Impressão rasteriza pelo motor WASM, nunca por parser nativo (ADR 0008).
- Erro de arquivo mostra a causa e o próximo passo, em texto simples. Nunca some em silêncio. Teste provoca erro e verifica a mensagem exibida.
- Nenhuma ação grava no arquivo sem ação explícita do usuário.
- Módulo IA, quando existir, é opt-in e mostra o que foi enviado ao modelo.

## 7. Performance

- Critério "leve", máquina de referência MacBook arm64 com 24 GB:
  - binário menor que 40 MB;
  - abrir PDF de 300 páginas em menos de 1 s com cache de compilação quente (primeira abertura a frio < 1,5 s), medido por `go test -tags integration -run Perf` com fixture de 300 páginas versionado no repo;
  - RSS menor que 250 MB ao abrir e renderizar a página 1; pico menor que 600 MB rolando o documento inteiro. Ver docs/adr/0004-motor-wasm-meta-rss.md.
- Módulo IA é medido à parte. Processo Ollama não conta.

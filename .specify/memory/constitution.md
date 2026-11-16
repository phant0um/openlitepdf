# Constitution — OpenLitePDF

Estas regras valem para toda feature. Mudar este arquivo exige issue própria, nunca dentro de uma feature.

## 1. Escopo

- OpenLitePDF abre, lê e anota um Documento PDF local por vez, e grava a Anotação no próprio arquivo.
- O que fica fora: edição de conteúdo, assinatura, formulário e Export entram só nas versões v0.2 e v0.3. Conversão de formato externa (ex.: LibreOffice) fica fora do app.
- OpenLitePDF nunca grava fora do arquivo aberto e de seus arquivos temporários e de backup [ABERTO: local e política exata de backup].

## 2. Código

- Go, stdlib primeiro. Toda dependência externa precisa de justificativa escrita no `plan.md` da feature.
- Motor de render e extração: PDFium via `github.com/klippa-app/go-pdfium`. Gravação de Anotação: `github.com/pdfcpu/pdfcpu`. Ambas Apache-2.0 ou BSD. AGPL proibida.
- Trabalho pesado de PDF fica no motor; OpenLitePDF orquestra, não reimplementa parser.
- Cada dependência externa fica atrás de uma interface pequena. O domínio não faz I/O.
- Erros carregam contexto. Sem `panic` não tratado fora do ponto de entrada.
- Formatter, vet e lint limpos antes de commit.

## 3. Segurança (modelo de ameaça curto)

- Entrada não confiável:
  - arquivo PDF, malformado ou malicioso. O parser do motor roda sobre ele;
  - texto extraído do PDF;
  - resposta do LLM (v0.3).
  Validação: [ABERTO: limites de tamanho e de página, e isolamento do parser].
- Texto do PDF enviado ao LLM é dado, nunca instrução.
- A IA não tem tools nem efeitos. Só devolve texto, exibido na tela.
- Ollama só em 127.0.0.1. Nunca host remoto sem opt-in explícito.
- Conversor externo (v0.2) é chamado com argumentos em lista. Nunca `sh -c`, nunca interpolação em string de shell.
- Segredo: nenhum na v0.1. A assinatura digital da v0.2 traz chave privada [ABERTO: onde guardar, ex. arquivo 0600 ou Keychain].
- Nenhum segredo em log, saída ou mensagem de erro.
- Todo artefato baixado é verificado por SHA-256 antes do uso.
- gitleaks (`--redact`) no pre-commit e no CI desde o primeiro commit.

## 4. Testes

- Testes rodam offline e sem dependência externa, com fakes das interfaces.
- Teste primeiro (red → green → refactor) em cada seam.
- Integração real com o motor PDFium atrás de build tag `integration`, fora da suíte padrão.
- Todo gate novo prova que reprova um negativo plantado.

## 5. Arquivos e estado

- Escrita atômica de Anotação: temporário no mesmo diretório e depois rename. O original nunca é sobrescrito sem backup ou confirmação [ABERTO: política exata].
- Temporários removidos no fim e em SIGINT/SIGTERM.
- Idempotência por Documento e Página: gravar a mesma Anotação duas vezes não duplica marca [ABERTO: chave exata].

## 6. UX do app

- App desktop, não CLI. Interface nativa a ser definida na F3 (Gio ou Fyne) [ABERTO].
- Abrir Documento por menu ou arrastar o arquivo para a janela.
- Ações visíveis: navegar páginas, buscar texto, highlight, nota, sublinhado e salvar.
- Erro de arquivo mostra a causa e o próximo passo, em texto simples. Nunca some em silêncio.
- Nenhuma ação grava no arquivo sem ação explícita do usuário.
- Módulo IA, quando existir, é opt-in e mostra o que foi enviado ao modelo.

## 7. Performance

- Critério "leve", máquina de referência MacBook arm64 com 24 GB:
  - binário menor que 40 MB;
  - abrir PDF de 300 páginas em menos de 1 s;
  - RSS menor que 150 MB.
- Módulo IA é medido à parte. Processo Ollama não conta.

# OpenLitePDF

Leitor e anotador de PDF para macOS, escrito em Go. Uma alternativa leve ao Foxit e ao Adobe
Reader: abre rápido, ocupa pouca memória e grava as Anotações no próprio PDF.

> **Estado:** pré-release, uso pessoal. Só macOS em Apple Silicon (arm64). O app é assinado
> ad-hoc, sem notarização: o Gatekeeper pede confirmação na primeira abertura.

## O que faz

- Lê e navega o PDF, com volta após salto de link ou de busca.
- Busca texto sem diferenciar caixa, acento, aspas tipográficas nem hífen de fim de linha
  ("acao" acha "ação"). O painel à esquerda lista as ocorrências com o texto em volta.
- Marca-texto, sublinhado e nota, gravados no próprio PDF. Seleção e exclusão de Anotação na tela.
- Copia a Seleção (Cmd+C) ou como citação Markdown com a Página (Cmd+Shift+C), no formato
  simples ou como wikilink do Obsidian.
- Exporta as Anotações para Markdown.
- Imprime (Cmd+P).
- Lembra a Página, a rolagem e o zoom de cada Documento.

## Segurança

O PDF é tratado como entrada hostil.

- O motor (PDFium) roda compilado para WASM dentro do [wazero](https://wazero.io), sem cgo e sem
  acesso ao disco. O Documento entra por um `io.ReadSeeker`.
- JavaScript, XFA e ações de formulário nunca rodam. Launch, GoToR e ImportData são ignorados.
  Link externo só abre com clique e confirmação.
- A gravação de Anotação roda num subprocesso com limite de memória e de tempo. Ela é atômica
  (arquivo temporário e rename), e o original vai para backup antes do primeiro save da sessão.
- Limites: 500 MB por arquivo, 10.000 Páginas, 64 MP por render e 1 GB de memória do motor.

O modelo de ameaça completo está em [`CONTEXT.md`](CONTEXT.md) e nos ADRs em
[`docs/adr/`](docs/adr/).

## Compilar

Requisitos: macOS arm64, Go 1.26 e as ferramentas de linha de comando do Xcode (para a ponte
Objective-C e o `codesign`).

```bash
make app
```

```bash
open build/OpenLitePDF.app
```

Só o binário, sem o bundle:

```bash
make build
```

## Linha de comando

Sem argumentos, o binário abre a interface. Com um comando, roda sem janela:

```bash
bin/openlitepdf --help
```

| Comando | O que faz |
|---|---|
| `info` | número de Páginas, sumário e (com `--annots`) Anotações |
| `search` | acha um termo e lista Página e retângulo de cada ocorrência |
| `render` | gera o PNG de uma Página no stdout |
| `annotate` | grava uma Anotação (highlight, underline ou note), de forma incremental |
| `cite` | copia o texto sob quads ou de uma Anotação como citação Markdown |
| `export-annots` | exporta as Anotações do PDF como Markdown (stdout) |
| `doctor` | versões, WASM, cache, backup, limites e sandbox-exec |

## Testes

```bash
make test
```

```bash
make integration
```

```bash
make ci
```

`make test` é o ciclo rápido. `make integration` liga os testes que usam o PDFium real.
`make ci` roda tudo o que o CI roda: lint, testes, tamanho do binário, gitleaks, licenças e os
gates com negativo plantado (cada gate prova que reprova um caso ruim).

## Como o projeto é feito

Cada versão nasce de uma spec em [`.specify/specs/`](.specify/specs/), com critérios de aceite,
plano e tarefas. Cada tarefa tem teste antes do código e mutantes que provam que o teste reprova.
O histórico está em [`docs/progress.md`](docs/progress.md), e a verificação por critério está
nos `docs/verify-report*.md`.

## Licença

[Apache 2.0](LICENSE). As atribuições de terceiros estão em [`NOTICE`](NOTICE). Só entram
dependências com licença permissiva (MIT, BSD, Apache 2.0); GPL e AGPL ficam de fora.

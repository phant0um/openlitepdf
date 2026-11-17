# ADR 0007 — Ferramentas em módulos isolados

- **Status:** Proposto (aprovação humana PENDENTE)
- **Data:** 2026-11-17
- **Decisor:** Michel (aprovação pendente; proposta do Nexus)

## Contexto

A diretiva `tool` do `go.mod` principal põe cada ferramenta no grafo MVS do produto. Com
`golangci-lint`, `gitleaks`, `go-licenses` e `actionlint` isso soma ~250 dependências de
ferramenta, que o binário nunca usa e que podem brigar com o produto. Conflitos reais medidos:

- `actionlint` pede `yaml/v4` rc.3 e `golangci-lint` (via gosec) pede rc.6.
- `go-licenses` v1.6.0 e `otiai10/copy` puxam versões incompatíveis.
- `gitleaks` fixa `wazero` v1.9.0 via `go-re2`; o produto precisa de `wazero` v1.12.0 (ADR 0001).

## Decisão

- Cada ferramenta vive em `tools/<nome>/go.mod`, com grafo e `go.sum` próprios.
- Rodar com `go tool -modfile=tools/<nome>/go.mod <bin>` (Makefile) ou `go run -C tools/<nome>`.
- O `go.mod` da raiz traz só o produto. Sem diretiva `tool`.
- Gate `make tools-isolated` (`scripts/tools-isolated.sh`) reprova diretiva `tool` no `go.mod`
  da raiz. Negativo plantado: `make tools-isolated-negative` roda o gate sobre uma cópia mutada
  e exige reprovação.
- Verificação de integridade por módulo: `go mod verify` em cada `tools/<nome>/`.

## Alternativas

- (a) Diretiva `tool` na raiz: rejeitada. Mantém o conflito de versões no grafo do produto.
- (b) Instalação global no PATH (brew ou binário solto): rejeitada. Versão não fica no repo e
  muda entre clones; o `make ci` deixaria de ser reproduzível.
- (c) Framework de hooks externo (ex.: pre-commit): rejeitada. Adiciona runtime e pin próprios
  fora do Go; o hook nativo com `core.hooksPath` já foi escolhido na T004.

## Consequências

- (+) O binário do produto só carrega o que o produto importa. Conflito de ferramenta não vaza.
- (+) Cada ferramenta atualiza sem mexer nas versões do produto.
- (−) Diretiva `go` 1.26.4 nos `tools/*/go.mod` contra 1.26.0 na raiz. O toolchain troca
  automaticamente ao rodar a ferramenta. Com `GOTOOLCHAIN=local` a troca falha [hyp]; confirmar
  na implementação.
- (−) Mais arquivos `go.mod`/`go.sum` para manter; atualizar uma ferramenta é um commit a mais.

## Critério de revisão

- Go passar a aceitar `tool` em módulo separado de forma nativa sem o `-modfile`.
- Uma ferramenta deixar de ser Go (então sai do padrão e volta a ser binário pinado por hash).

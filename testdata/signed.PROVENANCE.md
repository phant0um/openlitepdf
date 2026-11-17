# Procedência das fixtures assinadas (T007)

Os dois PDFs deste diretório são **gravados em disco e versionados**, não regenerados e comparados
byte a byte. Motivo: a assinatura CMS tem tempo de assinatura e padding aleatórios, então duas
execuções do gerador produzem bytes diferentes. O `make fixtures-check` do T006 só serve para
arquivos deterministicos; aqui a garantia vem do sha256 abaixo, conferido por
`make signed-check`, e da checagem de ByteRange (`internal/testutil/byterange`).

Quem regenera (`make signed-fixtures`) muda os sha256. Depois de regenerar, atualize a tabela
abaixo com a saída do gerador e rode `make signed-check`; sem isso o gate reprova.

## Arquivos

| Arquivo | Versão do cabeçalho | sha256 |
|---|---|---|
| `signed.pdf` | 1.7 | `1054c9a90f6345a4d0ffbc90613fe60c64298de2a47ee0bc1445f8fbc483eed2` |
| `signed-v13.pdf` | 1.3 | `5566b678fffb4100c7e8c023be5b2f4c6f697040283805ba39e02ab6bbaa9df2` |

## Procedência

- **Gerador:** `testdata/gen/signed/main.go` (módulo próprio, fora do produto e do gerador T006).
- **Biblioteca:** `github.com/digitorus/pdfsign` **v0.9.0**.
  - Licença: BSD-2-Clause. Conferido no LICENSE do module cache, sha256
    `9bdf6d2a1149312c1bc9e1693383e8374622797833759243572f982e2da2263e`.
  - Por que v0.9.0 e não v1.0.0: v1.0.0 declara `go 1.27.0` no go.mod, e o módulo do gerador
    fica em Go 1.26 como o resto do repo. Subir a versão do toolchain só para o gerador não
    compensa.
- **Base:** `testdata/basic.pdf` (saída do gerador T006). `signed-v13.pdf` usa a mesma base com o
  cabeçalho trocado de `%PDF-1.7` para `%PDF-1.3`.
- **Chave e certificado:** ECDSA P-256 autoassinado, gerados em memória a cada execução e não
  gravados. Nenhum segredo entra no repo.
- **Tipo de assinatura:** Approval (não Certification). Certification trava a edição (DocMDP) e
  o OpenLitePDF precisa de um PDF assinado que ainda aceita anotação incremental.
- **Comando:**
  `make signed-fixtures` (equivale a `go -C testdata/gen/signed run . -base testdata/basic.pdf -out testdata`)
- **Data da geração:** 2026-11-17.
- **Dependências do grafo de `testdata/gen/signed`** (todas permissivas): `digitorus/pdf` v0.1.2
  (BSD, Go Authors), `digitorus/pkcs7` (MIT), `digitorus/timestamp` (BSD-2-Clause),
  `mattetti/filebuffer` v1.0.1, `golang.org/x/crypto` e `golang.org/x/text` (BSD-3, Go Authors).

## Achado: pdfsign grava `/Version /1.5` em `signed-v13.pdf`

Quando a revisão original tem versão menor que 1.5, o pdfsign acrescenta uma atualização
incremental com `/Version /1.5` no catálogo. O cabeçalho continua `%PDF-1.3`, mas um leitor que
respeita o `/Version` do catálogo vê 1.5. Isso não é bug deste repo: é o comportamento do
pdfsign. A regra do AC4.6 ("versão < 1.4") precisa dizer se mede o cabeçalho ou o catálogo.

## Reprodução

Para checar a procedência sem mexer nos arquivos:

    make signed-check

Ele roda o verificador de ByteRange sobre os dois PDFs e confere o sha256 contra esta tabela.

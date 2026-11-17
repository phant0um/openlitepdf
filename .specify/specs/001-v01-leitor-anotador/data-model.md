---
id: 001
feature: v01-leitor-anotador
type: plan
status: tasks
created: 2026-11-17
updated: 2026-11-17
---

# Modelo de dados 001 — Leitor e anotador v0.1

Cada entidade lista campos, tipos e invariantes. A coluna AC indica o critério que testa a entidade.

Invariante global: Página é 1-based em todo o domínio; a conversão para 0-based só acontece nos adapters pdfium e pdfcpu.

## Documento

| Campo | Tipo | Invariante | AC |
|---|---|---|---|
| CaminhoCanônico | string | Caminho com symlink resolvido. | AC4.7, AC4.13 |
| Tamanho | int64 | ≤ 500 MB. | AC6.1 |
| Páginas | int | 1..10.000. | AC2.1, AC6.1 |
| VersãoPDF | string | Versão menor que 1.4 exige `--rewrite`. | AC4.5 |
| Assinado | bool | Assinatura com versão < 1.4 exige `--force`. | AC4.6, AC4.10 |
| Bookmarks | []Bookmark{Título, Página} | Título sem C0/C1 na saída sem `--json`. | AC2.2, AC7.4 |
| ShaAbertura | string | sha256 dos bytes abertos; atualizado a cada recarga. | AC4.16 |
| Anotações listadas | int | Teto de 10.000; a lista para com aviso. | AC6.12 |

## Página

| Campo | Tipo | Invariante | AC |
|---|---|---|---|
| Índice | int | 1-based na CLI e 0-based no motor. Conversão só no adapter. | AC2.3 |
| LarguraPt | float64 | Largura da página em pontos. | AC1.1 |
| AlturaPt | float64 | Altura da página em pontos. | AC1.1 |
| Pixels de saída | int | ≤ 64 MP. | AC2.4, AC6.1 |

## Quad

| Campo | Tipo | Invariante | AC |
|---|---|---|---|
| Coordenadas | 8 × float64 (x1,y1 … x4,y4) | Pontos PDF, finitos. Contagem múltipla de 8. | AC4.9 |

## Anotação

| Campo | Tipo | Invariante | AC |
|---|---|---|---|
| Chave | string | Chave = 32 hex (rótulo). | AC4.15 |
| `/NM` | string | `olp-` + Chave; não confiável. | AC4.15 |
| Página | int | Página onde a Anotação está. | AC4.1 |
| Tipo | enum {highlight, underline, note} | Três tipos na v0.1. | AC4.1, AC4.2 |
| Quads | []Quad | | AC4.9 |
| Texto | string | ≤ 4.096 bytes só para Origem=própria. | AC4.9 |
| Origem | enum {própria, externa} | Externa sem `/NM` usa a chave calculada pelos campos. | AC4.8, AC5.1, AC9.4 |
| Cor | fixa por tipo | Sem escolha de cor na v0.1. | AC4.1 |
| OC | bool | Presença de `/OC` torna a Anotação invisível (ADR 0005 Emenda 1). | AC4.15 |

Invariantes de forma (ADR 0005):
- Chave = 32 hex. `/NM` = `olp-` + Chave (rótulo, não confiável).
- Campos novos lidos de externas: Flags (int), CA (float, opcional), Rect (4 float64), NM (string), OC (presença de `/OC`).
- Nota = 1 Quad (8 floats) da qual sai o Rect.
- Quads: no máximo 1.024 por anotação; coordenadas dentro do MediaBox.
- Texto ≤ 4.096 bytes só para Origem=própria; externa é cortada só na exibição.
- Invisível (nunca duplicata) se tiver qualquer um: flags 1, 2, 32; `/OC`; `/CA` < 0,1; Rect com área 0; `/AP` ausente ou sem conteúdo desenhável (ADR 0005 Emenda 1) [verificar na T037 como o PDFium expõe AP vazio].
- Duplicata: comparação campo a campo em centésimos inteiros, diferença ≤ 1 (ADR 0005).

## Link

| Campo | Tipo | Invariante | AC |
|---|---|---|---|
| Página | int | Página do link. | AC6.6 |
| Tipo | enum {GoTo, URI, Launch, GoToR, ImportData, SubmitForm, JavaScript, GoToE, Named, Outro} | Tipos lidos por `info --links`. | AC6.6 |
| Alvo | string | Destino do link. | AC6.7 |
| Permitido | bool | Política de URI: `https`, `http` e `mailto` são `true`. | AC6.7, AC8.5 |
| Ignorado | bool | Acionável só GoTo e URI permitida; o resto é `true` (allowlist, AC6.6). | AC6.6 |

## Ocorrência de busca

| Campo | Tipo | Invariante | AC |
|---|---|---|---|
| Página | int | Página da ocorrência. | AC3.1 |
| Quads | []Quad | QuadPoints da ocorrência. | AC3.1, AC3.2 |

## Limites

Constantes em `internal/domain/limits.go`.

| Limite | Valor | AC |
|---|---|---|
| Tamanho do arquivo | 500 MB | AC6.1 |
| Páginas | 10.000 | AC6.1 |
| Pixels de saída | 64 MP | AC2.4, AC6.1 |
| Timeout de render | 5 s | AC6.5 |
| Teto de memória do motor | 1 GB | AC6.10 |
| Teto de RSS do worker | 1 GB + 15% | AC6.4 |

## CacheDePáginas

| Campo | Tipo | Invariante | AC |
|---|---|---|---|
| Orçamento | int (bytes) | Padrão 256 MB. | AC1.6 |
| Entradas | LRU por (Página, DPI) | Despejo da menos recente ao passar do orçamento. | AC1.6 |
| Total | int (bytes) | Total ≤ orçamento. | AC1.6 |

## ErroDeUsuário

| Campo | Tipo | Invariante | AC |
|---|---|---|---|
| Código | string | Identifica o erro no catálogo. | AC9.5 |
| Causa | string | Não vazia. | AC9.5 |
| PróximoPasso | string | Não vazio. | AC9.5 |
| Exit | enum {1, 2, 3} | 1 erro de execução; 2 uso inválido; 3 dependência ausente (`sandbox-exec`, ADR 0006). | AC2.3, AC4.9, AC6.8 |

## Backup

| Campo | Tipo | Invariante | AC |
|---|---|---|---|
| Diretório | string | `backups/<sha256 do caminho canônico>`, 0700. | AC4.4, AC4.13 |
| Arquivo | string | Modo 0600. | AC4.4 |
| Quantidade | int | 5 backups por Documento. | AC4.13 |

## PilhaDeEdição

| Campo | Tipo | Invariante | AC |
|---|---|---|---|
| Feitas | []Anotação | Anotações feitas, na ordem. | AC9.1 |
| Desfeitas | []Anotação | Edição nova apaga este ramo. Salvar zera a pilha. | AC9.1 |

## MapaDeTeclas

| Campo | Tipo | Invariante | AC |
|---|---|---|---|
| Ação → Atalho principal | mapa | Único por ação; nenhum atalho repetido. | AC9.3 |
| Aliases → Ação | mapa | Aliases declarados; nenhum alias em duas ações. | AC9.3 |
| Escopo | canvas ou campo de texto | H, U e N não anotam com foco em campo de texto. | AC9.3 |

## Estados do Documento

fechado → aberto → modificado → salvando → aberto (recarregado); modificado → aberto quando desfazer esvazia a pilha; salvando → modificado em erro (nada gravado).

- `fechado → aberto`: Documento carregado. Bytes ficam em memória enquanto há páginas carregadas (AC4.14).
- `aberto → modificado`: Anotação criada ou desfeita (AC9.1).
- `modificado → salvando → aberto (recarregado)`: save com backup (AC4.4, AC4.13). Pilha zera (AC9.1). Documento recarregado (AC4.16).

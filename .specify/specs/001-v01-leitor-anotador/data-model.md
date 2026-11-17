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

## Documento

| Campo | Tipo | Invariante | AC |
|---|---|---|---|
| CaminhoCanônico | string | Caminho com symlink resolvido. | AC4.7, AC4.13 |
| Tamanho | int64 | ≤ 500 MB. | AC6.1 |
| Páginas | int | 1..10.000. | AC2.1, AC6.1 |
| VersãoPDF | string | Versão menor que 1.4 exige `--rewrite`. | AC4.5 |
| Assinado | bool | Assinatura com versão < 1.4 exige `--force`. | AC4.6, AC4.10 |
| Bookmarks | []Bookmark{Título, Página} | Título sem C0/C1 na saída sem `--json`. | AC2.2, AC7.4 |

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
| Chave | string | 32 hex. `olp-` + sha256 da forma canônica, em `/NM`. | AC4.15 |
| Página | int | Página onde a Anotação está. | AC4.1 |
| Tipo | enum {highlight, underline, note} | Três tipos na v0.1. | AC4.1, AC4.2 |
| Quads | []Quad | Note usa um ponto. | AC4.9 |
| Texto | string | ≤ 4.096 bytes. | AC4.9 |
| Origem | enum {própria, externa} | Externa sem `/NM` usa a chave calculada pelos campos. | AC4.8, AC5.1, AC9.4 |
| Cor | fixa por tipo | Sem escolha de cor na v0.1. | AC4.1 |

## Link

| Campo | Tipo | Invariante | AC |
|---|---|---|---|
| Página | int | Página do link. | AC6.6 |
| Tipo | enum {URI, GoTo, Launch, GoToR, ImportData} | Cinco tipos lidos por `info --links`. | AC6.6 |
| Alvo | string | Destino do link. | AC6.7 |
| Permitido | bool | Política de URI: `https`, `http` e `mailto` são `true`. | AC6.7, AC8.5 |
| Ignorado | bool | `true` para Launch, GoToR e ImportData. | AC6.6 |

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

## ErroDeUsuário

| Campo | Tipo | Invariante | AC |
|---|---|---|---|
| Código | string | Identifica o erro no catálogo. | AC9.5 |
| Causa | string | Não vazia. | AC9.5 |
| PróximoPasso | string | Não vazio. | AC9.5 |
| Exit | int | 1 (erro de execução) ou 2 (uso inválido). | AC2.3, AC4.9 |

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
| Ação → Atalho | mapa | Bijetivo: nenhum atalho repetido. | AC9.3 |

## Estados do Documento

fechado → aberto → modificado → salvo → aberto

- `fechado → aberto`: Documento carregado. Bytes ficam em memória enquanto há páginas carregadas (AC4.14).
- `aberto → modificado`: Anotação criada ou desfeita (AC9.1).
- `modificado → salvo`: save com backup (AC4.4, AC4.13). Pilha zera (AC9.1).

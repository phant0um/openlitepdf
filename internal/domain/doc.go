// Package domain guarda o núcleo puro do OpenLitePDF: tipos, limites e regras.
// Não importa I/O, rede, exec nem PDF engine. Essa restrição é verificada pelo
// depguard em .golangci.yml, não só por convenção, porque o núcleo perde a
// propriedade de ser testável sem processo se alguém importar os ou net.
package domain

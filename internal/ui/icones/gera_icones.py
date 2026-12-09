#!/usr/bin/env python3
"""Gera internal/ui/icones/icones.go e copia o LICENSE a partir do cache de módulos do Go.

WHY um gerador e não digitação: os bytes IconVG são longos e um caractere errado vira ícone
torto sem erro de compilação. O script lê o data.go de origem, extrai cada var pedida byte a
byte e confere a cópia contra a origem antes de gravar. WHY stdlib só: o vault e o produto
rodam sem dependência nova (constituição §2), e este script não é exceção.

Uso (na raiz do repo):  python3 internal/ui/icones/gera_icones.py
Opcional: passar o diretório do pacote shiny/materialdesign/icons como primeiro argumento.
"""

import os
import re
import shutil
import subprocess
import sys

# Versão fixa do módulo de origem. WHY fixa: os bytes mudam com a versão; o cabeçalho gerado
# registra esta versão para quem for atualizar saber o que estava copiado.
MODULO = "golang.org/x/exp/shiny"
VERSAO = "v0.0.0-20250408133849-7e4ce0ab07d0"
SUBPASTA = "materialdesign/icons"

# Ícones usados pela barra (AC16.1) mais os que as tarefas seguintes vão usar. WHY lista explícita:
# copiar o pacote inteiro (961 ícones) inflaria o repo sem uso; cada nome é uma decisão revisável.
ICONES = [
    # Mapa ação -> ícone da barra (internal/ui/barra_icones.go).
    "FileFolderOpen",
    "ContentSave",
    "NavigationChevronLeft",
    "NavigationChevronRight",
    "ActionZoomOut",
    "ActionZoomIn",
    "EditorBorderColor",
    "EditorFormatUnderlined",
    "EditorInsertComment",
    "ContentUndo",
    "ContentRedo",
    "ActionSearch",
    "EditorFormatQuote",
    "FileFileDownload",
    # Para tarefas seguintes; ficam no pacote para não reabrir a fonte.
    "ActionChromeReaderMode",
    "ActionViewList",
    "ActionTouchApp",
    "ActionDelete",
    "HardwareKeyboardArrowUp",
    "HardwareKeyboardArrowDown",
]

RAIZ = os.path.dirname(os.path.abspath(__file__))
SAIDA_GO = os.path.join(RAIZ, "icones.go")
SAIDA_LICENSE = os.path.join(RAIZ, "LICENSE")

# Uma var é "var Nome = []byte{" seguida de linhas de bytes e "}" numa linha só.
PADRAO_VAR = re.compile(r"^var (\w+) = \[\]byte\{\n(.*?)\n\}\n", re.S | re.M)
PADRAO_BYTE = re.compile(r"0x([0-9a-f]{2})")


def dir_origem(argumento):
    if argumento:
        return argumento
    gomodcache = subprocess.run(
        ["go", "env", "GOMODCACHE"], check=True, capture_output=True, text=True
    ).stdout.strip()
    return os.path.join(gomodcache, MODULO + "@" + VERSAO, SUBPASTA)


def extrai_vars(caminho, codificacao):
    # WHY codificação por arquivo: o data.go de origem é ASCII puro, então decodificar em ASCII
    # para o script se algo estranho aparecer. O icones.go gerado tem acentos no cabeçalho em
    # português, então ele é lido em UTF-8.
    with open(caminho, "rb") as f:
        texto = f.read().decode(codificacao)
    achadas = {}
    for m in PADRAO_VAR.finditer(texto):
        nome, corpo = m.group(1), m.group(2)
        achadas[nome] = bytes(int(h, 16) for h in PADRAO_BYTE.findall(corpo))
    return achadas


def formata_var(nome, dados):
    # Mesmo layout do upstream: 16 bytes por linha, com vírgula final. WHY o layout igual ao da
    # origem: o diff contra o data.go fica limpo e gofmt não reescreve nada.
    linhas = []
    for i in range(0, len(dados), 16):
        bloco = dados[i:i + 16]
        linhas.append("\t" + ", ".join("0x%02x" % b for b in bloco) + ",")
    corpo = "\n".join(linhas)
    return "var %s = []byte{\n%s\n}\n" % (nome, corpo)


def monta_go(vars_copiadas):
    cabecalho = (
        "// Código GERADO por gera_icones.py. NÃO EDITE À MÃO: rode o script de novo.\n"
        "//\n"
        "// Origem: %s %s, pasta %s (ícones Material Design em IconVG).\n"
        "// Licença: Apache 2.0, cópia em ./LICENSE.\n"
        "//\n"
        "// WHY copiado como dado e não importado: o módulo golang.org/x/exp traria dependência nova\n"
        "// ao go.mod (constituição §2). Copiar só os bytes dos ícones usados mantém go.mod e go.sum\n"
        "// intactos; o custo é atualizar à mão pelo script, o que é raro.\n"
        "package icones\n\n"
        % (MODULO, VERSAO, SUBPASTA)
    )
    blocos = [formata_var(n, vars_copiadas[n]) for n in ICONES]
    mapa = ["// Todos liga o nome do ícone aos bytes. WHY um mapa: o teste percorre todos os ícones do",
            "// pacote e confere que decodificam, sem listar nomes à mão em dois lugares.",
            "var Todos = map[string][]byte{"]
    for n in ICONES:
        mapa.append('\t"%s": %s,' % (n, n))
    mapa.append("}")
    return cabecalho + "\n".join(blocos) + "\n" + "\n".join(mapa) + "\n"


def main():
    origem = dir_origem(sys.argv[1] if len(sys.argv) > 1 else "")
    caminho_data = os.path.join(origem, "data.go")
    caminho_lic = os.path.join(origem, "LICENSE")
    achadas = extrai_vars(caminho_data, "ascii")

    faltando = [n for n in ICONES if n not in achadas]
    if faltando:
        sys.exit("ícones ausentes em %s: %s" % (caminho_data, ", ".join(faltando)))

    vars_copiadas = {n: achadas[n] for n in ICONES}
    conteudo = monta_go(vars_copiadas)
    with open(SAIDA_GO, "w", encoding="utf-8") as f:
        f.write(conteudo)
    # WHY gofmt aqui: o mapa Todos tem chaves de tamanhos diferentes e gofmt alinha os valores.
    # Formatar à mão faria o arquivo divergir do que o script gera; o gofmt roda sempre depois.
    subprocess.run(["gofmt", "-w", SAIDA_GO], check=True)

    # Conferência byte a byte: relê o arquivo gerado e compara com a origem. WHY aqui e não só
    # no teste Go: o script é quem escreve, então ele prova a cópia antes de sair com sucesso.
    relidas = extrai_vars(SAIDA_GO, "utf-8")
    for n in ICONES:
        if relidas.get(n) != achadas[n]:
            sys.exit("divergência na cópia de %s" % n)

    shutil.copyfile(caminho_lic, SAIDA_LICENSE)
    print("ok: %d ícones copiados para %s" % (len(ICONES), SAIDA_GO))


if __name__ == "__main__":
    main()

// Package sandbox monta o comando que roda o worker sob /usr/bin/sandbox-exec com o perfil
// SBPL embutido (ADR 0006 + Emenda 1). É o único lugar que conhece o perfil e o caminho do
// sandbox-exec; o supervisor só pede um *exec.Cmd pronto.
package sandbox

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"openlitepdf/internal/domain"
)

// profileSBPL é o perfil inteiro. WHY constante no código e não arquivo .sb: o binário de
// produção carrega a regra junto, e ninguém troca o perfil mexendo em disco.
//
// Cada linha tem um motivo:
//
//   - (allow default): o runtime Go precisa de quase tudo; o perfil só fecha o que importa.
//
//   - deny network*: parser hostil não fala com a rede (AC6.8).
//
//   - deny file-write*, sem exceção de caminho: o worker grava só no fd 5 herdado. Medido:
//     a escrita pelo fd herdado passa (TestSandbox_Limpo), e criar arquivo por caminho é
//     negado (TestSandbox_Escrita).
//
//   - deny mach-lookup: o worker não fala com serviços do launchd (F-11). Sem allow, o teste de
//     integração mostra o que o runtime precisa; cada serviço aceito entra abaixo com a medida.
//
//   - deny signal + allow signal (target self): o worker não manda sinal a outro processo, nem
//     ao pai. Medido: (deny signal (target others)) sozinho NÃO barrava o kill ao pai neste
//     macOS (TestSandbox_SinalAoPaiNegado vermelho); o deny geral com exceção de self barra, e
//     o runtime Go segue podendo sinalizar a si mesmo (testes de sandbox e supervisor verdes).
//
//   - deny iokit-open: o worker não abre driver de hardware pelo IOKit.
//
//   - deny process-fork e deny process-exec*: o worker não cria processo. Mas o próprio
//     sandbox-exec faz exec do worker depois de aplicar o perfil; medido: com deny puro o
//     exec falha com EPERM (exit 71). Por isso a regra de allow para SELF vem depois: no
//     SBPL a última regra que casa vence. O deny de exec sozinho barra o exec do worker
//     (TestSandbox_ExecIsolado); /usr/bin/true também cai no deny de leitura, então o
//     exec de um binário de fora da allowlist não isola a regra de exec.
//
//   - deny file-read-data com SIGKILL: a allowlist de leitura do A13. Leitura de conteúdo
//     fora dela mata o worker, e o pai vê SIGKILL. O literal SELF é o próprio binário, senão
//     o worker não carrega; /private/var/folders fica por exigência do runtime (risco aceito
//     na Emenda 1). O literal do diagnosticd.filter.plist: a libsystem lê esse plist na partida
//     do processo quando ele existe, e o diagnosticd só o cria quando alguém liga um filtro de
//     log (Console, log stream). Nesta máquina ele nasceu em 2026-12-03, e daí em diante todo
//     save morria com SIGKILL (log do kernel: deny file-read-data desse caminho). Não depende
//     da versão do macOS: qualquer usuário com o arquivo perderia o save. Primeira camada é
//     OS_ACTIVITY_MODE=disable no ambiente do worker (workerEnv), que evita a leitura (medido);
//     este literal é a segunda, porque a variável é comportamento não documentado. Literal e
//     não subpath (TestSandbox_LeituraVizinhaDoPlistDeLog); o plist é root:wheel, 644, só
//     configuração de log, sem dado do usuário.
//
//   - bundleSBPL (Emenda 3, 2026-12-09), somado em Command: a partida do processo passou a ler
//     a pasta do executável e, dentro de um .app, a pasta .app, Contents e Contents/Info.plist
//     (descoberta do bundle principal do CoreFoundation), e o save morria com SIGKILL. Medido
//     com o perfil sem SIGKILL, que faz o kernel registrar cada negação. O gatilho foi estado
//     do macOS (o filtro de log mudou no mesmo dia), não código: o build de a58cc47, que
//     salvava de manhã, também morria. /etc/passwd e a pasta atual também apareceram negados,
//     mas o worker salva sem eles (medido no CLI e no app), então ficam fora: allowlist só
//     com o que o save precisa. TestSandbox_BinarioForaDaPastaTemporaria cobre.
//
// Caminho nunca entra no texto: o único caminho é (param "SELF"), preenchido por
// sandbox-exec -D. Concatenar caminho aqui quebraria com aspas ou parênteses no nome.
const profileSBPL = `(version 1)
(allow default)
(deny network*)
(deny mach-lookup)
(deny signal)
(allow signal (target self))
(deny iokit-open)
(deny file-write*)
(deny process-fork)
(deny process-exec*)
(allow process-exec (literal (param "SELF")))
(deny file-read-data (with send-signal SIGKILL)
  (require-not
    (require-any
      (literal (param "SELF"))
      (subpath "/usr/lib")
      (subpath "/System/Library/Frameworks")
      (subpath "/System/Library/PrivateFrameworks")
      (subpath "/System/Volumes/Preboot/Cryptexes")
      (subpath "/private/var/db")
      (subpath "/private/var/folders")
      (subpath "/dev")
      (literal "/Library/Preferences/Logging/com.apple.diagnosticd.filter.plist")
      (literal "/")
    )
  )
)
`

// bundleSBPL libera a leitura que a descoberta do bundle principal faz na partida (Emenda 3).
// WHY bloco à parte, somado só em Command: ele usa parâmetros (-D EXEDIR e os outros), e um
// (param) sem -D faz o sandbox-exec recusar o perfil inteiro. Quem roda Profile() sozinho com
// -D SELF (a sonda de sinal) continua funcionando. HOW: no SBPL a última regra que casa vence,
// então este allow, vindo depois do deny com SIGKILL, abre só estes quatro literais.
const bundleSBPL = `(allow file-read-data
  (literal (param "EXEDIR"))
  (literal (param "APPDIR"))
  (literal (param "CONTENTS"))
  (literal (param "INFOPLIST"))
)
`

// Profile devolve o texto do perfil de produção. Exportado para o teste provar que o texto
// não contém caminho nenhum e para o teste negativo montar uma variante sem uma regra.
func Profile() string {
	return profileSBPL
}

// Available diz se o sandbox-exec existe e é executável, sem montar comando. WHY público: o
// doctor precisa do mesmo teste que o save usa, senão o diagnóstico e o save podem discordar
// sobre o que está instalado. O caminho é fixo (config_default.go): nada é procurado no PATH.
func Available() (string, error) {
	bin := sandboxExecPath()
	fi, err := os.Stat(bin)
	if err != nil || fi.IsDir() || fi.Mode()&0o111 == 0 {
		return bin, fmt.Errorf("%s: %w", bin, domain.ErrSandboxMissing)
	}
	return bin, nil
}

// Command monta sandbox-exec -D SELF=<real> -p <perfil> <real> args... para rodar exe.
// Devolve domain.ErrSandboxMissing sem montar nada se o sandbox-exec não existe ou não é
// executável; o chamador então não cria processo nem toca no temporário.
//
// HOW: o caminho do exe vai resolvido por EvalSymlinks porque a regra (literal SELF) casa
// com o caminho real do arquivo, não com um link. Sem o real, o próprio worker seria
// negado na leitura do binário (A13: literal precisa de caminho real).
func Command(exe string, args ...string) (*exec.Cmd, error) {
	bin, err := Available()
	if err != nil {
		return nil, err
	}

	abs, err := filepath.Abs(exe)
	if err != nil {
		return nil, fmt.Errorf("caminho do worker: %w", err)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("resolver caminho do worker: %w", err)
	}

	// WHY -D e não concatenação: o valor entra como parâmetro, então aspas e ) no nome do
	// diretório não mudam a sintaxe do perfil (Emenda 1, negativo plantado).
	argv := append(paramsDeBundle(real), "-D", "SELF="+real, "-p", currentProfile()+bundleSBPL, real)
	argv = append(argv, args...)
	cmd := exec.Command(bin, argv...)
	return cmd, nil
}

// paramsDeBundle devolve os -D que o perfil usa para a descoberta do bundle principal: a pasta
// do executável e, se ele mora em X.app/Contents/MacOS, a pasta X.app, Contents e Info.plist.
// HOW fora de um .app: os três apontam para a própria pasta do executável, então o perfil não
// libera nada além dela. WHY sempre passar os quatro: um (param) sem -D faz o sandbox-exec
// recusar o perfil, e o perfil é texto fixo, sem regra condicional.
func paramsDeBundle(real string) []string {
	exeDir := filepath.Dir(real)
	appDir, contents, info := exeDir, exeDir, exeDir
	if filepath.Base(exeDir) == "MacOS" && filepath.Base(filepath.Dir(exeDir)) == "Contents" &&
		filepath.Ext(filepath.Dir(filepath.Dir(exeDir))) == ".app" {
		contents = filepath.Dir(exeDir)
		appDir = filepath.Dir(contents)
		info = filepath.Join(contents, "Info.plist")
	}
	return []string{"-D", "EXEDIR=" + exeDir, "-D", "APPDIR=" + appDir, "-D", "CONTENTS=" + contents, "-D", "INFOPLIST=" + info}
}

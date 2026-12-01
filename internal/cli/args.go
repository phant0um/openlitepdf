package cli

import (
	"flag"
	"fmt"
	"strings"

	"openlitepdf/internal/domain"
)

// usageError monta o erro de uso que sai com exit 2. Usa domain.UserError e não um tipo
// novo porque o caminho de saída (report.go) já sabe traduzir UserError em código, causa
// e próximo passo, e um tipo paralelo duplicaria essa tradução.
func usageError(cmd, cause string) domain.UserError {
	return domain.UserError{
		Code:  "usage",
		Cause: cause,
		Next:  "Rode `openlitepdf " + cmd + " --help` para ver o uso.",
		Exit:  domain.ExitUsage,
	}
}

// parseArgs lê as flags e os posicionais de um subcomando, em qualquer ordem.
//
// WHY não usar fs.Parse direto: o pacote flag para no primeiro posicional, e a spec usa
// `render arquivo.pdf --page 1` (AC1.1). Por isso o laço percorre os argumentos e
// aplica cada flag com fs.Set, que já valida o valor pelo tipo da flag.
//
// Regras de decisão desta tarefa:
//   - "--" torna tudo depois dele posicional; o próprio "--" não entra na lista.
//   - "-" sozinho é posicional, como convenção de stdin/stdout. O comando decide o que fazer.
//   - Token que começa com "-" e não é flag conhecida é erro de uso (exit 2). Um caminho
//     que começa com "-" só passa depois de "--" (ADR 0002, regra de caminho).
//   - Flag repetida é erro: em CLI de segurança, dois valores para a mesma flag deixam
//     ambíguo qual vale, e a escolha silenciosa de um deles é o pior resultado.
//   - Flag não booleana consome o token seguinte como valor, mesmo se ele começar com "-"
//     (é o que o pacote flag faz), mas não consome "--": "--page --" é valor faltando.
func parseArgs(cmd string, fs *flag.FlagSet, args []string) (pos []string, help bool, err error) {
	seen := make(map[string]bool)
	onlyPos := false
	for i := 0; i < len(args); i++ {
		tok := args[i]
		switch {
		case onlyPos:
			pos = append(pos, tok)
			continue
		case tok == "--":
			onlyPos = true
			continue
		case tok == "-" || !strings.HasPrefix(tok, "-"):
			pos = append(pos, tok)
			continue
		case tok == "-h" || tok == "--help":
			help = true
			continue
		case !strings.HasPrefix(tok, "--"):
			// Ex.: "-x.pdf". Sem o prefixo "--" não há flag curta além de -h, então
			// o token é só um caminho mal posicionado.
			return nil, false, usageError(cmd, "flag desconhecida: "+tok)
		}

		name, val, hasVal := strings.Cut(tok[2:], "=")
		f := fs.Lookup(name)
		if f == nil {
			return nil, false, usageError(cmd, "flag desconhecida: --"+name)
		}
		if seen[name] {
			return nil, false, usageError(cmd, "flag repetida: --"+name)
		}
		seen[name] = true

		if isBool(f) {
			if !hasVal {
				val = "true"
			}
		} else if !hasVal {
			if i+1 >= len(args) || args[i+1] == "--" {
				return nil, false, usageError(cmd, "a flag --"+name+" precisa de valor")
			}
			i++
			val = args[i]
		}
		if err := fs.Set(name, val); err != nil {
			return nil, false, usageError(cmd, fmt.Sprintf("valor inválido para --%s: %q", name, val))
		}
	}
	return pos, help, nil
}

// isBool separa flag booleana (que não consome o próximo token) das demais. O pacote
// flag marca isso pela interface IsBoolFlag, e é ela que decide se "--json x" consome x.
func isBool(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

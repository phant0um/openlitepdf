package domain

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxURIBytes é o teto de tamanho de uma URI aceita. WHY 2048: é o limite prático que os navegadores
// usam para URL; acima disso a URI não é link de documento, é carga.
const maxURIBytes = 2048

// errPunycodeOverflow fica sem exportar de propósito: é um detalhe interno de
// punycodeEncode. A borda nunca precisa distingui-lo, porque DisplayURL troca o
// rótulo por escape e segue. Por isso também não entra no catálogo de errors.go.
var errPunycodeOverflow = errors.New("punycode: overflow")

// URIAllowed decide se uma URI pode ser aberta. É uma allowlist e não denylist
// porque um esquema novo (ex.: ms-msdt:, que já foi explorado) nasceria liberado
// numa denylist. Com allowlist, o esquema desconhecido nasce bloqueado.
//
// Rejeita espaço e controle antes de olhar o esquema: "java\tscript:" e
// " javascript:" são truques para o parser de um navegador ver outro esquema.
// Esquema é RFC 3986: letra, depois letra, dígito, '+', '-' ou '.', antes do primeiro ':'.
func URIAllowed(raw string) bool {
	// WHY teto antes de tudo: uma URI enorme custa caro na varredura e no NSWorkspace, e nenhum link
	// legítimo passa de 2 KB; o teto barato roda antes da varredura byte a byte.
	if len(raw) > maxURIBytes {
		return false
	}
	if !isCleanURI(raw) {
		return false
	}
	scheme, colon, ok := splitScheme(raw)
	if !ok {
		return false
	}
	switch {
	case strings.EqualFold(scheme, "mailto"):
		// Sem exigir host: AC6.7 libera mailto por esquema. Um mailto sem '@' é
		// inofensivo, então não vale recusar aqui.
		return true
	case strings.EqualFold(scheme, "http"), strings.EqualFold(scheme, "https"):
		_, _, hasHost := hostSpan(raw, colon, scheme)
		return hasHost
	}
	return false
}

// isCleanURI rejeita espaço, controle C0, DEL e C1 em qualquer posição. Também rejeita
// byte UTF-8 inválido: um byte solto é o que o navegador reinterpreta de jeitos diferentes.
func isCleanURI(raw string) bool {
	for i := 0; i < len(raw); {
		r, size := utf8.DecodeRuneInString(raw[i:])
		if r == utf8.RuneError && size == 1 {
			return false
		}
		if r == ' ' || r < 0x20 || r == 0x7F || (r >= 0x80 && r <= 0x9F) {
			return false
		}
		i += size
	}
	return true
}

// splitScheme devolve o esquema e a posição do ':' que o fecha. Se não houver
// esquema válido, ok é false.
func splitScheme(raw string) (scheme string, colon int, ok bool) {
	colon = strings.IndexByte(raw, ':')
	if colon <= 0 {
		return "", 0, false
	}
	for i := 0; i < colon; i++ {
		c := raw[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isOther := (c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.'
		if i == 0 && !isLetter {
			return "", 0, false
		}
		if !isLetter && !isOther {
			return "", 0, false
		}
	}
	return raw[:colon], colon, true
}

// hostSpan acha o host dentro da URI como posições de byte [start, end). Serve a
// URIAllowed (precisa de host não vazio) e a DisplayURL (precisa das posições para
// trocar só o host por punycode, mantendo o resto da URL). Só http, https e mailto
// têm host aqui; qualquer outro esquema devolve ok false.
func hostSpan(raw string, colon int, scheme string) (start, end int, ok bool) {
	switch {
	case strings.EqualFold(scheme, "http"), strings.EqualFold(scheme, "https"):
		// Autoridade exige "//". Sem ele não existe host, e "http:/x" fica de fora.
		if !strings.HasPrefix(raw[colon+1:], "//") {
			return 0, 0, false
		}
		authStart := colon + 3
		authEnd := len(raw)
		if i := strings.IndexAny(raw[authStart:], "/?#"); i >= 0 {
			authEnd = authStart + i
		}
		// Userinfo termina no ÚLTIMO '@' da autoridade. Usar o primeiro deixaria
		// "https://a@b@evil.com" com host "b@evil.com", e a regra de exibição
		// precisa que o host seja o que o navegador de fato abre.
		start = authStart
		if at := strings.LastIndexByte(raw[authStart:authEnd], '@'); at >= 0 {
			start = authStart + at + 1
		}
		end = authEnd
		// Porta começa no ':'. IPv6 vem entre colchetes, e o ':' de dentro não é porta.
		if start < authEnd && raw[start] == '[' {
			if i := strings.IndexByte(raw[start:authEnd], ']'); i >= 0 {
				end = start + i + 1
			}
		} else if i := strings.IndexByte(raw[start:authEnd], ':'); i >= 0 {
			end = start + i
		}
		return start, end, start < end
	case strings.EqualFold(scheme, "mailto"):
		// Em mailto o host é o domínio depois do último '@' antes de '?'. Um '@' dentro
		// da query (?subject=a@b) não pode virar host.
		bodyStart := colon + 1
		bodyEnd := len(raw)
		if i := strings.IndexAny(raw[bodyStart:], "?#"); i >= 0 {
			bodyEnd = bodyStart + i
		}
		at := strings.LastIndexByte(raw[bodyStart:bodyEnd], '@')
		if at < 0 {
			return 0, 0, false
		}
		start = bodyStart + at + 1
		return start, bodyEnd, start < bodyEnd
	}
	return 0, 0, false
}

// ActionKind é o tipo de ação de um link no PDF. Começa em 1 pelo mesmo motivo de
// AnnotType: o zero value não pode parecer uma ação válida por engano.
type ActionKind int

const (
	ActionGoTo ActionKind = iota + 1
	ActionURI
	ActionLaunch
	ActionGoToR
	ActionImportData
	ActionSubmitForm
	ActionJavaScript
	ActionGoToE
	ActionNamed
	ActionUnknown
)

// Trigger diz de onde veio a ação. Dá para o mesmo GoTo ou URI ser acionável num
// clique e ignorado ao abrir a página.
type Trigger int

const (
	TriggerLinkClick Trigger = iota + 1
	TriggerOpenAction
	TriggerAdditional
)

// ActionDecision é a resposta de DecideAction. Actionable e Ignored não se somam:
// uma URI bloqueada não é acionável e também não é ignorada, ela aparece com
// Allowed false, para o usuário ver que o link existe e foi barrado.
type ActionDecision struct {
	Actionable bool
	Ignored    bool
	Allowed    bool
}

// DecideAction aplica o AC6.6. A regra central: só clique abre algo. OpenAction e
// Additional (/AA) rodam sem o usuário pedir, então um GoTo ou URI ali não pode
// pular de página nem abrir site sozinho.
func DecideAction(kind ActionKind, trig Trigger, uri string) ActionDecision {
	switch kind {
	case ActionGoTo:
		if trig == TriggerLinkClick {
			return ActionDecision{Actionable: true}
		}
		return ActionDecision{Ignored: true}
	case ActionURI:
		if trig != TriggerLinkClick {
			return ActionDecision{Ignored: true}
		}
		ok := URIAllowed(uri)
		return ActionDecision{Actionable: ok, Allowed: ok}
	}
	// Launch, GoToR, ImportData, SubmitForm, JavaScript, GoToE, Named e tipos
	// desconhecidos: nenhum deles é aberto pelo app, então todos viram ignorados.
	return ActionDecision{Ignored: true}
}

// ParseActionKind mapeia o nome do PDF. A comparação é exata: "goto" minúsculo não
// é o nome do PDF, e aceitá-lo criaria dois jeitos de escrever a mesma ação.
func ParseActionKind(pdfName string) ActionKind {
	switch pdfName {
	case "GoTo":
		return ActionGoTo
	case "URI":
		return ActionURI
	case "Launch":
		return ActionLaunch
	case "GoToR":
		return ActionGoToR
	case "ImportData":
		return ActionImportData
	case "SubmitForm":
		return ActionSubmitForm
	case "JavaScript":
		return ActionJavaScript
	case "GoToE":
		return ActionGoToE
	case "Named":
		return ActionNamed
	}
	return ActionUnknown
}

// DisplayURL devolve a URL como texto seguro para o usuário ler. Dois problemas:
// caractere invisível (Cf, bidi) faz a URL parecer uma e ser outra, e host com
// letra não ASCII pode imitar um domínio conhecido (homógrafo). Por isso escapa o
// invisível e mostra o host em punycode, com o host real no sufixo.
func DisplayURL(raw string) string {
	scheme, colon, ok := splitScheme(raw)
	if !ok {
		return escapeText(raw, false)
	}
	start, end, hasHost := hostSpan(raw, colon, scheme)
	if !hasHost {
		return escapeText(raw, false)
	}
	host := displayHost(raw[start:end])
	// Userinfo fica visível antes do host: "https://banco.com@evil.com" precisa mostrar
	// evil.com como host, e não esconder o "@evil.com" atrás de "banco.com".
	return escapeText(raw[:start], false) + host + escapeText(raw[end:], false) + " (host: " + host + ")"
}

// displayHost converte cada label do host. Separa por '.' porque punycode é por label:
// "bücher.example" vira "xn--bcher-kva.example" e o ".example" fica intacto.
func displayHost(host string) string {
	labels := strings.Split(host, ".")
	for i, l := range labels {
		labels[i] = displayLabel(l)
	}
	return strings.Join(labels, ".")
}

// displayLabel: ASCII puro só vai para minúsculas. Label com não ASCII vira xn--
// do punycode da versão minúscula. Label com invisível, byte inválido ou que
// estoure o punycode cai no escape, para nunca sair texto que engane.
func displayLabel(label string) string {
	if !utf8.ValidString(label) || anyNeedsEscape(label) {
		return escapeText(label, true)
	}
	if isASCII(label) {
		return strings.ToLower(label)
	}
	enc, err := punycodeEncode(lowerRunes(label))
	if err != nil {
		return escapeText(label, true)
	}
	return "xn--" + enc
}

// lowerRunes usa unicode.ToLower, não o mapeamento UTS #46 completo. Não aplicamos
// UTS #46 porque ele exige golang.org/x/net/idna, e o domínio só pode usar stdlib.
// Para o objetivo de segurança basta que todo label não ASCII apareça como xn--,
// e aí o homógrafo fica visível.
func lowerRunes(s string) string {
	return strings.Map(unicode.ToLower, s)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// escapeText troca o que não pode aparecer cru por escape legível. host=true é o
// modo de label: ASCII vai para minúsculas e todo não ASCII é escapado, porque um
// rótulo sem punycode não deve trazer letra acentuada que engane.
func escapeText(s string, host bool) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			// Byte UTF-8 inválido não tem caractere para mostrar, então vai como byte.
			fmt.Fprintf(&b, `\x%02X`, s[i])
			i++
			continue
		}
		i += size
		switch {
		case needsEscape(r) || (host && r >= utf8.RuneSelf):
			writeUnicodeEscape(&b, r)
		case host:
			b.WriteRune(unicode.ToLower(r))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// needsEscape marca o que não pode aparecer cru: controle, C1, Cf e bidi. Bidi tem
// a lista explícita mesmo sendo Cf, para não depender de a tabela Unicode do Go
// continuar classificando esses pontos como Cf.
func needsEscape(r rune) bool {
	if r < 0x20 || r == 0x7F || (r >= 0x80 && r <= 0x9F) {
		return true
	}
	return isBidiControl(r) || unicode.Is(unicode.Cf, r)
}

func anyNeedsEscape(s string) bool {
	for _, r := range s {
		if needsEscape(r) {
			return true
		}
	}
	return false
}

// writeUnicodeEscape usa \u com 4 dígitos no BMP e \U com 8 fora dele. Hex maiúsculo
// e largura fixa deixam o escape legível e sem ambiguidade com o texto ao redor.
func writeUnicodeEscape(b *strings.Builder, r rune) {
	if r <= 0xFFFF {
		fmt.Fprintf(b, `\u%04X`, r)
		return
	}
	fmt.Fprintf(b, `\U%08X`, r)
}

// Parâmetros da RFC 3492 §5. Os valores são fixos pela spec; mudar um deles produz
// punycode que nenhum navegador lê.
const (
	punyBase        = 36
	punyTMin        = 1
	punyTMax        = 26
	punySkew        = 38
	punyDamp        = 700
	punyInitialBias = 72
	punyInitialN    = 128
	// Teto do delta em 32 bits com sinal. Dá a mesma folga que uma implementação C
	// de 32 bits teria, e o estouro vira erro em vez de número errado.
	punyMaxDelta = 1<<31 - 1
)

// punycodeEncode implementa a RFC 3492 §6.3. Labels reais de domínio são curtos,
// então a aritmética em int64 não chega perto de estourar; o teto só existe para
// que uma entrada patológica vire erro, e não saída silenciosamente errada.
func punycodeEncode(s string) (string, error) {
	runes := []rune(s)
	var out []byte
	for _, r := range runes {
		if r < utf8.RuneSelf {
			out = append(out, byte(r))
		}
	}
	basic := len(out)
	handled := basic
	// O '-' separa a parte ASCII copiada da parte codificada. Sem parte ASCII não
	// há separador, por isso o if.
	if basic > 0 {
		out = append(out, '-')
	}
	n := rune(punyInitialN)
	delta := int64(0)
	bias := int64(punyInitialBias)
	for handled < len(runes) {
		// Próximo código não ASCII em ordem crescente: o decodificador espera essa ordem
		// para reconstruir a sequência sem guardar a tabela de posições.
		m := rune(utf8.MaxRune + 1)
		for _, r := range runes {
			if r >= n && r < m {
				m = r
			}
		}
		delta += int64(m-n) * int64(handled+1)
		if delta > punyMaxDelta {
			return "", errPunycodeOverflow
		}
		n = m
		for _, r := range runes {
			if r < n {
				delta++
			}
			if r != n {
				continue
			}
			q := delta
			for k := int64(punyBase); ; k += punyBase {
				t := punyThreshold(k, bias)
				if q < t {
					break
				}
				out = append(out, punyDigit(t+(q-t)%(punyBase-t)))
				q = (q - t) / (punyBase - t)
			}
			out = append(out, punyDigit(q))
			bias = punyAdapt(delta, int64(handled+1), handled == basic)
			delta = 0
			handled++
		}
		delta++
		n++
	}
	return string(out), nil
}

func punyThreshold(k, bias int64) int64 {
	if k <= bias {
		return punyTMin
	}
	if k >= bias+punyTMax {
		return punyTMax
	}
	return k - bias
}

// punyDigit usa a-z para 0..25 e 0-9 para 26..35, como manda a RFC.
func punyDigit(d int64) byte {
	if d < 26 {
		return byte('a' + d)
	}
	return byte('0' + (d - 26))
}

// punyAdapt ajusta o bias depois de cada código. Sem isso os deltas cresceriam
// sem controle; o damp só vale na primeira vez, por isso o parâmetro first.
func punyAdapt(delta, numPoints int64, first bool) int64 {
	if first {
		delta /= punyDamp
	} else {
		delta /= 2
	}
	delta += delta / numPoints
	k := int64(0)
	for delta > ((punyBase-punyTMin)*punyTMax)/2 {
		delta /= punyBase - punyTMin
		k += punyBase
	}
	return k + (punyBase-punyTMin+1)*delta/(delta+punySkew)
}

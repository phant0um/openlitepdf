package domain

import (
	"testing"
)

// Os casos de URIAllowed cobrem o AC6.7 e as bordas de forma: espaço, controle,
// C1, esquema inválido e host ausente. Cada linha diz o porquê no nome.
func TestURIAllowed(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"https comum", "https://x.com/a", true},
		{"http comum", "http://x.com", true},
		{"mailto", "mailto:a@b.c", true},
		{"mailto com query", "mailto:x@exemplo.com?subject=oi", true},
		{"esquema maiúsculo", "HTTPS://x", true},
		{"esquema misto", "HtTpS://x", true},
		{"javascript bloqueado", "javascript:alert(1)", false},
		{"file bloqueado", "file:///etc/passwd", false},
		{"smb bloqueado", "smb://servidor/x", false},
		{"espaço inicial antes do esquema", " javascript:alert(1)", false},
		{"tab no meio do esquema", "java\tscript:alert(1)", false},
		{"https sem host", "https:", false},
		{"https com // mas host vazio", "https://", false},
		{"http sem //", "http:/x", false},
		{"espaço no host", "https://a b", false},
		{"NUL no host", "https://x\x00", false},
		{"C1 no host", "https://x\u0085", false},
		{"DEL", "https://x\x7f", false},
		{"esquema começa com dígito", "1http://x", false},
		{"esquema novo fora da allowlist", "ms-msdt:x", false},
		{"data bloqueado", "data:text/html,x", false},
		{"vbscript bloqueado", "vbscript:x", false},
		{"string vazia", "", false},
		{"sem dois-pontos", "example.com", false},
		{"byte UTF-8 inválido", "https://x\xff", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := URIAllowed(tc.raw); got != tc.want {
				t.Fatalf("URIAllowed(%q) = %v, quer %v", tc.raw, got, tc.want)
			}
		})
	}
}

// A matriz kind × trigger é o contrato do AC6.6: só GoTo interno e URI permitida
// são acionáveis, e OpenAction/AA nunca abrem URI nem pulam de página.
func TestDecideAction(t *testing.T) {
	const okURI = "https://x.com"
	const badURI = "javascript:alert(1)"
	ignored := ActionDecision{Ignored: true}
	actionable := ActionDecision{Actionable: true}
	blocked := ActionDecision{}
	allowed := ActionDecision{Actionable: true, Allowed: true}

	cases := []struct {
		name string
		kind ActionKind
		trig Trigger
		uri  string
		want ActionDecision
	}{
		{"GoTo clique", ActionGoTo, TriggerLinkClick, "", actionable},
		{"GoTo OpenAction não pula", ActionGoTo, TriggerOpenAction, "", ignored},
		{"GoTo Additional", ActionGoTo, TriggerAdditional, "", ignored},

		{"URI permitida clique", ActionURI, TriggerLinkClick, okURI, allowed},
		{"URI bloqueada clique aparece com allowed false", ActionURI, TriggerLinkClick, badURI, blocked},
		{"URI permitida OpenAction nunca abre", ActionURI, TriggerOpenAction, okURI, ignored},
		{"URI bloqueada OpenAction", ActionURI, TriggerOpenAction, badURI, ignored},
		{"URI permitida Additional (/AA) nunca abre", ActionURI, TriggerAdditional, okURI, ignored},

		{"Launch clique", ActionLaunch, TriggerLinkClick, "", ignored},
		{"Launch OpenAction", ActionLaunch, TriggerOpenAction, "", ignored},
		{"GoToR clique", ActionGoToR, TriggerLinkClick, "", ignored},
		{"GoToR OpenAction", ActionGoToR, TriggerOpenAction, "", ignored},
		{"ImportData clique", ActionImportData, TriggerLinkClick, "", ignored},
		{"ImportData Additional", ActionImportData, TriggerAdditional, "", ignored},
		{"SubmitForm clique", ActionSubmitForm, TriggerLinkClick, "", ignored},
		{"SubmitForm OpenAction", ActionSubmitForm, TriggerOpenAction, "", ignored},
		{"JavaScript clique", ActionJavaScript, TriggerLinkClick, "", ignored},
		{"JavaScript Additional", ActionJavaScript, TriggerAdditional, "", ignored},
		{"GoToE clique", ActionGoToE, TriggerLinkClick, "", ignored},
		{"GoToE OpenAction", ActionGoToE, TriggerOpenAction, "", ignored},
		{"Named clique", ActionNamed, TriggerLinkClick, "", ignored},
		{"Named Additional", ActionNamed, TriggerAdditional, "", ignored},
		{"Unknown clique", ActionUnknown, TriggerLinkClick, "", ignored},
		{"Unknown OpenAction", ActionUnknown, TriggerOpenAction, "", ignored},
		{"kind fora da faixa", ActionKind(99), TriggerLinkClick, okURI, ignored},
		{"trigger fora da faixa para URI", ActionURI, Trigger(99), okURI, ignored},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DecideAction(tc.kind, tc.trig, tc.uri); got != tc.want {
				t.Fatalf("DecideAction = %+v, quer %+v", got, tc.want)
			}
		})
	}
}

// Os nomes são os do PDF, em caso exato. Minúsculo vira Unknown porque o PDF
// não tem "goto"; aceitar sem casar exato criaria dois jeitos de escrever a mesma ação.
func TestParseActionKind(t *testing.T) {
	cases := map[string]ActionKind{
		"GoTo":       ActionGoTo,
		"URI":        ActionURI,
		"Launch":     ActionLaunch,
		"GoToR":      ActionGoToR,
		"ImportData": ActionImportData,
		"SubmitForm": ActionSubmitForm,
		"JavaScript": ActionJavaScript,
		"GoToE":      ActionGoToE,
		"Named":      ActionNamed,
		"goto":       ActionUnknown,
		"":           ActionUnknown,
		"Hide":       ActionUnknown,
	}
	for name, want := range cases {
		if got := ParseActionKind(name); got != want {
			t.Errorf("ParseActionKind(%q) = %v, quer %v", name, got, want)
		}
	}
}

// Vetores da RFC 3492 §7.1. Sem eles, um punycode "plausível" mas errado passaria
// e o homógrafo apareceria com um rótulo falso.
func TestPunycodeEncodeRFC3492(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"A árabe", "ليهمابتكلموشعربي؟", "egbpdaj6bu4bxfgehfvwxn"},
		{"L japonês misto", "3年B組金八先生", "3B-ww4c5e180e575a65lsy2b"},
		{"S ASCII com básico", "-> $1.00 <-", "-> $1.00 <--"},
		{"münchen", "münchen", "mnchen-3ya"},
		{"bücher", "bücher", "bcher-kva"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := punycodeEncode(tc.in)
			if err != nil {
				t.Fatalf("erro inesperado: %v", err)
			}
			if got != tc.want {
				t.Fatalf("punycodeEncode(%q) = %q, quer %q", tc.in, got, tc.want)
			}
		})
	}
}

// Cada caso fixa uma parte do AC8.5: host em punycode, userinfo visível, porta fora
// do sufixo, escape de Cf/bidi e de byte inválido. O sufixo " (host: ...)" é o que
// revela o host real quando a URL tem userinfo enganosa.
func TestDisplayURL(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			"host não ASCII vira punycode",
			"https://bücher.example/a",
			"https://xn--bcher-kva.example/a (host: xn--bcher-kva.example)",
		},
		{
			"U+202E no caminho vira texto de 6 caracteres",
			"https://example.com/a\u202Eb",
			"https://example.com/a\\u202Eb (host: example.com)",
		},
		{
			"zero width joiner (Cf) escapado",
			"https://example.com/a\u200Db",
			"https://example.com/a\\u200Db (host: example.com)",
		},
		{
			"userinfo mostrada, host real no sufixo",
			"https://banco.com@evil.com/x",
			"https://banco.com@evil.com/x (host: evil.com)",
		},
		{
			// Dois @: o host é o que vem depois do ÚLTIMO. Cortar no primeiro mostraria
			// "b@evil.com" como host e esconderia o destino real atrás de texto confiável.
			"dois @, host após o último",
			"https://banco.com@b@evil.com/x",
			"https://banco.com@b@evil.com/x (host: evil.com)",
		},
		{
			"porta preservada e fora do sufixo",
			"https://a.com:8443/",
			"https://a.com:8443/ (host: a.com)",
		},
		{
			"mailto usa domínio após o último @ antes de ?",
			"mailto:x@exemplo.com?subject=oi",
			"mailto:x@exemplo.com?subject=oi (host: exemplo.com)",
		},
		{
			"byte UTF-8 inválido vira \\xFF",
			"https://example.com/\xff",
			"https://example.com/\\xFF (host: example.com)",
		},
		{
			"URL ASCII comum só ganha o sufixo",
			"https://example.com/path?q=1",
			"https://example.com/path?q=1 (host: example.com)",
		},
		{
			"esquema e host em maiúsculas viram minúsculas no host",
			"HTTPS://EXAMPLE.com/",
			"HTTPS://example.com/ (host: example.com)",
		},
		{
			"javascript sem host não ganha sufixo",
			"javascript:alert(1)",
			"javascript:alert(1)",
		},
		{
			"C1 escapado no caminho",
			"https://example.com/\u0085",
			"https://example.com/\\u0085 (host: example.com)",
		},
		{
			"emoji fora do BMP não é Cf, então fica literal",
			"https://example.com/\U0001F600",
			"https://example.com/\U0001F600 (host: example.com)",
		},
		{
			"Cf fora do BMP (tag U+E0001) usa \\U de 8 dígitos",
			"https://example.com/\U000E0001",
			"https://example.com/\\U000E0001 (host: example.com)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DisplayURL(tc.raw); got != tc.want {
				t.Fatalf("DisplayURL(%q)\n got  %q\n want %q", tc.raw, got, tc.want)
			}
		})
	}
}

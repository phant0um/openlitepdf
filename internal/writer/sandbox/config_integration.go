//go:build integration

package sandbox

// Seams de teste: só existem sob a tag integration. WHY: o gate de sandbox-exec ausente (exit 3)
// precisa de um caminho inexistente, e o negativo dos negativos precisa de um perfil sem uma
// regra. Os dois trocam valores em tempo de teste; sem a tag isso não existiria no binário real.
var (
	sandboxExecPathHook = func() string { return "/usr/bin/sandbox-exec" }
	profileHook         = func() string { return profileSBPL }
)

func sandboxExecPath() string { return sandboxExecPathHook() }
func currentProfile() string  { return profileHook() }

// SetSandboxExecPathForTest troca o caminho do sandbox-exec e devolve a função que restaura.
func SetSandboxExecPathForTest(p string) (restore func()) {
	old := sandboxExecPathHook
	sandboxExecPathHook = func() string { return p }
	return func() { sandboxExecPathHook = old }
}

// SetProfileForTest troca o perfil usado por Command e devolve a função que restaura.
func SetProfileForTest(p string) (restore func()) {
	old := profileHook
	profileHook = func() string { return p }
	return func() { profileHook = old }
}

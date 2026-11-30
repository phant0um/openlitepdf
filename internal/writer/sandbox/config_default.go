//go:build !integration

package sandbox

// Seams de produção: o caminho do sandbox-exec e o perfil são fixos. WHY sem hook aqui: um
// caminho trocável no binário real deixaria apontar para um sandbox-exec falso e rodar o
// worker sem confinamento sem o usuário notar. Os hooks ficam só sob a tag integration.

// sandboxExecPath é o binário da Apple. Caminho absoluto: não procura no PATH, porque um
// sandbox-exec de outro lugar seria um confinamento que ninguém auditou.
func sandboxExecPath() string {
	return "/usr/bin/sandbox-exec"
}

// currentProfile devolve o perfil de produção.
func currentProfile() string {
	return profileSBPL
}

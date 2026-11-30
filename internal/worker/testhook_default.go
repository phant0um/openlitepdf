//go:build !integration

package worker

// afterCopyHook não faz nada no binário de produção. WHY um arquivo só para isto: o gancho
// de teste (testhook_integration.go) lê variáveis de ambiente que pausam e incham o worker;
// sem a tag integration esse código não é compilado, então nenhum ambiente do usuário
// consegue ligar o gancho no app real (AC4.11: o gancho não entra no binário de produção).
func afterCopyHook() {}

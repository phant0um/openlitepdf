package macbridge

import "testing"

// TestSairPassaPeloGo protege o AC8.4 no Cmd+Q. O item Sair precisa usar SelSair, que vai ao Go e
// pergunta sobre as pendências. Com "terminate:", o AppKit encerra o app direto e as anotações
// não salvas se perdem, porque o delegate do Gio não implementa applicationShouldTerminate:.
func TestSairPassaPeloGo(t *testing.T) {
	achou := false
	for _, m := range MenusDoApp(nil) {
		for _, it := range m.Itens {
			if it.Sel == "terminate:" {
				t.Errorf("item %q usa terminate:, que sai sem perguntar", it.Titulo)
			}
			if it.Titulo == "menu_app_sair" {
				achou = true
				if it.Sel != SelSair {
					t.Errorf("Sair usa %q, quer %q", it.Sel, SelSair)
				}
			}
		}
	}
	if !achou {
		t.Fatal("menu sem o item Sair")
	}
}

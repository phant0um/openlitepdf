package macbridge

import (
	"testing"

	"openlitepdf/internal/domain"
)

// genericosMenu é a lista do AC9.5 copiada de propósito: a de domain é privada, e o teste
// precisa de uma cópia independente para não passar por construção quando a outra mudar.
var genericosMenu = []string{"OK", "Sim", "Não", "Yes", "No"}

// TestMenusBatemComKeymap é o gate do AC9.3 sobre o menu real: cada item de ação tem a tecla
// do DefaultKeymap e o keyEquivalent e modificadores que dela saem.
func TestMenusBatemComKeymap(t *testing.T) {
	bs := domain.DefaultKeymap()
	if err := VerificaAtalhos(MenusDoApp(bs), bs); err != nil {
		t.Fatalf("menu divergente do keymap: %v", err)
	}
}

// TestVerificaAtalhosNegativoPlantado: o gate só vale se reprovar divergência de verdade.
// Cada caso altera uma parte do atalho do menu e o verificador precisa acusar.
func TestVerificaAtalhosNegativoPlantado(t *testing.T) {
	bs := domain.DefaultKeymap()
	cases := []struct {
		name   string
		mutate func(menus []Menu)
		bs     []domain.Binding
	}{
		{"keyEquivalent trocado", func(m []Menu) { m[1].Itens[0].Atalho = "x" }, bs},
		{"modificador trocado", func(m []Menu) { m[1].Itens[0].Mods = 0 }, bs},
		{"tecla do item trocada", func(m []Menu) { m[3].Itens[0].Tecla = domain.Key{Mods: domain.ModCmd, Name: "9"} }, bs},
		{"keymap com zoom mudado", nil, mudaZoomMais(bs)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			menus := MenusDoApp(bs)
			if c.mutate != nil {
				c.mutate(menus)
			}
			if err := VerificaAtalhos(menus, c.bs); err == nil {
				t.Fatalf("VerificaAtalhos aceitou a divergência %q; o gate não reprovou", c.name)
			}
		})
	}
}

// mudaZoomMais devolve um keymap cópia com Zoom mais em outra tecla, para o negativo do
// keymap. Cópia e não edição: DefaultKeymap devolve slice novo, mas o caller não deve
// contaminar o mapa de outros testes.
func mudaZoomMais(bs []domain.Binding) []domain.Binding {
	out := append([]domain.Binding(nil), bs...)
	for i := range out {
		if out[i].Action == domain.ActZoomIn {
			out[i].Primary = domain.Key{Mods: domain.ModCmd, Name: "9"}
		}
	}
	return out
}

// TestKeyEquivalente cobre a conversão de tecla do domínio para o AppKit, incluindo Shift em
// letra (maiúscula) e Cmd (bit de máscara). Negativo: nome sem tradução tem de falhar.
func TestKeyEquivalente(t *testing.T) {
	cases := []struct {
		name  string
		k     domain.Key
		want  string
		mods  int
		found bool
	}{
		{"Cmd+O minúscula", domain.Key{Mods: domain.ModCmd, Name: "O"}, "o", flagCmd, true},
		{"Cmd+Shift+G maiúscula com Shift", domain.Key{Mods: domain.ModCmd | domain.ModShift, Name: "G"}, "G", flagCmd | flagShift, true},
		{"Cmd+=", domain.Key{Mods: domain.ModCmd, Name: "="}, "=", flagCmd, true},
		{"Cmd+[", domain.Key{Mods: domain.ModCmd, Name: "["}, "[", flagCmd, true},
		{"Right vira seta do AppKit", domain.Key{Name: "Right"}, string(rune(0xF703)), 0, true},
		{"nome sem tradução", domain.Key{Mods: domain.ModCmd, Name: "Foo"}, "", 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, mods, ok := KeyEquivalente(c.k)
			if ok != c.found || got != c.want || mods != c.mods {
				t.Fatalf("KeyEquivalente(%v) = %q/%d/%v; quer %q/%d/%v", c.k, got, mods, ok, c.want, c.mods, c.found)
			}
		})
	}
}

// TestDocumentOnlyFicaSemKeyEquivalent: Cmd+Z e a seta são do documento, não do menu. Sem
// keyEquivalent o menu não rouba a tecla de um campo de texto; o atalho segue pelo Gio.
func TestDocumentOnlyFicaSemKeyEquivalent(t *testing.T) {
	for _, m := range MenusDoApp(domain.DefaultKeymap()) {
		for _, it := range m.Itens {
			if it.Acao == domain.ActUndo || it.Acao == domain.ActNextPage {
				if it.Atalho != "" || it.Mods != 0 {
					t.Fatalf("item %s (DocumentOnly) tem keyEquivalent %q; devia ser vazio", it.Titulo, it.Atalho)
				}
			}
		}
	}
}

// TestItensCobremAcoesUmaVez: cada ação do menu aparece uma vez e são as 17 que o drop
// e o menu pedem (15 da v0.1 + copiar como citação e exportar Anotações da v0.2). Ação repetida dispararia duas vezes o mesmo comando.
func TestItensCobremAcoesUmaVez(t *testing.T) {
	want := map[domain.Action]bool{
		domain.ActOpen: true, domain.ActSave: true, domain.ActClose: true, domain.ActPrint: true,
		domain.ActUndo: true, domain.ActRedo: true, domain.ActCopy: true,
		domain.ActZoomIn: true, domain.ActZoomOut: true, domain.ActZoomActual: true, domain.ActFind: true,
		domain.ActNextPage: true, domain.ActPrevPage: true, domain.ActBack: true, domain.ActForward: true,
		// v0.2 (AC10.6, AC11.7). Edição liberada por Michel em 2026-12-09.
		domain.ActCopyCitation: true, domain.ActExportAnnots: true,
		// v0.4 (AC15.3). Edição liberada por Michel em 2026-12-09.
		domain.ActNextMatch: true, domain.ActPrevMatch: true,
		// v0.4 (AC18.1). Edição liberada por Michel em 2026-12-09.
		domain.ActTogglePanel: true,
		// v0.4 (AC19.3). Edição liberada por Michel em 2026-12-09.
		domain.ActDeleteAnnot: true,
		// v0.5 (AC23.1). Edição liberada por Michel em 2026-12-10.
		domain.ActToggleSearchPanel: true,
	}
	seen := map[domain.Action]int{}
	for _, m := range MenusDoApp(domain.DefaultKeymap()) {
		for _, it := range m.Itens {
			if it.Acao != 0 {
				seen[it.Acao]++
			}
		}
	}
	for a := range want {
		if seen[a] != 1 {
			t.Fatalf("ação %v aparece %d vezes no menu; quer 1", a, seen[a])
		}
	}
	if len(seen) != len(want) {
		t.Fatalf("menu tem %d ações; quer %d", len(seen), len(want))
	}
}

// TestRotulosDoCatalogo (AC9.5): todo rótulo do menu vem do catálogo, não está vazio e não
// é um rótulo genérico. Um ID sem texto cairia no próprio ID e apareceria na tela.
func TestRotulosDoCatalogo(t *testing.T) {
	for _, m := range MenusDoApp(domain.DefaultKeymap()) {
		checaRotulo(t, m.Titulo)
		for _, it := range m.Itens {
			checaRotulo(t, it.Titulo)
		}
	}
}

func checaRotulo(t *testing.T, id string) {
	t.Helper()
	found := false
	var text string
	for _, u := range domain.UITexts {
		if u.ID == id {
			found, text = true, u.Text
		}
	}
	if !found {
		t.Fatalf("rótulo %s fora do catálogo", id)
	}
	if text == "" {
		t.Fatalf("rótulo %s vazio", id)
	}
	for _, g := range genericosMenu {
		if text == g {
			t.Fatalf("rótulo %s usa genérico %q (AC9.5)", id, g)
		}
	}
}

// TestEscolhePDF cobre a escolha do arquivo do drop: primeiro .pdf, caixa ignorada, e nada
// quando não há PDF. Negativo: um não-PDF antes do PDF não pode ser escolhido.
func TestEscolhePDF(t *testing.T) {
	cases := []struct {
		name  string
		in    []string
		want  string
		found bool
	}{
		{"um pdf", []string{"/a/b.pdf"}, "/a/b.pdf", true},
		{"não-pdf antes do pdf", []string{"/a/nota.txt", "/a/livro.pdf"}, "/a/livro.pdf", true},
		{"primeiro de vários pdfs", []string{"/a/um.pdf", "/a/dois.pdf"}, "/a/um.pdf", true},
		{"extensão em maiúscula", []string{"/a/X.PDF"}, "/a/X.PDF", true},
		{"pdf no nome, não na extensão", []string{"/a/x.pdf.txt"}, "", false},
		{"sem pdf", []string{"/a/img.png"}, "", false},
		{"lista vazia", nil, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := EscolhePDF(c.in)
			if ok != c.found || got != c.want {
				t.Fatalf("EscolhePDF(%v) = %q/%v; quer %q/%v", c.in, got, ok, c.want, c.found)
			}
		})
	}
}

package sandbox

import "testing"

// TestParamsDeBundle: dentro de X.app/Contents/MacOS os quatro parâmetros apontam para a pasta
// do executável, X.app, Contents e Info.plist; fora de um .app, os quatro ficam na pasta do
// executável, para o bloco de bundle não liberar nada além dela.
func TestParamsDeBundle(t *testing.T) {
	casos := []struct {
		exe  string
		want []string
	}{
		{"/Apps/OpenLitePDF.app/Contents/MacOS/OpenLitePDF", []string{
			"EXEDIR=/Apps/OpenLitePDF.app/Contents/MacOS", "APPDIR=/Apps/OpenLitePDF.app",
			"CONTENTS=/Apps/OpenLitePDF.app/Contents", "INFOPLIST=/Apps/OpenLitePDF.app/Contents/Info.plist"}},
		{"/usr/local/bin/openlitepdf", []string{
			"EXEDIR=/usr/local/bin", "APPDIR=/usr/local/bin", "CONTENTS=/usr/local/bin", "INFOPLIST=/usr/local/bin"}},
		// Pasta chamada MacOS fora de um .app não conta como bundle.
		{"/x/Contents/MacOS/openlitepdf", []string{
			"EXEDIR=/x/Contents/MacOS", "APPDIR=/x/Contents/MacOS", "CONTENTS=/x/Contents/MacOS", "INFOPLIST=/x/Contents/MacOS"}},
	}
	for _, c := range casos {
		got := paramsDeBundle(c.exe)
		if len(got) != 8 {
			t.Fatalf("%s: quer 8 args (-D e valor x4), veio %q", c.exe, got)
		}
		for i, w := range c.want {
			if got[2*i] != "-D" || got[2*i+1] != w {
				t.Errorf("%s: arg %d = %q %q; quer -D %q", c.exe, i, got[2*i], got[2*i+1], w)
			}
		}
	}
}

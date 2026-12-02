package writer

import "testing"

// F-15: o filho não herda segredos nem variáveis de runtime do pai. O negativo planta
// credencial e DYLD_*; se a lista virasse "tudo menos GOMEMLIMIT" (o bug), elas passariam.
func TestWorkerEnv_NaoHerdaSegredoNemDYLD(t *testing.T) {
	base := []string{
		"PATH=/bin", "HOME=/u", "TMPDIR=/t",
		"AWS_SECRET_ACCESS_KEY=x", "DYLD_INSERT_LIBRARIES=/evil.dylib", "GITHUB_TOKEN=y",
	}
	got := workerEnv(base)
	for _, proibida := range []string{"AWS_SECRET_ACCESS_KEY=x", "DYLD_INSERT_LIBRARIES=/evil.dylib", "GITHUB_TOKEN=y"} {
		if contem(got, proibida) {
			t.Fatalf("workerEnv herdou %q: %v", proibida, got)
		}
	}
	if !contem(got, "TMPDIR=/t") {
		t.Fatalf("TMPDIR da allowlist sumiu: %v", got)
	}
}

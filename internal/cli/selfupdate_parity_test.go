package cli

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// El instalador (bash) y «dots self update» (Go) tienen cada uno sus reglas para elegir,
// bajar y comprobar el paquete, porque el instalador tiene que funcionar sin dots. Aquí
// los dos pasan por las mismas Releases de mentira y tienen que acabar igual: o instalan
// el mismo binario, o no tocan nada.
//
// Si añades una regla a uno de los dos, añádela al otro y pon aquí su caso.
func TestInstallerAndSelfUpdateAgree(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("el instalador solo admite Linux")
	}
	// Se lee aquí para que go test sepa que depende de él: si solo lo abre bash, al cambiar
	// el instalador daría por bueno el resultado que tiene en la caché.
	const installer = "../../script/installer.sh"
	if _, err := os.ReadFile(installer); err != nil {
		t.Fatal(err)
	}
	name := packageFor(t, "v1.2.0")
	withPackage := func(r fakeRelease, pkg []byte) {
		r.files[name] = pkg
		r.files["checksums.txt"] = []byte(fmt.Sprintf("%x  %s\n", sha256.Sum256(pkg), name))
	}
	cases := map[string]struct {
		change   func(r fakeRelease)
		installs bool
	}{
		"correcta": {func(fakeRelease) {}, true},
		"checksum en modo binario": {func(r fakeRelease) {
			r.files["checksums.txt"] = []byte(fmt.Sprintf("%x *%s\n", sha256.Sum256(r.files[name]), name))
		}, true},
		"checksums.txt sin salto final": {func(r fakeRelease) {
			r.files["checksums.txt"] = []byte(fmt.Sprintf("%x  %s", sha256.Sum256(r.files[name]), name))
		}, true},
		"paquete alterado":         {func(r fakeRelease) { r.files[name] = tarGz(t, "dots", fakeDots("6.6.6")) }, false},
		"sin checksums.txt":        {func(r fakeRelease) { delete(r.files, "checksums.txt") }, false},
		"checksums.txt no se baja": {func(r fakeRelease) { r.files["checksums.txt"] = nil }, false},
		"checksums.txt vacío":      {func(r fakeRelease) { r.files["checksums.txt"] = []byte{} }, false},
		"paquete sin listar":       {func(r fakeRelease) { r.files["checksums.txt"] = []byte("abc  install.sh\n") }, false},
		"solo está listado uno parecido": {func(r fakeRelease) {
			r.files["checksums.txt"] = []byte(fmt.Sprintf("%x  otro_%s\n", sha256.Sum256(r.files[name]), name))
		}, false},
		"paquete que no se baja":        {func(r fakeRelease) { r.files[name] = nil }, false},
		"sin paquete para esta máquina": {func(r fakeRelease) { delete(r.files, name) }, false},
		"paquete roto":                  {func(r fakeRelease) { withPackage(r, []byte("no soy un tar.gz")) }, false},
		"paquete sin el binario":        {func(r fakeRelease) { withPackage(r, tarGz(t, "otro", fakeDots("1.2.0"))) }, false},
	}
	for label, tc := range cases {
		t.Run(label, func(t *testing.T) {
			release := newFakeRelease(t, "v1.2.0")
			tc.change(release)
			api, _ := serveReleases(t, release)

			ours := installFake(t, "1.0.0")
			_, oursErr := runSelfUpdate(t, testUpdater(t, api, ours, "1.0.0"), "")

			theirs := installFake(t, "1.0.0")
			cmd := exec.Command("bash", installer)
			cmd.Env = append(os.Environ(), "DOTS_BIN="+filepath.Dir(theirs), "DOTS_VERSION=",
				"DOTS_RELEASE_URL="+api+"/releases/latest", "no_proxy=*", "NO_PROXY=*")
			out, theirsErr := cmd.CombinedOutput()

			if (oursErr == nil) != tc.installs {
				t.Errorf("dots self update: instala=%v y debería ser %v (%v)", oursErr == nil, tc.installs, oursErr)
			}
			if (theirsErr == nil) != tc.installs {
				t.Errorf("instalador: instala=%v y debería ser %v\n%s", theirsErr == nil, tc.installs, out)
			}
			want := "1.0.0"
			if tc.installs {
				want = "1.2.0"
			}
			wantInstalled(t, ours, want)
			wantInstalled(t, theirs, want)
		})
	}
}

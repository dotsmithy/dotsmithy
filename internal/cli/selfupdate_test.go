package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go.kreikol.dev/dotsmithy/internal/selfupdate"
	semver "go.kreikol.dev/dotsmithy/internal/version"
)

// fakeRelease es una Release de mentira: su tag y sus ficheros. Un fichero con
// contenido nil sale en la lista, pero no se puede bajar.
type fakeRelease struct {
	tag   string
	files map[string][]byte
}

// fakeDots es un «dots» de mentira: un script que responde a --version.
func fakeDots(version string) []byte {
	return []byte("#!/bin/sh\necho \"dots " + version + "\"\n")
}

// tarGz empaqueta un fichero.
func tarGz(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func packageFor(t *testing.T, tag string) string {
	t.Helper()
	v, err := semver.Parse(tag)
	if err != nil {
		t.Fatal(err)
	}
	return selfupdate.PackageName(v, "linux", runtime.GOARCH)
}

// newFakeRelease crea una Release correcta. Como las de verdad, su checksums.txt trae
// también otros ficheros.
func newFakeRelease(t *testing.T, tag string) fakeRelease {
	t.Helper()
	name := packageFor(t, tag)
	pkg := tarGz(t, "dots", fakeDots(strings.TrimPrefix(tag, "v")))
	sums := fmt.Sprintf("%x  otro_%s\n%x  %s\n%x  install.sh\n",
		sha256.Sum256([]byte("otro")), name, sha256.Sum256(pkg), name, sha256.Sum256([]byte("x")))
	return fakeRelease{tag, map[string][]byte{
		name: pkg, "checksums.txt": []byte(sums), "install.sh": []byte("x"),
	}}
}

// serveReleases levanta un GitHub de mentira. La última final es la primera de la lista
// sin sufijo. downloads cuenta los ficheros que se han pedido.
func serveReleases(t *testing.T, releases ...fakeRelease) (url string, downloads *int) {
	t.Helper()
	downloads = new(int)
	var srv *httptest.Server
	describe := func(r fakeRelease) map[string]any {
		assets := []map[string]string{}
		for name := range r.files {
			assets = append(assets, map[string]string{"name": name, "browser_download_url": srv.URL + "/dl/" + r.tag + "/" + name})
		}
		return map[string]any{"tag_name": r.tag, "assets": assets}
	}
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/releases" {
			all := []any{}
			for _, r := range releases {
				all = append(all, describe(r))
			}
			_ = json.NewEncoder(w).Encode(all)
			return
		}
		for _, r := range releases {
			latest := req.URL.Path == "/releases/latest" && !strings.Contains(r.tag, "-")
			if latest || req.URL.Path == "/releases/tags/"+r.tag {
				_ = json.NewEncoder(w).Encode(describe(r))
				return
			}
			if name, ok := strings.CutPrefix(req.URL.Path, "/dl/"+r.tag+"/"); ok && r.files[name] != nil {
				*downloads++
				_, _ = w.Write(r.files[name])
				return
			}
		}
		http.NotFound(w, req)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, downloads
}

// installFake deja un dots de mentira y su atajo ds en un directorio temporal.
func installFake(t *testing.T, version string) (target string) {
	t.Helper()
	dir := t.TempDir()
	target = filepath.Join(dir, "dots")
	if err := os.WriteFile(target, fakeDots(version), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("dots", filepath.Join(dir, "ds")); err != nil {
		t.Fatal(err)
	}
	return target
}

// wantInstalled comprueba qué versión ha quedado, que ds sigue apuntando a ella y que no
// hay restos.
func wantInstalled(t *testing.T, target, version string) {
	t.Helper()
	for _, name := range []string{"dots", "ds"} {
		data, err := os.ReadFile(filepath.Join(filepath.Dir(target), name))
		if err != nil || !bytes.Equal(data, fakeDots(version)) {
			t.Errorf("%s debería ser la %s; es %q (%v)", name, version, data, err)
		}
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("dots debería ser ejecutable: %v (%v)", info.Mode(), err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(target)); len(entries) != 2 {
		t.Errorf("quedan restos: %v", entries)
	}
}

// testUpdater es un self update sobre un servidor de mentira, sin nadie a quien
// preguntar.
func testUpdater(t *testing.T, api, target, current string) selfUpdater {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	return selfUpdater{
		current: current, api: api, goos: "linux", goarch: runtime.GOARCH,
		executable: func() (string, error) { return target, nil },
		confirm:    func(string) (bool, bool) { return false, false },
	}
}

// setFlag pone un flag global durante el test.
func setFlag(t *testing.T, flag *bool) {
	t.Helper()
	old := *flag
	*flag = true
	t.Cleanup(func() { *flag = old })
}

func runSelfUpdate(t *testing.T, u selfUpdater, wanted string) (string, error) {
	t.Helper()
	var err error
	out := captureStdout(t, func() { err = u.run(context.Background(), wanted) })
	return out, err
}

func wantText(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("falta %q en:\n%s", want, got)
	}
}

func TestSelfUpdateInstallsTheLatest(t *testing.T) {
	api, _ := serveReleases(t, newFakeRelease(t, "v1.2.0"), newFakeRelease(t, "v1.0.0"))
	target := installFake(t, "1.0.0")
	u := testUpdater(t, api, target, "1.0.0")
	// Ni sin init ni con el estado roto se deja de poder actualizar.
	state := filepath.Join(os.Getenv("XDG_STATE_HOME"), "dotsmithy", "state.yaml")
	if err := os.MkdirAll(filepath.Dir(state), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state, []byte("campo_del_futuro: [roto"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runSelfUpdate(t, u, "")
	if err != nil {
		t.Fatal(err)
	}
	wantInstalled(t, target, "1.2.0")
	wantText(t, out, "checksum comprobado")
	wantText(t, out, "listo: v1.0.0 → v1.2.0")
	wantText(t, out, "dots update")

	logs, _ := filepath.Glob(filepath.Join(os.Getenv("XDG_STATE_HOME"), "dotsmithy", "logs", "*-self-update.log"))
	if len(logs) != 1 {
		t.Fatalf("quiero un log, hay %v", logs)
	}
	if data, _ := os.ReadFile(logs[0]); !strings.Contains(string(data), "(dots "+version+")") {
		t.Errorf("la cabecera del log no debería hablar de ningún perfil:\n%s", data)
	}
}

func TestSelfUpdateWithNothingToDo(t *testing.T) {
	cases := map[string]struct{ current, wanted, want string }{
		"al día":                   {"1.0.0", "", "ya tienes la última, la v1.0.0"},
		"candidata, final antigua": {"1.1.0-rc.1", "", "no hay ninguna final ni candidata más nueva"},
		"beta":                     {"1.2.0-beta.termux.1", "", "solo miro las actualizaciones de «termux»"},
		"se pide la que ya está":   {"1.0.0", "v1.0.0", "ya tienes la v1.0.0"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			api, downloads := serveReleases(t, newFakeRelease(t, "v1.0.0"))
			target := installFake(t, tc.current)
			out, err := runSelfUpdate(t, testUpdater(t, api, target, tc.current), tc.wanted)
			if err != nil {
				t.Fatal(err)
			}
			wantText(t, out, tc.want)
			wantInstalled(t, target, tc.current)
			if *downloads != 0 {
				t.Error("no debería bajar nada")
			}
		})
	}
}

// Desde una candidata o una beta siempre se pregunta, menos con --yes.
func TestSelfUpdateAsks(t *testing.T) {
	cases := map[string]struct {
		current, offered string
		answer, asked    bool
		yesFlag          bool
		installs         bool
		want             string
	}{
		"candidata, sí":               {"1.1.0-rc.1", "v1.1.0-rc.2", true, true, false, true, "listo: v1.1.0-rc.1 → v1.1.0-rc.2"},
		"candidata, no":               {"1.1.0-rc.1", "v1.1.0-rc.2", false, true, false, false, "vale, no la instalo"},
		"candidata a final, no":       {"1.1.0-rc.1", "v1.1.0", false, true, false, false, "sigues con la v1.1.0-rc.1"},
		"beta, sí":                    {"1.2.0-beta.termux.1", "v1.2.0-beta.termux.2", true, true, false, true, "versión en desarrollo"},
		"sin nadie a quien preguntar": {"1.1.0-rc.1", "v1.1.0-rc.2", false, false, false, false, "dots self update v1.1.0-rc.2"},
		"sin nadie, con --yes":        {"1.1.0-rc.1", "v1.1.0-rc.2", false, false, true, true, "listo:"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if tc.yesFlag {
				setFlag(t, &assumeYes)
			}
			api, _ := serveReleases(t, newFakeRelease(t, tc.offered), newFakeRelease(t, "v1.0.0"))
			target := installFake(t, tc.current)
			u := testUpdater(t, api, target, tc.current)
			questions := 0
			u.confirm = func(q string) (bool, bool) {
				questions++
				wantText(t, q, tc.offered)
				return tc.answer, tc.asked
			}
			out, err := runSelfUpdate(t, u, "")
			if err != nil {
				t.Fatal(err)
			}
			wantText(t, out, tc.want)
			if (questions == 0) != tc.yesFlag {
				t.Errorf("ha preguntado %d veces", questions)
			}
			if tc.installs {
				wantInstalled(t, target, strings.TrimPrefix(tc.offered, "v"))
			} else {
				wantInstalled(t, target, tc.current)
			}
		})
	}
}

func TestSelfUpdateToAGivenVersion(t *testing.T) {
	for _, wanted := range []string{"v1.1.0-rc.2", "1.1.0-rc.2"} {
		api, _ := serveReleases(t, newFakeRelease(t, "v1.1.0-rc.2"), newFakeRelease(t, "v1.0.0"))
		target := installFake(t, "1.0.0")
		u := testUpdater(t, api, target, "1.0.0")
		u.confirm = func(string) (bool, bool) { t.Error("ya se ha elegido: no hay nada que preguntar"); return false, true }
		if _, err := runSelfUpdate(t, u, wanted); err != nil {
			t.Fatal(err)
		}
		wantInstalled(t, target, "1.1.0-rc.2")
	}
}

func TestSelfUpdateRefuses(t *testing.T) {
	cases := map[string]struct{ current, wanted, want string }{
		"una anterior":              {"1.1.0", "v1.0.0", "DOTS_VERSION=v1.0.0 bash"},
		"la final, desde una rc":    {"1.1.0-rc.1", "v1.0.0", "yo no bajo de versión"},
		"beta desde su candidata":   {"1.2.0-rc.1", "v1.2.0-beta.termux.3", "yo no bajo de versión"},
		"betas distintas":           {"1.2.0-beta.managed.1", "v1.2.0-beta.termux.3", "funcionalidades distintas"},
		"una que no existe":         {"1.0.0", "v9.9.9", "no existe la v9.9.9"},
		"algo que no es versión":    {"1.0.0", "pepe", `no entiendo la versión "pepe"`},
		"compilado a mano":          {"dev", "", "compilado a mano"},
		"compilado a mano, con una": {"dev", "v1.0.0", "DOTS_VERSION=v1.0.0 bash"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			setFlag(t, &assumeYes) // tampoco con --yes
			api, downloads := serveReleases(t, newFakeRelease(t, "v1.0.0"), newFakeRelease(t, "v1.2.0-beta.termux.3"))
			target := installFake(t, tc.current)
			_, err := runSelfUpdate(t, testUpdater(t, api, target, tc.current), tc.wanted)
			if err == nil {
				t.Fatal("debería negarse")
			}
			wantText(t, err.Error(), tc.want)
			wantInstalled(t, target, tc.current)
			if *downloads != 0 {
				t.Error("no debería bajar nada")
			}
		})
	}
}

// Si algo falla, en el punto que sea, sigue el dots de antes y no quedan restos.
func TestSelfUpdateFailureChangesNothing(t *testing.T) {
	name := packageFor(t, "v1.2.0")
	// withPackage cambia el paquete por otro con su checksum correcto.
	withPackage := func(r fakeRelease, pkg []byte) {
		r.files[name] = pkg
		r.files["checksums.txt"] = []byte(fmt.Sprintf("%x  %s\n", sha256.Sum256(pkg), name))
	}
	cases := map[string]struct {
		breakIt func(r fakeRelease)
		want    string
	}{
		"checksum malo":                 {func(r fakeRelease) { r.files[name] = tarGz(t, "dots", fakeDots("6.6.6")) }, "no coincide"},
		"sin checksums.txt":             {func(r fakeRelease) { delete(r.files, "checksums.txt") }, "no trae checksums.txt"},
		"checksums.txt no se baja":      {func(r fakeRelease) { r.files["checksums.txt"] = nil }, "no he podido bajar checksums.txt"},
		"paquete sin listar":            {func(r fakeRelease) { r.files["checksums.txt"] = []byte("abc  install.sh\n") }, "no aparece en checksums.txt"},
		"paquete que no se baja":        {func(r fakeRelease) { r.files[name] = nil }, "no he podido bajar " + name},
		"sin paquete para esta máquina": {func(r fakeRelease) { delete(r.files, name) }, "no tiene paquete para linux/" + runtime.GOARCH},
		"paquete roto":                  {func(r fakeRelease) { withPackage(r, []byte("no soy un tar.gz")) }, "el paquete está roto"},
		"paquete cortado":               {func(r fakeRelease) { withPackage(r, r.files[name][:len(r.files[name])/2]) }, "el paquete está roto"},
		"paquete sin el binario":        {func(r fakeRelease) { withPackage(r, tarGz(t, "otro/dots", fakeDots("1.2.0"))) }, "no trae el binario"},
		"binario que no arranca":        {func(r fakeRelease) { withPackage(r, tarGz(t, "dots", []byte("#!/bin/sh\nexit 1\n"))) }, "no arranca en esta máquina"},
		"binario de otra versión":       {func(r fakeRelease) { withPackage(r, tarGz(t, "dots", fakeDots("1.1.9"))) }, "dice ser \"dots 1.1.9\""},
	}
	for label, tc := range cases {
		t.Run(label, func(t *testing.T) {
			release := newFakeRelease(t, "v1.2.0")
			tc.breakIt(release)
			api, _ := serveReleases(t, release)
			target := installFake(t, "1.0.0")
			_, err := runSelfUpdate(t, testUpdater(t, api, target, "1.0.0"), "")
			if err == nil {
				t.Fatal("debería fallar")
			}
			wantText(t, err.Error(), tc.want)
			wantInstalled(t, target, "1.0.0")
		})
	}
}

func TestSelfUpdateWithoutPermission(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root puede escribir en todas partes")
	}
	api, downloads := serveReleases(t, newFakeRelease(t, "v1.2.0"))
	target := installFake(t, "1.0.0")
	dir := filepath.Dir(target)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	_, err := runSelfUpdate(t, testUpdater(t, api, target, "1.0.0"), "")
	if err == nil {
		t.Fatal("debería fallar")
	}
	wantText(t, err.Error(), "no puedo escribir en "+dir)
	wantText(t, err.Error(), "sigues con la v1.0.0")
	wantInstalled(t, target, "1.0.0")
	if *downloads != 0 {
		t.Error("sin permiso no hace falta bajar nada")
	}
}

func TestSelfUpdateDryRun(t *testing.T) {
	setFlag(t, &dryRun)
	for current, want := range map[string]string{
		"1.0.0":      "instalaría la v1.2.0",
		"1.2.0-rc.1": "te preguntaría si instalar la v1.2.0",
	} {
		api, downloads := serveReleases(t, newFakeRelease(t, "v1.2.0"))
		target := installFake(t, current)
		out, err := runSelfUpdate(t, testUpdater(t, api, target, current), "")
		if err != nil {
			t.Fatal(err)
		}
		wantText(t, out, want)
		wantInstalled(t, target, current)
		if *downloads != 0 || countLogs(t) != 0 {
			t.Error("en dry-run no se baja nada ni se deja log")
		}
	}
}

func TestConfirmOn(t *testing.T) {
	for answer, want := range map[string]bool{
		"s\n": true, "Sí\n": true, "yes\n": true, "quizás\ns\n": true,
		"\n": false, "n\n": false, "": false, "s": false, // sin terminar la línea no es una respuesta
	} {
		if got := confirmOn(&fakeTTY{Reader: strings.NewReader(answer)}, "¿Sigo?"); got != want {
			t.Errorf("%q: quiero %v, tengo %v", answer, want, got)
		}
	}
}

// El instalador tiene que ir al mismo sitio del que sale este dots.
func TestInstallerCommand(t *testing.T) {
	t.Setenv("HOME", "/home/tu")
	for want, got := range map[string]string{
		"install.sh | bash":                                       installerCommand("/home/tu/.local/bin/dots", ""),
		"install.sh | DOTS_VERSION=v1.0.0 bash":                   installerCommand("/home/tu/.local/bin/dots", "1.0.0"),
		"install.sh | DOTS_BIN='/opt/mis cosas' bash":             installerCommand("/opt/mis cosas/dots", "$(rm)"),
		"install.sh | DOTS_BIN='/opt' DOTS_VERSION=v1.0.0-rc.1 b": installerCommand("/opt/dots", "v1.0.0-rc.1"),
	} {
		wantText(t, got, want)
	}
}

func TestSelfUpdateIsSuggested(t *testing.T) {
	for _, typed := range []string{"upgrade", "self-update"} {
		err := subcommandArgs(rootCmd, []string{typed})
		if err == nil {
			t.Fatalf("%s no es un comando", typed)
		}
		wantText(t, err.Error(), "¿querías decir «dots self update»?")
	}
}

// Los dots ya instalados le piden «--version» a la versión nueva antes de cambiarse por
// ella, y esperan justo esto. Si cambia, no se podrán actualizar.
func TestVersionOutputIsAContract(t *testing.T) {
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetArgs([]string{"--version"})
	t.Cleanup(func() {
		rootCmd.SetOut(nil)
		rootCmd.SetArgs(nil)
		_ = rootCmd.Flags().Set("version", "false")
	})
	if err := rootCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if want := "dots " + version + "\n"; out.String() != want {
		t.Errorf("«dots --version» tiene que decir %q y dice %q: los dots ya instalados cuentan con ello", want, out.String())
	}
}

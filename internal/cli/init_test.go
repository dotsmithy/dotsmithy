package cli

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// writeMinimalContent crea un contenido local mínimo (dots.yaml + un dotfile) y
// devuelve su ruta. Sirve para probar init con --content (sin red).
func writeMinimalContent(t *testing.T) string {
	t.Helper()
	content := t.TempDir()
	manifest := "version: 1\nprofiles: { laptop: { description: t, machine: laptop } }\n"
	if err := os.WriteFile(filepath.Join(content, "dots.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	// La capa de la máquina tiene que existir aunque esté vacía.
	if err := os.MkdirAll(filepath.Join(content, "machines", "laptop"), 0o755); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(content, "shared", "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".bashrc"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return content
}

// runInit ejecuta el comando init con los args dados, aislando HOME y XDG en
// directorios temporales. Devuelve (homeDir, xdgStateDir) para las asserts.
func runInit(t *testing.T, dry bool, args ...string) (string, string) {
	t.Helper()
	home, xdg := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", xdg)

	// dryRun es un flag global (lo pone la raíz); en el test lo fijamos a mano.
	old := dryRun
	dryRun = dry
	t.Cleanup(func() { dryRun = old })

	cmd := newInitCmd()
	cmd.SetArgs(args)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("init falló: %v", err)
	}
	return home, xdg
}

func TestInitDryRunNoTocaDisco(t *testing.T) {
	content := writeMinimalContent(t)
	home, xdg := runInit(t, true, "--profile", "laptop", "--content", content)

	if _, err := os.Stat(filepath.Join(xdg, "dotsmithy", "state.yaml")); !os.IsNotExist(err) {
		t.Error("en dry-run NO debería escribirse el estado")
	}
	if _, err := os.Lstat(filepath.Join(home, ".bashrc")); !os.IsNotExist(err) {
		t.Error("en dry-run NO debería crearse el symlink")
	}
}

func TestInitAplicaYGuardaEstado(t *testing.T) {
	content := writeMinimalContent(t)
	home, xdg := runInit(t, false, "--profile", "laptop", "--content", content)

	// Estado escrito con el perfil correcto.
	data, err := os.ReadFile(filepath.Join(xdg, "dotsmithy", "state.yaml"))
	if err != nil {
		t.Fatalf("debería haberse escrito el estado: %v", err)
	}
	if !strings.Contains(string(data), "profile: laptop") {
		t.Errorf("el estado no tiene el perfil esperado:\n%s", data)
	}
	// Symlink creado.
	if _, err := os.Lstat(filepath.Join(home, ".bashrc")); err != nil {
		t.Errorf("debería haberse creado el symlink: %v", err)
	}
}

func TestDefaultContentDirRespetaXDG(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_DATA_HOME", tmp)
	got, err := defaultContentDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(tmp, "dotsmithy", "content")
	if got != want {
		t.Errorf("defaultContentDir: quiero %q, tengo %q", want, got)
	}
}

func TestDefaultContentDirKeepsLegacyClone(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_DATA_HOME", tmp)
	old, current := filepath.Join(tmp, "dots", "content"), filepath.Join(tmp, "dotsmithy", "content")
	want := func(want string) {
		t.Helper()
		if got, err := defaultContentDir(); err != nil || got != want {
			t.Errorf("quiero %q, tengo %q (%v)", want, got, err)
		}
	}
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	want(current) // lo que hay en el antiguo no es un repo
	if err := os.Mkdir(filepath.Join(old, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	want(old)
	if err := os.MkdirAll(current, 0o755); err != nil {
		t.Fatal(err)
	}
	want(current) // con los dos, manda el nuevo
}

func TestCloneOrReuseReutilizaRepoExistente(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "content")
	// Simula un repo ya clonado: dest con un .git.
	if err := os.MkdirAll(filepath.Join(dest, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	// No debe intentar clonar (no hay red aquí); reutiliza y devuelve nil.
	if err := cloneOrReuse(nil, "git@github.com:x/inexistente.git", "", dest); err != nil {
		t.Errorf("esperaba reutilizar sin error, tengo: %v", err)
	}
}

func TestCloneOrReuseChocaConDirNoRepo(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "content")
	// dest existe pero NO es un repo git (hay un fichero suelto).
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "algo.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cloneOrReuse(nil, "git@github.com:x/y.git", "", dest); err == nil {
		t.Error("esperaba error por dir no-repo en medio")
	}
}

func TestCloneOrReuseDevuelveElErrorDeGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no hay git; salto")
	}
	dest := filepath.Join(t.TempDir(), "content")
	// Un remoto local que no existe: git falla, y no es un problema de permisos.
	err := cloneOrReuse(nil, filepath.Join(t.TempDir(), "no-existe"), "", dest)
	var ce *cloneError
	if !errors.As(err, &ce) {
		t.Fatalf("esperaba un cloneError, tengo %v", err)
	}
	if ce.stderr == "" {
		t.Error("debería guardar lo que git escribió en stderr")
	}
	if ce.accessDenied() {
		t.Error("un remoto inexistente no es un problema de permisos")
	}
}

// makeContentRepo crea un repo git local con dos ramas (main y pruebas), cada una
// con un fichero distinto, para probar el clone con y sin --branch sin red.
func makeContentRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.email=t@e", "-c", "user.name=t"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "en-main"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "main")
	run("switch", "-q", "-c", "pruebas")
	if err := os.WriteFile(filepath.Join(repo, "en-pruebas"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "pruebas")
	run("switch", "-q", "main")
	return repo
}

func TestCloneOrReuseClonaLaRamaPedida(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no hay git; salto")
	}
	repo := makeContentRepo(t)

	// Sin rama: la principal del repo.
	dest := filepath.Join(t.TempDir(), "content")
	if err := cloneOrReuse(nil, repo, "", dest); err != nil {
		t.Fatal(err)
	}
	if got := gitOutput(dest, "rev-parse", "--abbrev-ref", "HEAD"); got != "main" {
		t.Errorf("sin --branch quiero main, tengo %q", got)
	}

	// Con rama: esa, con su contenido.
	dest = filepath.Join(t.TempDir(), "content")
	if err := cloneOrReuse(nil, repo, "pruebas", dest); err != nil {
		t.Fatal(err)
	}
	if got := gitOutput(dest, "rev-parse", "--abbrev-ref", "HEAD"); got != "pruebas" {
		t.Errorf("con --branch pruebas quiero pruebas, tengo %q", got)
	}
	if _, err := os.Stat(filepath.Join(dest, "en-pruebas")); err != nil {
		t.Error("debería tener el fichero de la rama pruebas")
	}

	// Reutilizar pidiendo otra rama: no la cambia (solo avisa).
	if err := cloneOrReuse(nil, repo, "main", dest); err != nil {
		t.Fatal(err)
	}
	if got := gitOutput(dest, "rev-parse", "--abbrev-ref", "HEAD"); got != "pruebas" {
		t.Errorf("al reutilizar no debería cambiar de rama; tengo %q", got)
	}
}

func TestCloneOrReuseRamaInexistente(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no hay git; salto")
	}
	err := cloneOrReuse(nil, makeContentRepo(t), "no-existe", filepath.Join(t.TempDir(), "content"))
	var ce *cloneError
	if !errors.As(err, &ce) || ce.accessDenied() {
		t.Errorf("una rama que no existe es un fallo del clone, no de permisos; tengo %v", err)
	}
}

func TestInitBranchSoloConRemote(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	// Los flags de rootCmd sobreviven entre tests: dejamos --branch y --content
	// vacíos al acabar para no contaminar a los siguientes.
	t.Cleanup(func() {
		if initCmd, _, err := rootCmd.Find([]string{"init"}); err == nil {
			_ = initCmd.Flags().Set("branch", "")
			_ = initCmd.Flags().Set("content", "")
		}
	})
	_, err := runRoot(t, "init", "--profile", "x", "--content", t.TempDir(), "--branch", "pruebas")
	if err == nil || !strings.Contains(err.Error(), "--branch solo vale al clonar con --remote") {
		t.Errorf("esperaba que rechazara --branch con --content; tengo %v", err)
	}
}

package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "state.yaml")
	in := &State{Profile: "laptop", Content: "/home/x/content", Remote: "git@github.com:x/c.git"}
	if err := Save(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if *out != *in {
		t.Errorf("round-trip: guardé %+v, leí %+v", in, out)
	}
	// El fichero lleva la cabecera de aviso.
	data, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(data), "# Estado local de dotsmithy") {
		t.Errorf("falta la cabecera de aviso; contenido:\n%s", data)
	}
}

func TestRemoteOmitidoSiVacio(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.yaml")
	if err := Save(path, &State{Profile: "laptop", Content: "/c"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "remote:") {
		t.Errorf("remote vacío no debería serializarse; contenido:\n%s", data)
	}
}

func TestDefaultPathRespetaXDG(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", tmp)
	got, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(tmp, "dotsmithy", "state.yaml")
	if got != want {
		t.Errorf("DefaultPath: quiero %q, tengo %q", want, got)
	}
}

func TestLoadDefaultNoExiste(t *testing.T) {
	// XDG apuntando a un tmp vacío: no hay estado todavía.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	s, found, err := LoadDefault()
	if err != nil {
		t.Fatalf("no esperaba error cuando falta el estado: %v", err)
	}
	if found {
		t.Error("found debería ser false cuando no hay estado")
	}
	if s != nil {
		t.Error("s debería ser nil cuando no hay estado")
	}
}

func TestLoadDefaultExiste(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", tmp)
	if err := SaveDefault(&State{Profile: "laptop", Content: "/c"}); err != nil {
		t.Fatal(err)
	}
	s, found, err := LoadDefault()
	if err != nil || !found {
		t.Fatalf("esperaba encontrarlo: found=%v err=%v", found, err)
	}
	if s.Profile != "laptop" {
		t.Errorf("perfil: quiero laptop, tengo %q", s.Profile)
	}
}

func TestLoadCorrupto(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.yaml")
	// Campo desconocido: debe fallar (decodificación estricta).
	if err := os.WriteFile(path, []byte("profile: x\nbasura: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("esperaba error por estado corrupto")
	}
}

// legacyState deja un estado en la ruta antigua, como el de una máquina montada con la
// v1.0. Devuelve la ruta antigua y la nueva.
func legacyState(t *testing.T, body string) (old, current string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	old, err := legacyPath()
	if err != nil {
		t.Fatal(err)
	}
	if current, err = DefaultPath(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return old, current
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestLoadDefaultReadsLegacyWithoutMovingIt(t *testing.T) {
	old, current := legacyState(t, "profile: laptop\ncontent: /c\n")
	s, found, err := LoadDefault()
	if err != nil || !found || s.Profile != "laptop" {
		t.Fatalf("esperaba leer el antiguo: s=%+v found=%v err=%v", s, found, err)
	}
	if !exists(old) || exists(current) {
		t.Error("leer no debería mover el estado")
	}
}

func TestMigrateDefault(t *testing.T) {
	old, current := legacyState(t, "profile: laptop\ncontent: /c\nremote: r\n")
	path, moved, err := MigrateDefault()
	if err != nil || !moved || path != current {
		t.Fatalf("path=%q moved=%v err=%v", path, moved, err)
	}
	s, err := Load(current)
	if err != nil || *s != (State{Profile: "laptop", Content: "/c", Remote: "r"}) {
		t.Errorf("estado movido: %+v, %v", s, err)
	}
	if exists(old) {
		t.Error("el antiguo debería haberse quitado")
	}
	if exists(filepath.Dir(old)) {
		t.Error("su carpeta se ha quedado vacía y debería haberse quitado")
	}
	if _, moved, err := MigrateDefault(); moved || err != nil {
		t.Errorf("la segunda vez no hay nada que mover: moved=%v err=%v", moved, err)
	}
}

func TestMigrateDefaultKeepsCorruptLegacy(t *testing.T) {
	old, current := legacyState(t, "basura: [")
	if _, moved, err := MigrateDefault(); moved || err == nil {
		t.Errorf("un estado roto no se mueve: moved=%v err=%v", moved, err)
	}
	if !exists(old) || exists(current) {
		t.Error("el antiguo debería seguir en su sitio")
	}
}

func TestCurrentStateWinsOverLegacy(t *testing.T) {
	old, _ := legacyState(t, "profile: viejo\ncontent: /v\n")
	path, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(path, &State{Profile: "nuevo", Content: "/n"}); err != nil {
		t.Fatal(err)
	}
	if s, _, err := LoadDefault(); err != nil || s.Profile != "nuevo" {
		t.Errorf("manda el nuevo: %+v, %v", s, err)
	}
	// Guardar (dots init) quita el antiguo, para que no queden dos.
	if err := SaveDefault(&State{Profile: "nuevo", Content: "/n"}); err != nil {
		t.Fatal(err)
	}
	if exists(old) {
		t.Error("al guardar debería quitarse el antiguo")
	}
}

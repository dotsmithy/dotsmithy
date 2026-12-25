package config

import (
	"os"
	"path/filepath"
	"testing"
)

// writeConfig deja text como config.yaml en un directorio temporal.
func writeConfig(t *testing.T, text string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "dotsmithy", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadSinFichero(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c, err := Load()
	if err != nil || c.Icons != "" || !c.ShowBar() {
		t.Errorf("sin fichero quiero los valores por defecto; tengo %+v, %v", c, err)
	}
}

func TestLoad(t *testing.T) {
	// Un campo desconocido no molesta: puede ser de un motor más nuevo.
	writeConfig(t, "icons: emoji\nbar: false\nfuture: 1\n")
	c, err := Load()
	if err != nil || c.Icons != IconsEmoji || c.ShowBar() {
		t.Errorf("tengo %+v, %v", c, err)
	}
}

func TestLoadConErrores(t *testing.T) {
	for _, text := range []string{"icons: [", "icons: colorines\n"} {
		writeConfig(t, text)
		if c, err := Load(); err == nil || c.Icons != "" {
			t.Errorf("%q debería dar error y dejar los iconos sin elegir; tengo %+v, %v", text, c, err)
		}
	}
}

func TestSaveIconsRespetaLoQueHay(t *testing.T) {
	path := writeConfig(t, "# mi comentario\nbar: false")
	if err := SaveIcons(IconsEmoji); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if want := "# mi comentario\nbar: false\nicons: emoji\n"; string(got) != want {
		t.Errorf("quiero %q, tengo %q", want, got)
	}
}

func TestSaveIconsCreaElFichero(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "nuevo"))
	if err := SaveIcons(IconsSymbols); err != nil {
		t.Fatal(err)
	}
	if c, err := Load(); err != nil || c.Icons != IconsSymbols {
		t.Errorf("tengo %+v, %v", c, err)
	}
}

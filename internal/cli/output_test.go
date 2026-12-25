package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.kreikol.dev/dotsmithy/internal/config"
)

// TestMain aparta los logs de los tests: sin esto acabarían en el HOME de verdad.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "dots-cli-test-*")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_STATE_HOME", dir)
	os.Unsetenv(iconsVar)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// fakeTTY hace de terminal: lo que se contesta y lo que se ha escrito.
type fakeTTY struct {
	io.Reader
	strings.Builder
}

func TestAskIcons(t *testing.T) {
	cases := map[string]struct {
		answer string
		keepNo bool
		want   string // lo que queda en config.yaml
	}{
		"sí en init":                {"s\n", false, config.IconsEmoji},
		"sí en update":              {"Sí\n", true, config.IconsEmoji},
		"no en init, no se guarda":  {"n\n", false, ""},
		"no en update":              {"n\n", true, config.IconsSymbols},
		"Intro es que no":           {"\n", true, config.IconsSymbols},
		"no se entiende y repite":   {"quizás\ns\n", true, config.IconsEmoji},
		"sin respuesta (Ctrl+D)":    {"", true, ""},
		"a medias y sin terminarla": {"s", true, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			if err := askIconsOn(&fakeTTY{Reader: strings.NewReader(tc.answer)}, tc.keepNo); err != nil {
				t.Fatal(err)
			}
			if cfg, err := config.Load(); err != nil || cfg.Icons != tc.want {
				t.Errorf("quiero %q, tengo %q (%v)", tc.want, cfg.Icons, err)
			}
		})
	}
}

func TestChooseIcons(t *testing.T) {
	cases := map[string]struct {
		env, saved, term string
		want             string
		wantErr          bool
	}{
		"sin elegir":                  {"", "", "xterm", config.IconsSymbols, false},
		"guardado":                    {"", "emoji", "xterm", config.IconsEmoji, false},
		"la terminal no puede":        {"", "emoji", "linux", config.IconsSymbols, false},
		"manda la variable":           {"symbols", "emoji", "xterm", config.IconsSymbols, false},
		"variable, aunque sea linux":  {"emoji", "", "linux", config.IconsEmoji, false},
		"variable que no se entiende": {"si", "emoji", "xterm", config.IconsEmoji, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv(iconsVar, tc.env)
			t.Setenv("TERM", tc.term)
			t.Setenv("LC_ALL", "C.UTF-8")
			got, err := chooseIcons(config.Config{Icons: tc.saved})
			if got != tc.want || (err != nil) != tc.wantErr {
				t.Errorf("tengo %q, %v", got, err)
			}
		})
	}
}

// countLogs cuenta los logs que hay en el XDG_STATE_HOME del test.
func countLogs(t *testing.T) int {
	t.Helper()
	logs, err := filepath.Glob(filepath.Join(os.Getenv("XDG_STATE_HOME"), "dotsmithy", "logs", "*.log"))
	if err != nil {
		t.Fatal(err)
	}
	return len(logs)
}

func TestInitDejaLogSalvoEnDryRun(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	content := writeMinimalContent(t)
	runInit(t, true, "--profile", "laptop", "--content", content)
	if n := countLogs(t); n != 0 {
		t.Errorf("en dry-run no se toca nada, tampoco el log; hay %d", n)
	}
	runInit(t, false, "--profile", "laptop", "--content", content)
	if n := countLogs(t); n != 1 {
		t.Errorf("quiero un log, hay %d", n)
	}
}

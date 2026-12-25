package selfupdate

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.kreikol.dev/dotsmithy/internal/version"
)

// printExecutable hace que el binario de los tests, en vez de pasarlos, diga qué ruta
// cree que tiene. Es la forma de probar Executable lanzándolo por un symlink.
const printExecutable = "DOTS_TEST_PRINT_EXECUTABLE"

func TestMain(m *testing.M) {
	if os.Getenv(printExecutable) != "" {
		exe, err := Executable()
		fmt.Print(exe)
		if err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func mustParse(t *testing.T, s string) version.Version {
	t.Helper()
	v, err := version.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestExecutableResolvesTheAlias(t *testing.T) {
	self, err := Executable()
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "ds")
	if err := os.Symlink(self, alias); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(alias)
	cmd.Env = append(os.Environ(), printExecutable+"=1")
	if out, err := cmd.Output(); err != nil || string(out) != self {
		t.Errorf("lanzado por el enlace quiero %s, tengo %s (%v)", self, out, err)
	}
}

func TestNewer(t *testing.T) {
	cases := map[string]struct {
		current   string
		published []string // la primera final es la «latest» de GitHub
		want      string   // vacío: nada más nuevo
	}{
		"final, hay otra":                      {"v1.0.0", []string{"v1.1.0", "v1.0.0"}, "v1.1.0"},
		"final, al día":                        {"v1.0.0", []string{"v1.0.0"}, ""},
		"final, no mira candidatas ni betas":   {"v1.0.0", []string{"v1.1.0-rc.2", "v1.1.0-beta.termux.1", "v1.0.0"}, ""},
		"final más nueva que la publicada":     {"v1.0.1", []string{"v1.0.0"}, ""},
		"final, por números y no por texto":    {"v1.9.0", []string{"v1.10.0"}, "v1.10.0"},
		"candidata, la final es anterior":      {"v1.1.0-rc.1", []string{"v1.1.0-rc.1", "v1.0.0"}, ""},
		"candidata, hay otra":                  {"v1.1.0-rc.1", []string{"v1.1.0-rc.2", "v1.0.0"}, "v1.1.0-rc.2"},
		"candidata, rc.10 va después de rc.9":  {"v1.1.0-rc.9", []string{"v1.1.0-rc.9", "v1.1.0-rc.10", "v1.1.0-rc.8"}, "v1.1.0-rc.10"},
		"candidata, sale su final":             {"v1.1.0-rc.2", []string{"v1.1.0", "v1.1.0-rc.3"}, "v1.1.0"},
		"candidata, la final va antes":         {"v1.1.0-rc.2", []string{"v1.2.0-rc.1", "v1.1.0"}, "v1.1.0"},
		"candidata, no mira betas":             {"v1.1.0-rc.2", []string{"v1.2.0-beta.termux.1", "v1.0.0"}, ""},
		"beta, hay otra de la suya":            {"v1.2.0-beta.termux.3", []string{"v1.2.0-beta.termux.10", "v1.2.0-beta.termux.4"}, "v1.2.0-beta.termux.10"},
		"beta, solo mira las suyas":            {"v1.2.0-beta.termux.3", []string{"v1.2.0", "v1.2.0-rc.1", "v1.2.0-beta.zsh.9"}, ""},
		"versiones con un formato desconocido": {"v1.1.0-rc.1", []string{"nightly", "v1.1.0-otra.5", "v1.0.0"}, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			asJSON := func(tag string) string { return fmt.Sprintf(`{"tag_name":%q,"assets":[]}`, tag) }
			var all []string
			latest := ""
			for _, tag := range tc.published {
				all = append(all, asJSON(tag))
				if v, err := version.Parse(tag); latest == "" && err == nil && v.Final() {
					latest = asJSON(tag)
				}
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/releases/latest":
					fmt.Fprint(w, latest)
				case "/releases":
					fmt.Fprintf(w, "[%s]", strings.Join(all, ","))
				}
			}))
			defer srv.Close()
			r, ok, err := NewClient(srv.URL, "x").Newer(context.Background(), mustParse(t, tc.current))
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if ok {
				got = r.Version.String()
			}
			if got != tc.want {
				t.Errorf("quiero %q, tengo %q", tc.want, got)
			}
		})
	}
}

// Cada fallo de GitHub se explica, y dice qué hacer.
func TestQueryErrors(t *testing.T) {
	cases := map[string]struct {
		handler http.HandlerFunc
		want    string
	}{
		"límite de peticiones": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", fmt.Sprint(time.Date(2030, 1, 1, 10, 30, 20, 0, time.Local).Unix()))
			w.WriteHeader(http.StatusForbidden)
		}, "Prueba otra vez a partir de las 10:31"},
		"demasiado seguido": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusTooManyRequests)
		}, "a partir de las "},
		"prohibido por otra cosa": {func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}, "403 Forbidden"},
		"GitHub caído": {func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		}, "502 Bad Gateway"},
		"respuesta que no es JSON": {func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, "<html>")
		}, "algo que no entiendo"},
		"no hay ninguna versión": {http.NotFound, "no hay ninguna versión final publicada"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()
			_, err := NewClient(srv.URL, "x").Latest(context.Background())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("quiero un error con %q, tengo %v", tc.want, err)
			}
		})
	}

	t.Run("sin red", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		srv.Close() // ya no contesta nadie
		_, err := NewClient(srv.URL, "x").Latest(context.Background())
		if err == nil || !strings.Contains(err.Error(), "mira si tienes conexión") {
			t.Errorf("debería hablar de la conexión, tengo %v", err)
		}
	})
	t.Run("tarda demasiado", func(t *testing.T) {
		release := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
		defer srv.Close()
		defer close(release)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		_, err := NewClient(srv.URL, "x").Latest(ctx)
		if err == nil || !strings.Contains(err.Error(), "tarda demasiado") {
			t.Errorf("debería decir que tarda, tengo %v", err)
		}
	})
}

// Una descarga cifrada no puede acabar en una dirección sin cifrar.
func TestRedirectToPlainHTTPIsRefused(t *testing.T) {
	c := NewClient("https://example.invalid", "x")
	from, _ := http.NewRequest(http.MethodGet, "https://example.invalid/a", nil)
	to, _ := http.NewRequest(http.MethodGet, "http://example.invalid/a", nil)
	if err := c.http.CheckRedirect(to, []*http.Request{from}); err == nil {
		t.Error("debería negarse")
	}
}

func TestExpectedChecksum(t *testing.T) {
	sums := "aaa  otro_dots.tar.gz\nbbb  dots.tar.gz.sig\nccc *dots.tar.gz\nddd  install.sh"
	for name, want := range map[string]string{"dots.tar.gz": "ccc", "install.sh": "ddd", "tar.gz": "", "dots": ""} {
		if got := expectedChecksum(sums, name); got != want {
			t.Errorf("%s: quiero %q, tengo %q", name, want, got)
		}
	}
}

func TestDiscard(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dots")
	if err := os.WriteFile(target, []byte("viejo"), 0o755); err != nil {
		t.Fatal(err)
	}
	var s Staged
	s.Discard() // sin nada preparado, no hace nada
	if err := s.Prepare(target); err != nil {
		t.Fatal(err)
	}
	s.Discard()
	s.Discard()
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("quedan restos: %v", entries)
	}
	if err := s.Commit(); err == nil {
		t.Error("tras descartar no hay nada que poner")
	}
}

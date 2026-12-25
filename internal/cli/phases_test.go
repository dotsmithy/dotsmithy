package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.kreikol.dev/dotsmithy/internal/ui"
)

// captureStdout ejecuta fn y devuelve lo que ha salido por stdout, incluido lo
// que escriben los programas que lanza.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	old := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = old }()
	fn()
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// updateContent ejecuta update sobre content, con HOME y estado temporales.
func updateContent(t *testing.T, content string) (string, error) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cmd := newUpdateCmd()
	cmd.SetArgs([]string{"--profile", "laptop", "--content", content})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	var err error
	out := captureStdout(t, func() { err = cmd.Execute() })
	return out, err
}

func TestUpdateHookQueFalla(t *testing.T) {
	content := writeMinimalContent(t)
	dir := filepath.Join(content, "shared", "hooks", "post-link")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"10-ok.sh": "echo hola\n", "20-roto.sh": "exit 3\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	out, err := updateContent(t, content)
	var pe *ui.PhaseError
	if !errors.As(err, &pe) || pe.Index != 4 || pe.Total != 7 || pe.Phase != "Hooks post-link" {
		t.Fatalf("el error debería decir la fase 4 de 7; tengo %#v", err)
	}
	for _, want := range []string{
		"  ┌ shared/hooks/post-link/10-ok.sh\nhola\n  └ ✓ hecho\n",
		"✓ Enlaces                1 nuevo\n",
		"✗ Hooks post-link        ha fallado 20-roto.sh (1 de 2 ejecutados)\n",
		"- Paquetes               sin hacer\n",
		"- Recursos externos      sin hacer\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en:\n%s", want, out)
		}
	}
}

func TestUpdateExternalQueFallaNoAborta(t *testing.T) {
	for name, tc := range map[string]struct {
		external string
		advises  bool
	}{
		"al traerlo": {"type: git, repo: /no/existe", true},
		// El post no se reintenta con «dots externals», así que no se sugiere.
		"en su post": {"type: git, repo: REPO, post: post.sh", false},
	} {
		t.Run(name, func(t *testing.T) {
			content := writeMinimalContent(t)
			external := strings.Replace(tc.external, "REPO", makeContentRepo(t), 1)
			manifest := "version: 1\nprofiles: { laptop: { description: t, machine: laptop } }\n" +
				"layers: { shared: { externals: [ { dest: ~/x, ref: main, " + external + " } ] } }\n"
			if err := os.WriteFile(filepath.Join(content, "dots.yaml"), []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(content, "shared", "post.sh"), []byte("exit 1\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := updateContent(t, content)
			if err != nil {
				t.Fatalf("un external fallido no debería hacer fallar update: %v", err)
			}
			for _, want := range []string{"! Recursos externos      1 ha fallado: ~/x\n", "listo, pero con 1 aviso"} {
				if !strings.Contains(out, want) {
					t.Errorf("falta %q en:\n%s", want, out)
				}
			}
			if got := strings.Contains(out, "«dots externals»"); got != tc.advises {
				t.Errorf("¿sugiere «dots externals»? quiero %v, tengo %v:\n%s", tc.advises, got, out)
			}
		})
	}
}

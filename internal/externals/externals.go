package externals

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.kreikol.dev/dotsmithy/internal/hooks"
	"go.kreikol.dev/dotsmithy/internal/manifest"
	"go.kreikol.dev/dotsmithy/internal/stow"
	"go.kreikol.dev/dotsmithy/internal/ui"
)

// httpClient con timeout para las descargas de externals de tipo file.
var httpClient = &http.Client{Timeout: 60 * time.Second}

// Context es el contexto que se pasa al post de cada external: el mismo que el
// de los hooks (mismo contrato de variables de entorno), más DOTS_EXTERNAL_DEST
// por external.
type Context = hooks.Context

// Apply procesa todos los externals en modo best-effort: por cada uno hace el
// fetch y, si es nuevo o ha cambiado, ejecuta su post. Si uno falla (fetch o
// post), lo avisa y sigue con el resto. En dry-run solo informa. ph es la fase en
// marcha (puede ser nil).
func Apply(exts []manifest.External, ctx Context, dryRun bool, ph *ui.Phase) Result {
	var res Result
	for _, ext := range exts {
		changed, err := applyOne(ext, ctx, dryRun, ph)
		switch {
		case err != nil:
			var ge *gitError
			detail := ""
			if errors.As(err, &ge) {
				// Lo que ha dicho git va debajo: puede ocupar varias líneas.
				detail = ge.out
				err = fmt.Errorf("%s falló: %w", ge.op, ge.err)
			}
			var pe *postError
			res.PostFailed = res.PostFailed || errors.As(err, &pe)
			ph.Line(ui.Warn, fmt.Sprintf("%s: %v (sigo con el resto)", ext.Dest, err))
			ph.Detail(detail)
			res.Failed = append(res.Failed, ext.Dest)
		case changed:
			res.Changed++
		default:
			res.Same++
		}
	}
	return res
}

// Result es cómo ha ido la pasada de externals.
type Result struct {
	Changed int      // traídos o actualizados
	Same    int      // ya estaban al día
	Failed  []string // destinos de los que han fallado
	// PostFailed indica si alguno falló en su post, y no al traerlo.
	PostFailed bool
}

// gitError es el fallo de un comando de git, con lo que ha escrito.
type gitError struct {
	op  string // qué se estaba haciendo, ej. "clone"
	out string
	err error
}

func (e *gitError) Error() string { return fmt.Sprintf("%s falló: %v (%s)", e.op, e.err, e.out) }

func (e *gitError) Unwrap() error { return e.err }

// postError es el fallo del script post de un external.
type postError struct {
	post string
	err  error
}

func (e *postError) Error() string { return fmt.Sprintf("el post %s falló: %v", e.post, e.err) }

func (e *postError) Unwrap() error { return e.err }

// applyOne procesa un external: fetch + post si cambió. Devuelve si ha cambiado.
func applyOne(ext manifest.External, ctx Context, dryRun bool, ph *ui.Phase) (bool, error) {
	dest, err := stow.ExpandTarget(ext.Dest)
	if err != nil {
		return false, err
	}

	var changed bool
	switch ext.Type {
	case "git":
		changed, err = fetchGit(ext, dest, dryRun, ph)
	case "file":
		changed, err = fetchFile(ext, dest, dryRun, ph)
	default:
		return false, fmt.Errorf("type %q no soportado", ext.Type)
	}
	if err != nil {
		return false, err
	}

	if ext.Post == "" {
		return changed, nil
	}
	if dryRun {
		// En dry-run no se descarga nada, así que no se sabe si ha cambiado.
		ph.Line(ui.Info, fmt.Sprintf("ejecutaría su post si es nuevo o ha cambiado: %s", ext.Post))
		return false, nil
	}
	// El post corre al traerlo y cuando cambia.
	if !changed {
		return false, nil
	}
	return true, runPost(ext, ctx, dest, ph)
}

// fetchGit clona el repo si no está, o lo actualiza al ref si ya está. Devuelve
// si el HEAD ha cambiado respecto a antes (para decidir si re-ejecutar el post).
func fetchGit(ext manifest.External, dest string, dryRun bool, ph *ui.Phase) (bool, error) {
	if dryRun {
		ph.Line(ui.New, fmt.Sprintf("traería %s (%s) -> %s", ext.Repo, ext.Ref, dest))
		return false, nil
	}

	if !isGitRepo(dest) {
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return false, err
		}
		if out, err := git("clone", ext.Repo, dest); err != nil {
			return false, &gitError{op: "clone", out: out, err: err}
		}
		if ext.Ref != "" {
			if out, err := git("-C", dest, "checkout", "--quiet", ext.Ref); err != nil {
				return false, &gitError{op: fmt.Sprintf("checkout %q", ext.Ref), out: out, err: err}
			}
		}
		ph.Line(ui.New, fmt.Sprintf("clonado %s -> %s", ext.Repo, dest))
		return true, nil
	}

	old, _ := git("-C", dest, "rev-parse", "HEAD")
	if out, err := git("-C", dest, "fetch", "--prune", "origin"); err != nil {
		return false, &gitError{op: "fetch", out: out, err: err}
	}
	if ext.Ref != "" {
		if out, err := git("-C", dest, "checkout", "--force", "--quiet", ext.Ref); err != nil {
			return false, &gitError{op: fmt.Sprintf("checkout %q", ext.Ref), out: out, err: err}
		}
	}
	// Si el ref es una rama, avanzamos al remoto (fast-forward). Si es tag/commit
	// (HEAD separado), el merge no aplica y se ignora el error.
	_, _ = git("-C", dest, "merge", "--ff-only", "--quiet")
	newHead, _ := git("-C", dest, "rev-parse", "HEAD")

	changed := old != newHead
	if changed {
		ph.Line(ui.Changed, fmt.Sprintf("actualizado %s -> %s", ext.Repo, dest))
	} else {
		ph.Same(dest)
	}
	return changed, nil
}

// fetchFile descarga un fichero suelto al destino. Devuelve si el contenido ha
// cambiado respecto a lo que ya hubiera.
func fetchFile(ext manifest.External, dest string, dryRun bool, ph *ui.Phase) (bool, error) {
	if dryRun {
		ph.Line(ui.New, fmt.Sprintf("descargaría %s -> %s", ext.URL, dest))
		return false, nil
	}

	resp, err := httpClient.Get(ext.URL)
	if err != nil {
		return false, fmt.Errorf("descarga falló: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("descarga de %s: HTTP %d", ext.URL, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}

	if existing, err := os.ReadFile(dest); err == nil && bytes.Equal(existing, data) {
		ph.Same(dest)
		return false, nil
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return false, err
	}
	// Escritura atómica: temporal en el mismo dir + rename.
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".dots-ext-*")
	if err != nil {
		return false, err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return false, err
	}
	tmp.Close()
	if err := os.Rename(tmpName, dest); err != nil {
		os.Remove(tmpName)
		return false, err
	}
	ph.Line(ui.New, fmt.Sprintf("descargado %s -> %s", ext.URL, dest))
	return true, nil
}

// runPost ejecuta el script post del external, con bash, cwd = raíz del
// contenido, y el contrato de env de los hooks más DOTS_EXTERNAL_DEST.
func runPost(ext manifest.External, ctx Context, dest string, ph *ui.Phase) error {
	script := filepath.Join(ctx.ContentDir, ext.Post)
	cmd := exec.Command("bash", script)
	cmd.Dir = ctx.ContentDir
	cmd.Env = append(os.Environ(), ctx.Env("externals")...)
	cmd.Env = append(cmd.Env, "DOTS_EXTERNAL_DEST="+dest)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := ph.Block("post "+ext.Post, cmd.Run); err != nil {
		return &postError{post: ext.Post, err: err}
	}
	return nil
}

// git ejecuta un comando git y devuelve su salida combinada (recortada).
func git(args ...string) (string, error) {
	out, err := exec.Command("git", args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// isGitRepo indica si dir es un repo git (tiene .git).
func isGitRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

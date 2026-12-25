package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"go.kreikol.dev/dotsmithy/internal/dirs"
	"go.kreikol.dev/dotsmithy/internal/state"
	"go.kreikol.dev/dotsmithy/internal/ui"
)

// newInitCmd: arranque en frío de una máquina. Elige perfil, consigue el
// contenido (clonándolo o usando uno local), guarda el estado local y aplica
// todo por primera vez (link). Es el comando al que cede el control el shim.
//
// Para clonar en una máquina limpia, init prepara el terreno: instala git (y el
// cliente SSH) si faltan y, por SSH, confía en el host (known_hosts) y genera una
// clave ed25519 si no hay ninguna. Registrar esa clave en GitHub es manual: si el
// clone falla por permisos, init la enseña y guía.
func newInitCmd() *cobra.Command {
	var profile string
	var remote string
	var contentDir string
	var branch string
	var backup bool

	cmd := &cobra.Command{
		Use:   "init",
		Short: "arranca una máquina desde cero (perfil, contenido, estado, aplica)",
		Args:  noArgs,
		Long: `init deja una máquina lista: elige el perfil, consigue tu repo de contenido
(clonándolo desde --remote por SSH, o usando el de --content si ya lo tienes en
local), guarda el estado local y aplica todo (link).

Por defecto clona la rama principal del repo. Con --branch eliges otra (por
ejemplo, para probar en una máquina cambios del contenido que aún no has
mezclado). El contenido se queda en esa rama, y los update siguientes traen los
cambios de esa misma rama.

Para clonar necesita git (y, por SSH, el cliente SSH): si no los tienes, como
pasa en una Fedora recién instalada, te los instala con dnf antes de clonar.

Si clonas por SSH y no tienes clave, init te genera una (ed25519) y confía en el
host; solo tienes que registrar esa clave en GitHub y reejecutar. Si el clone
falla por permisos, te enseña la clave pública y cómo añadirla. Si falla por otra
cosa, ves el error tal cual lo da git.`,
		RunE: func(_ *cobra.Command, _ []string) error {
			if profile == "" {
				return fmt.Errorf("necesito el perfil de máquina: pásalo con --profile <nombre>")
			}
			if remote == "" && contentDir == "" {
				return fmt.Errorf("necesito saber de dónde sale el contenido: usa --remote <url> (para clonarlo) o --content <dir> (uno local)")
			}
			if remote != "" && contentDir != "" {
				return fmt.Errorf("usa --remote o --content, no los dos a la vez")
			}
			if branch != "" && remote == "" {
				return fmt.Errorf("--branch solo vale al clonar con --remote; con --content usas el repo tal cual está, cámbiale tú la rama")
			}

			// Un «no» en init no se guarda: en una máquina recién instalada puede faltar
			// la fuente, y quizá la instala este mismo init. Lo pregunta otra vez update.
			askIcons(false)
			run := startRun(ui.Options{
				Command: "dots init",
				Phases:  initPhases(),
				DryRun:  dryRun,
				Success: "máquina montada",
				Hint:    "Cuando lo arregles, vuelve a lanzar «dots init» con las mismas opciones: lo que ya está hecho no se repite, salvo los hooks.",
			}, profile)
			return run.Finish(func() error {
				// 1) Conseguir el contenido y guardar el estado.
				ph := run.Next()
				got, err := obtainContent(ph, remote, branch, contentDir)
				if err != nil {
					return err
				}
				if got.pending {
					ph.Line(ui.Info, fmt.Sprintf("guardaría el estado (perfil %q, contenido en %s)", profile, got.dir))
					ph.Line(ui.Info, "sin el contenido no puedo previsualizar link/paquetes/hooks; clónalo o usa --content para ver el plan completo")
					ph.End(ui.Info, got.how)
					run.Skip("no puedo previsualizarlo sin el contenido")
					return nil
				}

				// 2) Cargar el manifiesto y validar el perfil (antes de guardar nada).
				m, err := loadManifestForProfile(got.dir, profile, run.Warn)
				if err != nil {
					return err
				}

				// 3) Guardar el estado local (perfil + ubicación del contenido).
				//    En dry-run solo se informa, no se escribe.
				if dryRun {
					ph.Line(ui.Info, fmt.Sprintf("guardaría el estado (perfil %q, contenido en %s)", profile, got.dir))
				} else {
					if err := state.SaveDefault(&state.State{
						Profile: profile,
						Content: got.dir,
						Remote:  got.remote,
					}); err != nil {
						return err
					}
					ph.Line(ui.New, fmt.Sprintf("estado guardado: perfil %q, contenido en %s", profile, got.dir))
				}
				ph.End(outcome(1), fmt.Sprintf("%s, perfil %q", got.how, profile))

				// 4) Aplicar, fase a fase, con post-init.
				return applyContent(run, m, got.dir, profile, backup, true)
			}())
		},
	}

	cmd.Flags().StringVar(&profile, "profile", "", "perfil de máquina a instalar (ej. laptop)")
	cmd.Flags().StringVar(&remote, "remote", "", "URL (SSH) del repo de contenido a clonar")
	cmd.Flags().StringVar(&contentDir, "content", "", "ruta a un repo de contenido ya presente en local (alternativa a --remote)")
	cmd.Flags().StringVar(&branch, "branch", "", "rama del repo de contenido a clonar (por defecto, la principal del repo)")
	cmd.Flags().BoolVar(&backup, "backup", false, "si hay ficheros reales donde irían symlinks, respáldalos (.dots-bak) y enlaza")
	return cmd
}

// obtained es de dónde ha salido el contenido y cómo.
type obtained struct {
	dir     string // ruta absoluta del contenido
	remote  string // remoto a guardar en el estado (vacío con --content o dry-run)
	how     string // para el resumen: clonado, reutilizado...
	pending bool   // dry-run sin contenido: no se puede seguir previsualizando
}

// obtainContent consigue el contenido: el de contentDir si se ha indicado, o el de
// remote, clonándolo o reutilizando el clon que ya haya. En dry-run no clona.
func obtainContent(ph *ui.Phase, remote, branch, contentDir string) (obtained, error) {
	if contentDir != "" {
		abs, err := filepath.Abs(contentDir)
		return obtained{dir: abs, how: "repo local"}, err
	}

	dest, err := defaultContentDir()
	if err != nil {
		return obtained{}, err
	}
	if dryRun {
		// En dry-run no clonamos. Si ya está clonado, lo reutilizamos para poder
		// previsualizar el resto; si no, informamos y paramos: sin el contenido no
		// hay manifiesto que enseñar.
		if isGitRepo(dest) {
			ph.Line(ui.Info, fmt.Sprintf("reutilizaría el contenido ya clonado en %s", dest))
			return obtained{dir: dest, how: "lo reutilizaría"}, nil
		}
		if err := ensureTools(ph, toolsForRemote(remote), true); err != nil {
			return obtained{}, err
		}
		ph.Line(ui.Info, fmt.Sprintf("clonaría %s en %s", describeRemote(remote, branch), dest))
		return obtained{dir: dest, how: "lo clonaría", pending: true}, nil
	}

	// Si vamos a clonar de verdad (el destino aún no existe), preparamos el
	// terreno: las herramientas para clonar (git y, si es por SSH, el cliente SSH)
	// y, por SSH, confiar en el host y tener clave. Si el clone falla por
	// permisos, guiamos para registrar la clave.
	_, statErr := os.Stat(dest)
	willClone := os.IsNotExist(statErr)
	var pubKey string
	if willClone {
		if err := ensureTools(ph, toolsForRemote(remote), false); err != nil {
			return obtained{}, err
		}
	}
	if willClone && isSSHRemote(remote) {
		if pubKey, err = prepareSSH(ph, remote); err != nil {
			return obtained{}, err
		}
	}
	if err := cloneOrReuse(ph, remote, branch, dest); err != nil {
		var ce *cloneError
		if willClone && isSSHRemote(remote) && errors.As(err, &ce) && ce.accessDenied() {
			guideSSHKey(ph, remote, branch, pubKey)
			return obtained{}, fmt.Errorf("no he podido clonar por SSH (arriba tienes cómo arreglarlo)")
		}
		return obtained{}, err
	}
	how := "reutilizado"
	if willClone {
		how = "clonado"
	}
	abs, err := filepath.Abs(dest)
	return obtained{dir: abs, remote: remote, how: how}, err
}

// defaultContentDir es dónde init clona el contenido por defecto:
// ~/.local/share/dotsmithy/content. Si ya hay uno donde lo clonaba la v1.0 y ninguno en
// el sitio nuevo, se queda con ese: puede tener cambios sin subir, y los symlinks
// apuntan ahí.
func defaultContentDir() (string, error) {
	data, err := dirs.Data()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(data, "content")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if old, err := dirs.LegacyData(); err == nil && isGitRepo(filepath.Join(old, "content")) {
			return filepath.Join(old, "content"), nil
		}
	}
	return dir, nil
}

// isGitRepo indica si dir contiene un repo git (tiene un .git).
func isGitRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// describeRemote devuelve el remoto tal cual o, si se pide una rama, con ella
// detrás (para los mensajes).
func describeRemote(remote, branch string) string {
	if branch == "" {
		return remote
	}
	return fmt.Sprintf("%s (rama %s)", remote, branch)
}

// cloneOrReuse clona el contenido en dest (en la rama branch, o en la principal
// del repo si va vacía), o lo reutiliza si ya hay un repo ahí (idempotente). Al
// reutilizar no cambia de rama: si se pidió otra, avisa. Si en dest hay algo que
// no es un repo git, aborta.
func cloneOrReuse(ph *ui.Phase, remote, branch, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		// dest existe: ¿es ya un repo git?
		if isGitRepo(dest) {
			ph.Line(ui.Same, fmt.Sprintf("ya tienes el contenido en %s, lo reutilizo (no clono otra vez)", dest))
			if branch != "" {
				if current := gitOutput(dest, "rev-parse", "--abbrev-ref", "HEAD"); current != branch {
					ph.Line(ui.Warn, fmt.Sprintf("has pedido la rama %s, pero el contenido está en %s y no la cambio; si quieres otra, cámbiala tú con git", branch, current))
				}
			}
			return nil
		}
		return fmt.Errorf("en %s hay algo que no es un repo de contenido; quítalo o usa otra ruta", dest)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("no he podido mirar %s: %w", dest, err)
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("no he podido crear el directorio para el contenido: %w", err)
	}
	args := []string{"clone"}
	if branch != "" {
		args = append(args, "--branch", branch)
	}
	args = append(args, remote, dest)
	// La salida de git va a la terminal tal cual (ahí ves el motivo real si
	// falla) y, además, guardamos su stderr para saber si el fallo es de permisos.
	var stderr bytes.Buffer
	cmd := exec.Command("git", args...)
	cmd.Stderr = &stderr // Attach respeta esta copia
	ph.Attach(cmd)
	if err := ph.Block("git clone "+describeRemote(remote, branch), cmd.Run); err != nil {
		return &cloneError{remote: remote, stderr: stderr.String(), err: err}
	}
	return nil
}

// cloneError es el fallo de un git clone, con lo que git escribió en stderr para
// poder distinguir un problema de permisos de cualquier otro (red, URL mal...).
type cloneError struct {
	remote string
	stderr string
	err    error
}

func (e *cloneError) Error() string {
	return fmt.Sprintf("no he podido clonar %q (arriba tienes lo que ha dicho git): %v", e.remote, e.err)
}

func (e *cloneError) Unwrap() error { return e.err }

// accessDenied indica si el clone falló porque el servidor no acepta la clave o
// la cuenta no tiene acceso al repo. Se miran los mensajes de ssh y de GitHub,
// que no se traducen: los de git sí, según el idioma del sistema.
func (e *cloneError) accessDenied() bool {
	for _, marker := range []string{
		"Permission denied (publickey", // ssh: ninguna clave aceptada
		"Repository not found",         // GitHub: la cuenta de la clave no ve el repo
	} {
		if strings.Contains(e.stderr, marker) {
			return true
		}
	}
	return false
}

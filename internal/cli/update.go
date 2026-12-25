package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/spf13/cobra"

	"go.kreikol.dev/dotsmithy/internal/state"
	"go.kreikol.dev/dotsmithy/internal/ui"
)

// newUpdateCmd: trae los últimos cambios del contenido y los reaplica. Reutiliza
// link y paquetes (con sus hooks post-link y post-packages). NO ejecuta post-init:
// ese es one-off del primer init.
func newUpdateCmd() *cobra.Command {
	var profile string
	var contentDir string
	var backup bool

	cmd := &cobra.Command{
		Use:   "update",
		Short: "trae los cambios del contenido y los aplica",
		Args:  noArgs,
		Long: `update hace pull de tu repo de contenido y vuelve a aplicar: enlaza lo
nuevo (link + post-link), sincroniza paquetes (+ post-packages) y deja todo al
día. No ejecuta post-init (eso es del primer init).

No actualiza el propio dots: para eso está «dots self update».

Perfil y contenido se resuelven como en link: flags o el estado local.`,
		RunE: func(_ *cobra.Command, _ []string) error {
			profile, contentDir, err := resolveProfileAndContent(profile, contentDir)
			if err != nil {
				return err
			}

			askIcons(true)
			run := startRun(ui.Options{
				Command: "dots update",
				Phases:  updatePhases(),
				DryRun:  dryRun,
				Success: "todo aplicado",
				Hint:    "Cuando lo arregles, vuelve a lanzar «dots update»: lo que ya está hecho no se repite, salvo los hooks.",
			}, profile)
			return run.Finish(func() error {
				// 1) Traer los cambios del contenido (si es un repo git).
				ph := run.Next()
				migrateState(ph)
				pulled, err := pullContent(ph, contentDir)
				if err != nil {
					return err
				}

				// 2) Cargar el manifiesto ya actualizado y validar el perfil.
				m, err := loadManifestForProfile(contentDir, profile, run.Warn)
				if err != nil {
					return err
				}
				ph.End(pulled.state, pulled.text)

				// 3) Reaplicar, fase a fase. Sin post-init: es solo del primer init.
				return applyContent(run, m, contentDir, profile, backup, false)
			}())
		},
	}

	cmd.Flags().StringVar(&profile, "profile", "", "perfil de máquina (por defecto: el del estado local)")
	cmd.Flags().StringVar(&contentDir, "content", "", "ruta al repo de contenido (por defecto: la del estado local)")
	cmd.Flags().BoolVar(&backup, "backup", false, "si hay ficheros reales donde irían symlinks, respáldalos (.dots-bak) y enlaza")
	return cmd
}

// migrateState pasa el estado a su sitio actual si aún está en el de la v1.0. Si no
// puede, avisa y sigue: el antiguo se sigue leyendo.
func migrateState(ph *ui.Phase) {
	if dryRun {
		return
	}
	path, moved, err := state.MigrateDefault()
	if err != nil {
		ph.Line(ui.Warn, fmt.Sprintf("no he podido mover el estado a su sitio nuevo: %v", err))
	} else if moved {
		ph.Line(ui.Changed, "el estado de esta máquina ahora está en "+path)
	}
}

// pullResult es cómo ha quedado el contenido tras el pull, para el resumen.
type pullResult struct {
	state ui.State
	text  string
}

// pullContent hace git pull --ff-only en el contenido si es un repo. Si no lo es
// (ej. un --content local suelto), lo dice y sigue sin pull. En dry-run no toca.
func pullContent(ph *ui.Phase, contentDir string) (pullResult, error) {
	if _, err := os.Stat(filepath.Join(contentDir, ".git")); err != nil {
		ph.Line(ui.None, fmt.Sprintf("el contenido en %s no es un repo git; me salto el pull", contentDir))
		return pullResult{ui.None, "no es un repo git, sin pull"}, nil
	}
	if dryRun {
		ph.Line(ui.Info, "haría git pull --ff-only del contenido; lo de abajo sale de lo que tienes ahora")
		return pullResult{ui.Info, "haría git pull"}, nil
	}
	before := gitOutput(contentDir, "rev-parse", "HEAD")
	cmd := exec.Command("git", "-C", contentDir, "pull", "--ff-only")
	ph.Attach(cmd)
	if err := ph.Block("git pull --ff-only", cmd.Run); err != nil {
		return pullResult{}, fmt.Errorf("no he podido hacer pull del contenido: %w", err)
	}
	if gitOutput(contentDir, "rev-parse", "HEAD") == before {
		return pullResult{ui.Same, "sin cambios"}, nil
	}
	n, _ := strconv.Atoi(gitOutput(contentDir, "rev-list", "--count", before+"..HEAD"))
	return pullResult{ui.Done, ui.Count(n, "commit nuevo", "commits nuevos")}, nil
}

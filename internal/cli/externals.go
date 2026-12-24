package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"go.kreikol.dev/dotsmithy/internal/externals"
	"go.kreikol.dev/dotsmithy/internal/manifest"
	"go.kreikol.dev/dotsmithy/internal/stow"
	"go.kreikol.dev/dotsmithy/internal/ui"
)

// newExternalsCmd: gestiona los recursos externos declarados (fetch + post por
// external). Best-effort: si uno falla, avisa y sigue con el resto. Invocable
// suelto, además de correr como fase final de init y update.
func newExternalsCmd() *cobra.Command {
	var profile string
	var contentDir string

	cmd := &cobra.Command{
		Use:   "externals",
		Short: "trae y prepara los recursos externos declarados",
		Args:  noArgs,
		Long: `externals baja los recursos externos que declaras (repos git o ficheros)
a su destino y ejecuta su post cuando los trae o cuando cambian. Va en modo
best-effort: si alguno falla, te avisa y sigue con el resto.

Perfil y contenido se resuelven como en link: flags o el estado local.`,
		RunE: func(_ *cobra.Command, _ []string) error {
			profile, contentDir, err := resolveProfileAndContent(profile, contentDir)
			if err != nil {
				return err
			}
			run := startRun(ui.Options{Command: "dots externals", Phases: []ui.PhaseName{phaseExternals}, DryRun: dryRun}, profile)
			m, err := loadManifestForProfile(contentDir, profile, run.Warn)
			if err != nil {
				return run.Finish(err)
			}
			// Suelto sí señala fallo (exit != 0) para que se note.
			if res := runExternals(run.Next(), m, contentDir, profile); len(res.Failed) > 0 {
				return run.Finish(fmt.Errorf("%d external(s) fallaron", len(res.Failed)))
			}
			return run.Finish(nil)
		},
	}

	cmd.Flags().StringVar(&profile, "profile", "", "perfil de máquina (por defecto: el del estado local)")
	cmd.Flags().StringVar(&contentDir, "content", "", "ruta al repo de contenido (por defecto: la del estado local, o el directorio actual)")
	return cmd
}

// runExternals procesa la fase de externals y devuelve cómo ha ido. Lo comparten
// init, update y el comando suelto.
func runExternals(ph *ui.Phase, m *manifest.Manifest, contentDir, profile string) externals.Result {
	exts := m.Externals(m.Stack(profile))
	if len(exts) == 0 {
		ph.Nothing(nothingDeclared)
		return externals.Result{}
	}
	target, err := stow.ExpandTarget(m.Stow.Target)
	if err != nil {
		// No debería pasar; si pasa, lo tratamos como fallo de la fase.
		ph.Line(ui.Warn, fmt.Sprintf("no he podido resolver el destino base: %v", err))
		var res externals.Result
		for _, ext := range exts {
			res.Failed = append(res.Failed, ext.Dest)
		}
		ph.End(ui.Warn, "no se ha podido traer ninguno")
		return res
	}
	res := externals.Apply(exts, hookContext(m, contentDir, profile, target), dryRun, ph)
	if dryRun {
		// Sin descargar no se sabe cuáles han cambiado: los miraría todos.
		ph.End(ui.Info, join(would("miraría", len(exts)-len(res.Failed)), failedList(res.Failed)))
		return res
	}
	ph.SameTotal()
	ph.End(outcome(res.Changed), join(qty(res.Changed, "nuevo o actualizado", "nuevos o actualizados"),
		upToDate(res.Same), failedList(res.Failed)))
	return res
}

// failedList escribe cuántos externals han fallado y cuáles, o nada si ninguno.
func failedList(failed []string) string {
	if len(failed) == 0 {
		return ""
	}
	return ui.Count(len(failed), "ha fallado", "han fallado") + ": " + strings.Join(failed, ", ")
}

package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"go.kreikol.dev/dotsmithy/internal/packages"
	"go.kreikol.dev/dotsmithy/internal/ui"
)

// newSyncCmd: informa del drift de paquetes (qué declaras que aún no está
// instalado), por gestor y capa. En este PR es SOLO LECTURA: no instala nada.
// La instalación llegará con el comando add.
func newSyncCmd() *cobra.Command {
	var profile string
	var contentDir string

	cmd := &cobra.Command{
		Use:   "sync",
		Short: "informa de qué paquetes declarados faltan por instalar (solo lectura)",
		Args:  noArgs,
		Long: `sync mira los paquetes que declaras (unión de las capas activas) y los
compara con lo que hay instalado, contándote qué falta. De momento es solo
lectura: no instala nada (eso vendrá con add/instalación).

Perfil y contenido se resuelven igual que en link: flags, o el estado local.`,
		RunE: func(_ *cobra.Command, _ []string) error {
			profile, contentDir, err := resolveProfileAndContent(profile, contentDir)
			if err != nil {
				return err
			}
			// Sin DryRun: sync es siempre de solo lectura, con --dry-run o sin él.
			run := startRun(ui.Options{Command: "dots sync", Phases: []ui.PhaseName{phasePackages}}, profile)
			m, err := loadManifestForProfile(contentDir, profile, run.Warn)
			if err != nil {
				return run.Finish(err)
			}

			ph := run.Next()
			layers := m.Stack(profile)
			if len(m.Packages.Managers) == 0 {
				ph.Nothing("no declaras ningún gestor de paquetes; nada que mirar")
				return run.Finish(nil)
			}

			totalMissing := 0
			for _, mgrName := range m.Packages.Managers {
				declared, err := packages.ReadDeclared(contentDir, layers, mgrName)
				if err != nil {
					return run.Finish(err)
				}
				mgr, ok := packages.Get(mgrName)
				if !ok {
					ph.Line(ui.Warn, fmt.Sprintf("%s: %s, pero el gestor aún no está soportado (lo salto)", mgrName, ui.Count(len(declared), "declarado", "declarados")))
					continue
				}
				installed, err := mgr.Installed()
				if err != nil {
					return run.Finish(err)
				}
				missing := packages.Drift(declared, installed)
				totalMissing += len(missing)

				ph.Line(ui.Info, fmt.Sprintf("%s: %s, %d por instalar", mgrName, ui.Count(len(declared), "declarado", "declarados"), len(missing)))
				for _, pkg := range missing {
					ph.Detail("- " + pkg)
				}
			}

			if totalMissing == 0 {
				ph.End(ui.Same, "todo lo declarado está instalado 👌")
			} else {
				ph.Line(ui.Info, fmt.Sprintf("faltan %d paquete(s) por instalar. Instálalos con «dots add» o aplicando «dots init»", totalMissing))
				ph.End(ui.Info, ui.Count(totalMissing, "paquete por instalar", "paquetes por instalar"))
			}
			return run.Finish(nil)
		},
	}

	cmd.Flags().StringVar(&profile, "profile", "", "perfil de máquina (por defecto: el del estado local)")
	cmd.Flags().StringVar(&contentDir, "content", "", "ruta al repo de contenido (por defecto: la del estado local, o el directorio actual)")
	return cmd
}

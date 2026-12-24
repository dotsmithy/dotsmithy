package cli

import (
	"go.kreikol.dev/dotsmithy/internal/manifest"
	"go.kreikol.dev/dotsmithy/internal/system"
	"go.kreikol.dev/dotsmithy/internal/ui"
)

// applySystem coloca los ficheros de sistema que declaran las capas del perfil
// (/etc, systemd, sudoers). Es la única parte que necesita root (sudo). Respeta
// --dry-run. Se aplica después de enlazar, antes del hook post-link.
func applySystem(ph *ui.Phase, m *manifest.Manifest, contentDir, profile string) error {
	files := m.SystemFiles(m.Stack(profile))
	if len(files) == 0 {
		ph.Nothing(nothingDeclared)
		return nil
	}
	if err := system.Apply(files, contentDir, dryRun, ph); err != nil {
		return err
	}
	ph.SameTotal()
	placed, same := ph.Count(ui.New), ph.Count(ui.Same)
	done := qty(placed, "colocado", "colocados")
	if dryRun {
		done = would("colocaría", placed)
	}
	ph.End(outcome(placed), join(done, upToDate(same)))
	return nil
}

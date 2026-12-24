package cli

import (
	"fmt"
	"strings"

	"go.kreikol.dev/dotsmithy/internal/manifest"
	"go.kreikol.dev/dotsmithy/internal/packages"
	"go.kreikol.dev/dotsmithy/internal/ui"
)

// applyPackages instala los paquetes declarados que falten, gestor por gestor.
// Habilita antes los repos COPR que declaran las capas de la pila (dnf).
// Respeta --dry-run (solo informa). Es idempotente: si todo está, no hace nada.
// Lo usan init y update.
func applyPackages(ph *ui.Phase, m *manifest.Manifest, contentDir string, layers []string) error {
	if len(m.Packages.Managers) == 0 {
		ph.Nothing("no declaras ningún gestor")
		return nil
	}

	total, pending := 0, 0 // declarados en gestores soportados, y los que faltaban
	for _, mgrName := range m.Packages.Managers {
		mgr, ok := packages.Get(mgrName)
		if !ok {
			ph.Line(ui.Warn, mgrName+": gestor no soportado todavía, lo salto")
			continue
		}
		declared, err := packages.ReadDeclared(contentDir, layers, mgrName)
		if err != nil {
			return err
		}
		installed, err := mgr.Installed()
		if err != nil {
			return err
		}
		missing := packages.Drift(declared, installed)
		total += len(declared)
		pending += len(missing)

		if len(missing) == 0 {
			ph.Line(ui.Same, fmt.Sprintf("%s: al día (%s)", mgrName, ui.Count(len(declared), "declarado", "declarados")))
			continue
		}

		if dryRun {
			ph.Line(ui.New, fmt.Sprintf("%s: instalaría %d de %d: %s", mgrName, len(missing), len(declared), strings.Join(missing, ", ")))
			continue
		}
		lacks := "faltan"
		if len(missing) == 1 {
			lacks = "falta"
		}
		ph.Line(ui.Info, fmt.Sprintf("%s: %s %d de %d: %s", mgrName, lacks, len(missing), len(declared), strings.Join(missing, ", ")))

		// COPR (dnf): habilitar los repos declarados antes de instalar.
		if copr := m.COPR(layers); mgrName == "dnf" && len(copr) > 0 {
			if cm, ok := mgr.(packages.COPRManager); ok {
				if err := cm.EnableCOPR(copr, ph); err != nil {
					return err
				}
			}
		}

		if err := mgr.Install(missing, ph); err != nil {
			return err
		}
	}

	done := qty(pending, "instalado", "instalados")
	if dryRun {
		done = would("instalaría", pending)
	}
	text := join(done, upToDate(total-pending), qty(ph.Count(ui.Warn), "gestor no soportado", "gestores no soportados"))
	if text == "" {
		text = nothingDeclared
	}
	ph.End(outcome(pending), text)
	return nil
}

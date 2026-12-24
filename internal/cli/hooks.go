package cli

import (
	"errors"
	"fmt"
	"path/filepath"

	"go.kreikol.dev/dotsmithy/internal/hooks"
	"go.kreikol.dev/dotsmithy/internal/manifest"
	"go.kreikol.dev/dotsmithy/internal/stow"
	"go.kreikol.dev/dotsmithy/internal/ui"
)

// applyHook ejecuta los hooks de un punto, si el manifiesto lo declara activo.
// Los busca en cada capa de la pila (ver hooks.Run) y respeta --dry-run. Lo usan init y update.
func applyHook(ph *ui.Phase, m *manifest.Manifest, contentDir, profile, point string) error {
	if !hookEnabled(m, point) {
		ph.Nothing("punto no activo en dots.yaml")
		return nil
	}
	target, err := stow.ExpandTarget(m.Stow.Target)
	if err != nil {
		return err
	}
	err = hooks.Run(point, hookContext(m, contentDir, profile, target), dryRun, ph)
	var se *hooks.ScriptError
	if errors.As(err, &se) {
		ph.End(ui.Fail, fmt.Sprintf("ha fallado %s (%d de %s)",
			filepath.Base(se.Script), se.Ran, ui.Count(se.Total, "ejecutado", "ejecutados")))
	}
	if err != nil {
		return err
	}
	switch ran, pending := ph.Count(ui.Done), ph.Count(ui.Info); {
	case ran > 0:
		ph.End(ui.Done, ui.Count(ran, "ejecutado", "ejecutados"))
	case pending > 0:
		ph.End(ui.Info, would("ejecutaría", pending))
	default:
		ph.Nothing(nothingDeclared)
	}
	return nil
}

// hookContext arma el contexto que reciben los hooks y el post de los externals
// (perfil, máquina, params, contenido, destino expandido y pila de capas).
func hookContext(m *manifest.Manifest, contentDir, profile, target string) hooks.Context {
	p := m.Profiles[profile]
	return hooks.Context{
		Profile:    profile,
		Machine:    p.Machine,
		Params:     p.Params,
		ContentDir: contentDir,
		Target:     target,
		Layers:     m.Stack(profile),
		HooksDir:   manifest.HooksDir,
	}
}

// hookEnabled indica si el manifiesto declara activo un punto de hook.
func hookEnabled(m *manifest.Manifest, point string) bool {
	for _, p := range m.Hooks.Points {
		if p == point {
			return true
		}
	}
	return false
}

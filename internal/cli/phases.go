package cli

import (
	"fmt"
	"strings"

	"go.kreikol.dev/dotsmithy/internal/manifest"
	"go.kreikol.dev/dotsmithy/internal/ui"
)

// Las fases, tal como salen en las cabeceras y en el resumen. Son las mismas en
// todos los comandos.
var (
	phaseContent   = ui.PhaseName{Name: "Contenido", Emoji: "📥"}
	phaseLinks     = ui.PhaseName{Name: "Enlaces", Emoji: "🔗"}
	phaseSystem    = ui.PhaseName{Name: "Ficheros de sistema", Emoji: "🔧"}
	phasePackages  = ui.PhaseName{Name: "Paquetes", Emoji: "📦"}
	phaseExternals = ui.PhaseName{Name: "Recursos externos", Emoji: "🌐"}
)

// phaseHooks es la fase de los hooks de un punto.
func phaseHooks(point string) ui.PhaseName {
	return ui.PhaseName{Name: "Hooks " + point, Emoji: "⚡"}
}

// nothingDeclared es lo que dice una fase para la que el contenido no trae nada.
const nothingDeclared = "no hay ninguno"

// updatePhases son las fases de update, en orden. init añade post-init.
func updatePhases() []ui.PhaseName {
	return []ui.PhaseName{phaseContent, phaseLinks, phaseSystem, phaseHooks("post-link"),
		phasePackages, phaseHooks("post-packages"), phaseExternals}
}

// initPhases son las fases de init: las de update y, antes de los externals, los
// hooks post-init.
func initPhases() []ui.PhaseName {
	return []ui.PhaseName{phaseContent, phaseLinks, phaseSystem, phaseHooks("post-link"),
		phasePackages, phaseHooks("post-packages"), phaseHooks("post-init"), phaseExternals}
}

// applyContent aplica el contenido, fase a fase: enlaces, sistema, post-link,
// paquetes, post-packages, post-init (solo si withInit) y externals. Todo aborta
// al fallar menos los externals, que avisan y siguen. Lo comparten init y update.
func applyContent(run *ui.Run, m *manifest.Manifest, contentDir, profile string, backup, withInit bool) error {
	if err := applyStow(run.Next(), m, contentDir, profile, backup); err != nil {
		return err
	}
	if err := applySystem(run.Next(), m, contentDir, profile); err != nil {
		return err
	}
	if err := applyHook(run.Next(), m, contentDir, profile, "post-link"); err != nil {
		return err
	}
	if err := applyPackages(run.Next(), m, contentDir, m.Stack(profile)); err != nil {
		return err
	}
	if err := applyHook(run.Next(), m, contentDir, profile, "post-packages"); err != nil {
		return err
	}
	if withInit {
		if err := applyHook(run.Next(), m, contentDir, profile, "post-init"); err != nil {
			return err
		}
	}
	res := runExternals(run.Next(), m, contentDir, profile)
	if len(res.Failed) > 0 && !res.PostFailed {
		// Si lo que falla es un post, repetir no lo arregla: el recurso ya está
		// bajado y el post no se vuelve a lanzar.
		run.Advise("Para reintentar solo los externals: «dots externals».")
	}
	return nil
}

// qty escribe una cantidad para el resumen, o nada si es cero.
func qty(n int, one, many string) string {
	if n == 0 {
		return ""
	}
	return ui.Count(n, one, many)
}

// would escribe una cantidad en condicional para el resumen de un dry-run
// («instalaría 2»), o nada si es cero.
func would(verb string, n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%s %d", verb, n)
}

// upToDate escribe cuántas cosas estaban ya al día, o nada si es cero.
func upToDate(n int) string { return qty(n, "ya al día", "ya al día") }

// join junta las partes que no estén vacías.
func join(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ", ")
}

// outcome elige el estado de una fase que ha ido bien: hecho si ha cambiado algo
// (o información, si es un dry-run) y al día si no.
func outcome(changes int) ui.State {
	switch {
	case changes == 0:
		return ui.Same
	case dryRun:
		return ui.Info
	default:
		return ui.Done
	}
}

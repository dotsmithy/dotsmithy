package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"go.kreikol.dev/dotsmithy/internal/manifest"
	"go.kreikol.dev/dotsmithy/internal/state"
	"go.kreikol.dev/dotsmithy/internal/stow"
	"go.kreikol.dev/dotsmithy/internal/ui"
)

// newLinkCmd: despliega los symlinks a $HOME (modelo Stow), resolviendo la
// pila de capas del perfil (shared + dimensiones + máquina). Idempotente:
// re-ejecutar no rompe nada.
func newLinkCmd() *cobra.Command {
	var contentDir string
	var profile string
	var backup bool

	cmd := &cobra.Command{
		Use:   "link",
		Short: "despliega los dotfiles a $HOME (symlinks, modelo Stow)",
		Args:  noArgs,
		Long: `link resuelve la pila de capas del perfil (shared, una por dimensión y la
máquina) y crea los symlinks en tu $HOME apuntando a los ficheros reales del
repo. Es idempotente: si ya está enlazado, no hace nada; si falta, lo crea. Con
--dry-run enseña el plan sin tocar nada.

Si hay un fichero real donde iría un symlink, por defecto aborta sin tocar nada.
Con --backup, mueve ese fichero a un «.dots-bak» y crea el symlink.

Los flags mandan; lo que no indiques, se coge del estado local (lo que dejó
init). Si no hay estado ni flags, no puede saber qué perfil aplicar.`,
		RunE: func(_ *cobra.Command, _ []string) error {
			profile, contentDir, err := resolveProfileAndContent(profile, contentDir)
			if err != nil {
				return err
			}
			run := startRun(ui.Options{Command: "dots link", Phases: []ui.PhaseName{phaseLinks}, DryRun: dryRun}, profile)
			m, err := loadManifestForProfile(contentDir, profile, run.Warn)
			if err != nil {
				return run.Finish(err)
			}
			return run.Finish(applyStow(run.Next(), m, contentDir, profile, backup))
		},
	}

	cmd.Flags().StringVar(&contentDir, "content", "", "ruta al repo de contenido (por defecto: la del estado local, o el directorio actual)")
	cmd.Flags().StringVar(&profile, "profile", "", "perfil de máquina a aplicar (por defecto: el del estado local)")
	cmd.Flags().BoolVar(&backup, "backup", false, "si hay un fichero real en medio, respáldalo (.dots-bak) y enlaza")
	return cmd
}

// resolveProfileAndContent decide qué perfil y qué contenido usar: los flags
// mandan; lo que falte se coge del estado local (lo que dejó init); el contenido
// cae al directorio actual si no hay nada. Sin perfil, error que guía a init.
// Lo comparten link y sync.
func resolveProfileAndContent(profile, contentDir string) (string, string, error) {
	if profile == "" || contentDir == "" {
		if st, found, err := state.LoadDefault(); err != nil {
			return "", "", err
		} else if found {
			if profile == "" {
				profile = st.Profile
			}
			if contentDir == "" {
				contentDir = st.Content
			}
		}
	}
	if contentDir == "" {
		contentDir = "."
	}
	if profile == "" {
		return "", "", fmt.Errorf("no sé qué perfil usar: pásalo con --profile <nombre> o haz antes «dots init»")
	}
	return profile, contentDir, nil
}

// resolveContent decide qué contenido usar cuando no hace falta perfil (ej. add):
// el flag manda; si no, el del estado local; si tampoco, el directorio actual.
func resolveContent(contentDir string) (string, error) {
	if contentDir != "" {
		return contentDir, nil
	}
	if st, found, err := state.LoadDefault(); err != nil {
		return "", err
	} else if found && st.Content != "" {
		return st.Content, nil
	}
	return ".", nil
}

// loadManifestForProfile carga el manifiesto del contenido y comprueba que el
// perfil pedido existe. Los avisos sobre el contenido salen por warn. Es el paso
// común de todos los comandos que aplican o miran el contenido.
func loadManifestForProfile(contentDir, profile string, warn func(string)) (*manifest.Manifest, error) {
	m, err := manifest.Load(filepath.Join(contentDir, "dots.yaml"))
	if err != nil {
		return nil, err
	}
	if _, ok := m.Profiles[profile]; !ok {
		return nil, fmt.Errorf("el perfil %q no está en el manifiesto (tienes: %s)",
			profile, strings.Join(profileNames(m), ", "))
	}
	warnRootHooks(contentDir, warn)
	return m, nil
}

// warnRootHooks avisa si el contenido aún tiene hooks en la raíz (hooks/), donde
// vivían antes de que fueran por capa. El motor ya no los ejecuta, y que se
// queden sin correr en silencio sería peor que avisar.
func warnRootHooks(contentDir string, warn func(string)) {
	dir := filepath.Join(contentDir, manifest.HooksDir)
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		warn(fmt.Sprintf("tienes hooks en %s, pero ahora los hooks van por capa (<capa>/%s/<punto>/). Los de la raíz no se ejecutan: muévelos a la capa que toque (shared si son para todas).",
			dir, manifest.HooksDir))
	}
}

// applyStow construye el plan de symlinks del perfil y lo aplica (respetando los
// flags globales --dry-run y --verbose, y el --backup del comando). Es el corazón
// de link, reutilizado por init/update tras preparar el contenido.
func applyStow(ph *ui.Phase, m *manifest.Manifest, contentDir, profile string, backup bool) error {
	layers := m.Stack(profile)
	plan, err := stow.BuildPlan(contentDir, m.Stow.Subdir, m.Stow.Target, layers)
	if err != nil {
		return err
	}
	if dryRun {
		ph.Line(ui.Info, fmt.Sprintf("perfil %q (capas: %s)", profile, strings.Join(layers, ", ")))
	}

	conflicts := len(plan.Conflicts())
	if err := plan.Apply(dryRun, backup, ph); err != nil {
		if conflicts > 0 && !backup {
			ph.End(ui.Fail, ui.Count(conflicts, "conflicto", "conflictos")+", no he enlazado nada")
		}
		return err
	}
	ph.SameTotal()

	changes := plan.Changes()
	same := len(plan.Actions) - changes - conflicts
	if len(plan.Actions) == 0 {
		ph.Nothing(nothingDeclared)
		return nil
	}

	// Con backup, los conflictos se respaldan y enlazan (dejan de serlo).
	backedUp := 0
	if backup {
		backedUp, conflicts = conflicts, 0
	}
	created := plan.Count(stow.ActionCreate)
	done := join(qty(created, "nuevo", "nuevos"),
		qty(changes-created, "cambiado", "cambiados"),
		qty(backedUp, "respaldado y enlazado", "respaldados y enlazados"))
	if dryRun {
		done = join(would("enlazaría", changes), would("respaldaría y enlazaría", backedUp))
	}
	ph.End(outcome(changes+backedUp), join(done, upToDate(same), qty(conflicts, "conflicto", "conflictos")))
	return nil
}

// profileNames devuelve los nombres de perfil ordenados, para mensajes de ayuda.
func profileNames(m *manifest.Manifest) []string {
	names := make([]string, 0, len(m.Profiles))
	for name := range m.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

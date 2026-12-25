package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"go.kreikol.dev/dotsmithy/internal/selfupdate"
	"go.kreikol.dev/dotsmithy/internal/ui"
	semver "go.kreikol.dev/dotsmithy/internal/version"
)

// installerURL es el instalador de la última versión final.
const installerURL = selfupdate.ReleasesURL + "/latest/download/install.sh"

var phaseSelfUpdate = ui.PhaseName{Name: "Versión de dots", Emoji: "🚀"}

// selfUpdater es lo que necesita self update de fuera, para poder cambiarlo en los tests.
type selfUpdater struct {
	current      string // la versión instalada, como la da «dots --version»
	api          string
	goos, goarch string
	executable   func() (string, error)
	// confirm pregunta y devuelve la respuesta. asked es false si no hay a quién preguntar.
	confirm func(question string) (yes, asked bool)
}

// newSelfCmd: agrupa lo que se le hace al propio dots. Los demás comandos son para el
// contenido.
func newSelfCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "self",
		Short: "gestiona el propio dots, no tu contenido",
		Long: `self agrupa los comandos que actúan sobre el propio dots. Los demás trabajan con tu
contenido.`,
		Args: subcommandArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newSelfUpdateCmd())
	return cmd
}

// newSelfUpdateCmd: cambia el propio binario de dots por una versión más nueva. No usa
// perfil, contenido ni estado: tiene que funcionar sin init y con un state.yaml roto,
// que quizá es justo lo que arregla la versión nueva.
func newSelfUpdateCmd() *cobra.Command {
	return &cobra.Command{
		Use:        "update [versión]",
		SuggestFor: []string{"upgrade", "self-update"},
		Short:      "actualiza el propio dots a la última versión",
		Long: `self update cambia el dots que estás ejecutando por la última versión publicada.
No toca tu perfil ni tu contenido: para eso está «dots update».

Sin decirle ninguna versión, solo te propone algo más nuevo que lo que tienes:

  - con una versión final, instala la última final;
  - con una candidata, busca una final o una candidata más nueva y te pregunta;
  - con una beta, busca solo entre las betas de la misma funcionalidad y te pregunta.

También puedes pedirle una versión concreta, si es posterior a la tuya. Para bajar a
una anterior está el instalador.

Antes de cambiar nada comprueba el checksum de la descarga y que la versión nueva
arranca. Si algo falla, te quedas con el dots que tenías. La firma del paquete no la
comprueba.`,
		Example: `  dots self update
  dots self update --dry-run
  dots self update v1.1.0-rc.2`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 {
				return fmt.Errorf("a «%s» se le pasa como mucho una versión, y le has pasado %q%s",
					cmd.CommandPath(), strings.Join(args, " "), helpHint(cmd))
			}
			return nil
		},
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			u := selfUpdater{
				current: version, api: selfupdate.APIURL,
				goos: runtime.GOOS, goarch: runtime.GOARCH,
				executable: selfupdate.Executable, confirm: confirmOnTerminal,
			}
			wanted := ""
			if len(args) == 1 {
				wanted = args[0]
			}
			return u.run(cmd.Context(), wanted)
		},
	}
}

// run actualiza a la versión pedida o, si va vacía, a la que toque.
func (u selfUpdater) run(ctx context.Context, wanted string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	target, err := u.executable()
	if err != nil {
		return err
	}
	current, err := semver.Parse("v" + u.current)
	if err != nil {
		return fmt.Errorf("este dots está compilado a mano (versión %q) y no lo voy a sustituir.\nSi quieres una versión publicada, usa el instalador:\n  %s",
			u.current, installerCommand(target, wanted))
	}
	var want *semver.Version
	if wanted != "" {
		v, err := semver.Parse("v" + strings.TrimPrefix(wanted, "v"))
		if err != nil {
			return fmt.Errorf("no entiendo la versión %q: tiene que ser como v1.2.0, v1.2.0-rc.1 (candidata) o v1.2.0-beta.<nombre>.1 (beta)", wanted)
		}
		if err := checkRequested(current, v, target); err != nil {
			return err
		}
		want = &v
	}

	var staged selfupdate.Staged
	defer staged.Discard()
	run := startRun(ui.Options{
		Command:     "dots self update",
		Phases:      []ui.PhaseName{phaseSelfUpdate},
		DryRun:      dryRun,
		OnInterrupt: staged.Discard,
	}, "")
	ph := run.Next()
	client := selfupdate.NewClient(u.api, u.current)

	release, ok, err := u.pick(ctx, ph, client, current, want)
	if err != nil || !ok {
		return run.Finish(err)
	}
	return run.Finish(u.install(ctx, ph, client, &staged, release, current, target))
}

// checkRequested mira si se puede pasar de current a la versión pedida.
func checkRequested(current, want semver.Version, target string) error {
	why := ""
	switch {
	case isBeta(current) && isBeta(want) && current.Name != want.Name:
		why = fmt.Sprintf("la %s y la que tienes (%s) son betas de funcionalidades distintas, así que ninguna es más nueva que la otra.", want, current)
	case semver.Compare(want, current) < 0:
		why = fmt.Sprintf("la %s es anterior a la que tienes (%s), y yo no bajo de versión: un dots más antiguo puede no entender el estado que ha guardado uno más nuevo.", want, current)
	default:
		return nil
	}
	return fmt.Errorf("%s\nSi aun así la quieres, usa el instalador:\n  %s", why, installerCommand(target, want.String()))
}

// pick decide a qué versión se pasa. ok es false si no hay que instalar nada, y
// entonces la fase ya queda cerrada.
func (u selfUpdater) pick(ctx context.Context, ph *ui.Phase, client *selfupdate.Client, current semver.Version, want *semver.Version) (r selfupdate.Release, ok bool, err error) {
	if want != nil {
		if *want == current {
			ph.Line(ui.Same, fmt.Sprintf("ya tienes la %s", current))
			ph.End(ui.Same, "ya la tenías")
			return r, false, nil
		}
		if r, err = client.Get(ctx, *want); err != nil {
			return r, false, err
		}
		if isBeta(*want) {
			ph.Line(ui.Info, fmt.Sprintf("la %s es una versión en desarrollo, de «%s»", want, want.Name))
		}
		ph.Line(ui.Info, fmt.Sprintf("tienes la %s y me pides la %s", current, want))
		return u.confirmed(ph, r, "")
	}

	if isBeta(current) {
		ph.Line(ui.Info, fmt.Sprintf("la %s es una versión en desarrollo: solo miro las actualizaciones de «%s»", current, current.Name))
	}
	r, newer, err := client.Newer(ctx, current)
	if err != nil {
		return r, false, err
	}
	if !newer {
		ph.Line(ui.Same, nothingNewer(current, r))
		ph.End(ui.Same, "ya estabas al día")
		return r, false, nil
	}
	if current.Final() {
		ph.Line(ui.Info, fmt.Sprintf("tienes la %s y la última es la %s", current, r.Version))
		return u.confirmed(ph, r, "")
	}
	ph.Line(ui.Info, fmt.Sprintf("tienes la %s y ya ha salido la %s", current, r.Version))
	return u.confirmed(ph, r, fmt.Sprintf("¿Actualizo a la %s?", r.Version))
}

// confirmed comprueba que la versión se puede instalar aquí y, si lleva pregunta, la
// hace. Con --dry-run solo cuenta qué pasaría.
func (u selfUpdater) confirmed(ph *ui.Phase, r selfupdate.Release, question string) (selfupdate.Release, bool, error) {
	if _, err := r.Package(u.goos, u.goarch); err != nil {
		return r, false, err
	}
	ask := question != "" && !assumeYes
	switch {
	case dryRun && ask:
		ph.Line(ui.Info, fmt.Sprintf("te preguntaría si instalar la %s", r.Version))
		ph.End(ui.Info, fmt.Sprintf("te ofrecería la %s", r.Version))
		return r, false, nil
	case dryRun:
		ph.Line(ui.Info, fmt.Sprintf("instalaría la %s", r.Version))
		ph.End(ui.Info, fmt.Sprintf("instalaría la %s", r.Version))
		return r, false, nil
	case !ask:
		return r, true, nil
	}
	yes, asked := u.confirm(question)
	if yes {
		return r, true, nil
	}
	if !asked {
		ph.Line(ui.Info, fmt.Sprintf("no tengo a quién preguntar, así que no la instalo. Para instalarla: dots self update %s", r.Version))
	} else {
		ph.Line(ui.None, "vale, no la instalo")
	}
	ph.End(ui.None, "sigues con la v"+u.current)
	return r, false, nil
}

// nothingNewer dice por qué no hay nada que actualizar. latest solo viene con una final.
func nothingNewer(current semver.Version, latest selfupdate.Release) string {
	switch {
	case isBeta(current):
		return fmt.Sprintf("no hay betas de «%s» más nuevas que la que tienes", current.Name)
	case current.Candidate():
		return fmt.Sprintf("tienes la %s, y no hay ninguna final ni candidata más nueva", current)
	case latest.Version != current:
		return fmt.Sprintf("tienes la %s, más nueva que la última publicada (%s)", current, latest.Version)
	}
	return fmt.Sprintf("ya tienes la última, la %s", current)
}

// install baja la versión, la comprueba y la pone en el sitio de la actual. Si algo
// falla, la actual sigue como estaba.
func (u selfUpdater) install(ctx context.Context, ph *ui.Phase, client *selfupdate.Client, staged *selfupdate.Staged, r selfupdate.Release, current semver.Version, target string) error {
	err := func() error {
		name, err := r.Package(u.goos, u.goarch)
		if err != nil {
			return err
		}
		if err := staged.Prepare(target); err != nil {
			return err
		}
		ph.Line(ui.Info, "bajando "+name)
		pkg, err := client.Download(ctx, r, name)
		if err != nil {
			return err
		}
		ph.Line(ui.Done, "checksum comprobado")
		if err := staged.Extract(pkg); err != nil {
			return err
		}
		if err := staged.Check(ctx, r.Version); err != nil {
			return err
		}
		ph.Line(ui.Done, "la versión nueva arranca bien")
		return staged.Commit()
	}()
	if err != nil {
		return fmt.Errorf("%w.\nNo he cambiado nada: sigues con la %s", err, current)
	}
	ph.Line(ui.Changed, target+" actualizado")
	ph.Line(ui.Info, "para aplicar tu contenido con la versión nueva: dots update")
	ph.End(ui.Changed, fmt.Sprintf("%s → %s", current, r.Version))
	return nil
}

// isBeta dice si es una beta de una funcionalidad.
func isBeta(v semver.Version) bool { return !v.Final() && !v.Candidate() }

// installerCommand es la línea que instala una versión (vacía: la última) en el sitio de
// target, con el instalador.
func installerCommand(target, want string) string {
	vars := ""
	dir := filepath.Dir(target)
	if home, err := os.UserHomeDir(); err != nil || dir != filepath.Join(home, ".local", "bin") {
		vars += "DOTS_BIN=" + shellQuote(dir) + " "
	}
	if v, err := semver.Parse("v" + strings.TrimPrefix(want, "v")); err == nil {
		vars += "DOTS_VERSION=" + v.String() + " "
	}
	return fmt.Sprintf("curl -fsSL %s | %sbash", installerURL, vars)
}

// confirmOnTerminal pregunta en la terminal, si hay alguien delante para contestar.
func confirmOnTerminal(question string) (yes, asked bool) {
	if !newPrinter().OnTerminal() {
		return false, false
	}
	// Directo a la terminal, por si la entrada normal es otra cosa.
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false, false
	}
	defer tty.Close()
	return confirmOn(tty, question), true
}

// confirmOn hace la pregunta en tty hasta que se entienda la respuesta. Intro, o cortar
// con Ctrl+D, es que no.
func confirmOn(tty io.ReadWriter, question string) bool {
	in := bufio.NewReader(tty)
	for {
		fmt.Fprintf(tty, "  %s [s/N] ", question)
		answer, err := in.ReadString('\n')
		if err != nil {
			fmt.Fprintln(tty)
			return false
		}
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "s", "si", "sí", "y", "yes":
			return true
		case "", "n", "no":
			return false
		}
	}
}

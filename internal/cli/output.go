package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.kreikol.dev/dotsmithy/internal/config"
	"go.kreikol.dev/dotsmithy/internal/dirs"
	"go.kreikol.dev/dotsmithy/internal/ui"
)

// iconsVar elige los iconos para una ejecución suelta, por encima de config.yaml.
const iconsVar = "DOTS_ICONS"

// commandsWithoutLog son los que no cambian nada, así que no dejan log.
var commandsWithoutLog = map[string]bool{"dots sync": true}

// newPrinter crea la salida sobre la terminal, sin preferencias. Se crea en cada
// uso, y no una vez al arrancar, para respetar los flags ya leídos.
func newPrinter() *ui.Printer {
	return ui.NewPrinter(os.Stdout, os.Stderr, verbose)
}

// startRun empieza un comando que aplica algo, con las preferencias de esta máquina
// (iconos y barra) y su log. Con --dry-run no hay log (no se toca nada) ni barra (no
// se lanza nada que tarde). profile es para la cabecera del log; vacío si el comando no
// usa ninguno.
func startRun(opts ui.Options, profile string) *ui.Run {
	p := newPrinter()
	cfg := applyPreferences(p)
	if !opts.DryRun {
		opts.Bar = cfg.ShowBar()
		if !commandsWithoutLog[opts.Command] {
			opts.LogDir = logDir()
		}
	}
	opts.LogInfo = "dots " + version
	if profile != "" {
		opts.LogInfo += fmt.Sprintf(", perfil %q", profile)
	}
	return p.Start(opts)
}

// applyPreferences lee las preferencias de esta máquina y le pone a p los iconos
// elegidos. Si algo está mal, avisa y sigue con lo de por defecto.
func applyPreferences(p *ui.Printer) config.Config {
	cfg, err := config.Load()
	if err != nil {
		p.Warn(err.Error())
	}
	icons, err := chooseIcons(cfg)
	if err != nil {
		p.Warn(err.Error())
	}
	if icons == config.IconsEmoji {
		p.UseEmoji()
	}
	return cfg
}

// chooseIcons decide los iconos: manda DOTS_ICONS y luego config.yaml. Si no se ha
// elegido nada, o la terminal no puede con los emojis, símbolos. Un DOTS_ICONS que
// no se entiende da error, pero también una elección con la que seguir.
func chooseIcons(cfg config.Config) (string, error) {
	var err error
	if v := os.Getenv(iconsVar); config.ValidIcons(v) {
		return v, nil
	} else if v != "" {
		err = fmt.Errorf("%s tiene que ser %s o %s, no %q; no le hago caso", iconsVar, config.IconsEmoji, config.IconsSymbols, v)
	}
	if cfg.Icons == config.IconsEmoji && ui.CanEmoji() {
		return config.IconsEmoji, err
	}
	return config.IconsSymbols, err
}

// logDir es dónde van los logs. Vacío, y por tanto sin log, si no se sabe el HOME.
func logDir() string {
	dir, err := dirs.State()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "logs")
}

// askIcons enseña una muestra y pregunta si se ven bien los emojis, solo si nadie
// ha elegido todavía y hay alguien delante para contestar. El «sí» se guarda
// siempre; el «no», solo con keepNo.
func askIcons(keepNo bool) {
	if dryRun || assumeYes || os.Getenv(iconsVar) != "" || !newPrinter().OnTerminal() || !ui.CanEmoji() {
		return
	}
	if cfg, err := config.Load(); err != nil || cfg.Icons != "" {
		return // ya elegido; o el fichero está mal, y de eso avisa startRun
	}
	// Directo a la terminal: con «curl … | bash», la entrada normal es el script.
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return
	}
	defer tty.Close()
	if err := askIconsOn(tty, keepNo); err != nil {
		newPrinter().Warn(err.Error())
	}
}

// askIconsOn hace la pregunta de askIcons en tty.
func askIconsOn(tty io.ReadWriter, keepNo bool) error {
	path, err := config.Path()
	if err != nil {
		return err
	}
	fmt.Fprint(tty, `Antes de empezar, una cosa. ¿Ves bien estos iconos, y las barras alineadas?

    ✅ | 📦 | 🔗 | 🚧 | ❌ |
    ·· | ·· | ·· | ·· | ·· |

`)
	in := bufio.NewReader(tty)
	for {
		fmt.Fprint(tty, "[s] sí, usa emojis   [n] no, usa símbolos (✓ = ! ✗)   (Intro = n): ")
		answer, err := in.ReadString('\n')
		if err != nil {
			fmt.Fprintln(tty)
			return nil // sin respuesta: símbolos esta vez, y no se guarda nada
		}
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "s", "si", "sí", "y", "yes":
			fmt.Fprintf(tty, "Vale, con emojis. Si cambias de idea, es «icons» en %s\n\n", path)
			return config.SaveIcons(config.IconsEmoji)
		case "", "n", "no":
			if keepNo {
				fmt.Fprintf(tty, "Vale, con símbolos. Si cambias de idea, es «icons» en %s\n\n", path)
				return config.SaveIcons(config.IconsSymbols)
			}
			fmt.Fprint(tty, "Vale, con símbolos. Te lo vuelvo a preguntar en el próximo «dots update», por si es que falta la fuente.\n\n")
			return nil
		}
	}
}

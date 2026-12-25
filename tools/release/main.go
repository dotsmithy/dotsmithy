// Comando release: las comprobaciones de publicar una versión.
//
// Lo usan dos workflows:
//
//   - publish-version.yml, con «plan»: decide de dónde sale la versión, comprueba que
//     se puede publicar y escribe el resumen que se lee antes de aprobar.
//   - release.yml, con «previous-tag»: dice desde qué tag se cuenta el changelog. Es la
//     misma cuenta que hace el resumen, así que los dos enseñan los mismos cambios.
//
// Ninguno de los dos crea nada: el tag lo pone el workflow, después de la aprobación.
//
// Uso (desde la raíz del repo, con toda la historia y los tags):
//
//	go run ./tools/release plan -version v1.1.0-rc.1 -main <sha>
//	go run ./tools/release previous-tag v1.1.0-rc.1
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"go.kreikol.dev/dotsmithy/internal/version"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		// En Actions sale como anotación, bien visible en la página de la ejecución.
		if os.Getenv("GITHUB_ACTIONS") == "true" {
			fmt.Printf("::error::%s\n", escapeCommand(err.Error()))
		} else {
			fmt.Fprintln(os.Stderr, "ups:", err)
		}
		os.Exit(1)
	}
}

// run reparte entre los subcomandos.
func run(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("dime qué hacer: plan o previous-tag")
	}
	switch args[0] {
	case "plan":
		return runPlan(args[1:], stdout)
	case "previous-tag":
		return runPreviousTag(args[1:], stdout)
	default:
		return fmt.Errorf("no conozco «%s»: usa plan o previous-tag", args[0])
	}
}

// runPlan comprueba la versión y deja el resumen en GITHUB_STEP_SUMMARY y el commit
// elegido en GITHUB_OUTPUT. Fuera de Actions, el resumen sale por pantalla.
func runPlan(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	ver := fs.String("version", "", "versión a publicar (vX.Y.Z, vX.Y.Z-rc.N o vX.Y.Z-beta.<feature>.N)")
	pr := fs.String("pr", "", "número del PR de un hotfix que sale solo")
	mainSHA := fs.String("main", "", "commit de main que se publica")
	repoName := fs.String("repo", "dotsmithy/dotsmithy", "repo de GitHub")
	actor := fs.String("actor", "", "quién lanza la publicación")
	if err := fs.Parse(args); err != nil {
		return err
	}

	p, err := buildPlan(request{Version: *ver, PR: *pr, Main: *mainSHA}, gitRepo{dir: "."}, ghClient{repo: *repoName})
	if err != nil {
		return err
	}
	summary := renderSummary(p, *repoName, *actor)
	if path := os.Getenv("GITHUB_STEP_SUMMARY"); path != "" {
		if err := appendFile(path, summary); err != nil {
			return err
		}
	} else {
		fmt.Fprint(stdout, summary)
	}
	if path := os.Getenv("GITHUB_OUTPUT"); path != "" {
		if err := appendFile(path, "sha="+p.SHA+"\n"); err != nil {
			return err
		}
	}
	fmt.Fprintf(stdout, "%s se puede publicar desde %s (%s)\n", p.Version, p.Source, short(p.SHA))
	return nil
}

// runPreviousTag imprime el tag (o el primer commit, si no hay ninguno) desde el que
// se cuentan los cambios de una versión ya etiquetada.
func runPreviousTag(args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("previous-tag necesita un tag, y solo uno")
	}
	v, err := version.Parse(args[0])
	if err != nil {
		return err
	}
	prev, err := previousRef(gitRepo{dir: "."}, v, args[0])
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, prev)
	return nil
}

// appendFile añade texto a un fichero, como piden GITHUB_OUTPUT y GITHUB_STEP_SUMMARY.
func appendFile(path, text string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

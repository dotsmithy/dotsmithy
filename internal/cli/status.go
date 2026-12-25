package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"go.kreikol.dev/dotsmithy/internal/hooks"
	"go.kreikol.dev/dotsmithy/internal/state"
	"go.kreikol.dev/dotsmithy/internal/ui"
)

// Formatos de salida de status.
const (
	statusFormatText = "text"
	statusFormatEnv  = "env"
	statusFormatJSON = "json"
)

// errNoState es el error de status en una máquina sin «dots init» (y sin flags
// que lo suplan). Va a stderr y sale con código 1, para que un script lo note.
var errNoState = errors.New("esta máquina aún no está montada con dotsmithy: haz «dots init» (o dime el perfil y el contenido con --profile y --content)")

// newStatusCmd construye «dots status»: cuenta qué tiene aplicado esta máquina
// (perfil, máquina, dimensiones, pila de capas y contenido). Es solo lectura.
func newStatusCmd() *cobra.Command {
	var contentDir, profile, format string
	var short bool

	cmd := &cobra.Command{
		Use:   "status",
		Short: "enseña el perfil, las capas y el contenido de esta máquina (solo lectura)",
		Args:  noArgs,
		Long: `status te cuenta cómo está montada esta máquina: qué perfil tiene, qué
máquina es, qué valor toma en cada dimensión, qué capas forman su pila y dónde
está el contenido. Si el contenido es un repo git, también la rama, en qué commit
está, si tienes cambios sin commitear y si te quedan commits por subir. No se
conecta al remoto, así que no sabe si allí hay algo nuevo: eso lo trae «dots
update». No toca nada.

Con --short lo resume en tres líneas.

Con --format eliges la salida: text (por defecto) para leerla tú; env, con
líneas VAR=valor listas para hacer «source» en bash (DOTS_PROFILE, DOTS_MACHINE,
DOTS_PARAM_<DIMENSIÓN>, DOTS_LAYERS, DOTS_CONTENT_DIR y DOTS_VERSION); o json,
un objeto JSON para scripts y otras herramientas.

En una máquina sin «dots init» (y sin --profile), avisa por la salida de error
y termina con código 1, sin escribir nada en la salida normal. Así un script
puede comprobarlo sin tener que leer el texto.

Perfil y contenido se resuelven como en link: flags o el estado local.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if format != statusFormatText && format != statusFormatEnv && format != statusFormatJSON {
				return fmt.Errorf("no conozco el formato %q: usa text, env o json", format)
			}
			if short && format != statusFormatText {
				return fmt.Errorf("--short es para leerlo tú y --format %s para scripts: usa uno de los dos", format)
			}
			info, err := collectStatus(profile, contentDir)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			switch format {
			case statusFormatEnv:
				writeStatusEnv(out, info)
			case statusFormatJSON:
				return writeStatusJSON(out, info)
			default:
				p := ui.NewPrinter(out, cmd.ErrOrStderr(), verbose)
				applyPreferences(p)
				if short {
					writeStatusShort(p, info)
				} else {
					writeStatusText(p, info)
				}
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&contentDir, "content", "", "ruta al repo de contenido (por defecto: la del estado local, o el directorio actual)")
	cmd.Flags().StringVar(&profile, "profile", "", "perfil del que enseñar el estado (por defecto: el del estado local)")
	cmd.Flags().StringVar(&format, "format", statusFormatText, "formato de salida: text, env o json")
	cmd.Flags().BoolVarP(&short, "short", "s", false, "solo lo esencial, en tres líneas")
	return cmd
}

// statusParam es el valor de un perfil en una dimensión. Va en lista, y no en
// mapa, para conservar el orden de las dimensiones del manifiesto.
type statusParam struct {
	Dimension string `json:"dimension"`
	Value     string `json:"value"`
}

// statusGit es el estado del contenido como repo git.
type statusGit struct {
	Branch string `json:"branch"`
	// Commit es el hash completo del commit en el que está el contenido; vacío si el
	// repo aún no tiene ninguno. En texto se enseña abreviado.
	Commit string `json:"commit"`
	// Date es el día de ese commit (AAAA-MM-DD); vacío si no hay commit.
	Date string `json:"date"`
	// Changes es el número de ficheros con cambios sin commitear (incluidos los
	// nuevos sin seguimiento).
	Changes int `json:"changes"`
	// Upstream es la rama remota que sigue la local; vacío si no tiene.
	Upstream string `json:"upstream"`
	// Ahead son los commits locales que aún no están en Upstream.
	Ahead int `json:"ahead"`
}

// statusInfo junta todo lo que enseña status. Los nombres JSON son parte del
// contrato de --format json: no se cambian a la ligera.
type statusInfo struct {
	Version string        `json:"version"`
	Profile string        `json:"profile"`
	Machine string        `json:"machine"`
	Params  []statusParam `json:"params"`
	Layers  []string      `json:"layers"`
	Content string        `json:"content"`
	Remote  string        `json:"remote"`
	// Git es nil si el contenido no es un repo git.
	Git *statusGit `json:"git"`
}

// collectStatus resuelve perfil y contenido (flags o estado local), carga el
// manifiesto y reúne la información de status. Sin perfil por ningún lado,
// devuelve errNoState.
func collectStatus(profile, contentDir string) (*statusInfo, error) {
	st, found, err := state.LoadDefault()
	if err != nil {
		return nil, err
	}
	if profile == "" && !found {
		return nil, errNoState
	}
	profile, contentDir, err = resolveProfileAndContent(profile, contentDir)
	if err != nil {
		return nil, err
	}
	m, err := loadManifestForProfile(contentDir, profile, newPrinter().Warn)
	if err != nil {
		return nil, err
	}
	if abs, err := filepath.Abs(contentDir); err == nil {
		contentDir = abs
	}

	p := m.Profiles[profile]
	info := &statusInfo{
		Version: version,
		Profile: profile,
		Machine: p.Machine,
		Params:  []statusParam{},
		Layers:  m.Stack(profile),
		Content: contentDir,
	}
	for _, dim := range m.Dimensions {
		info.Params = append(info.Params, statusParam{Dimension: dim, Value: p.Params[dim]})
	}
	if isGitRepo(contentDir) {
		info.Git = gitStatus(contentDir)
		info.Remote = gitOutput(contentDir, "remote", "get-url", "origin")
	}
	if info.Remote == "" && found {
		info.Remote = st.Remote
	}
	return info, nil
}

// gitStatus mira la rama, los cambios sin commitear y los commits sin subir del
// contenido. Lo que git no pueda decir (ej. no hay upstream) se queda vacío, sin
// fallar: status es informativo.
func gitStatus(dir string) *statusGit {
	g := &statusGit{
		Branch: gitOutput(dir, "rev-parse", "--abbrev-ref", "HEAD"),
		Commit: gitOutput(dir, "rev-parse", "--verify", "--quiet", "HEAD"),
		// Sin la firma, que se colaría en la salida con log.showSignature activado.
		Date: gitOutput(dir, "log", "-1", "--no-show-signature", "--format=%cs"),
	}
	if porcelain := gitOutput(dir, "status", "--porcelain"); porcelain != "" {
		g.Changes = len(strings.Split(porcelain, "\n"))
	}
	g.Upstream = gitOutput(dir, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	if g.Upstream != "" {
		g.Ahead, _ = strconv.Atoi(gitOutput(dir, "rev-list", "--count", "@{u}..HEAD"))
	}
	return g
}

// gitOutput ejecuta un comando git en dir y devuelve su salida sin espacios al
// final, o "" si falla.
func gitOutput(dir string, args ...string) string {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// writeStatusText escribe la salida para personas: un bloque con lo que es esta
// máquina y otro con el contenido. Lo que está pendiente en git va en líneas propias,
// para que se vea.
func writeStatusText(p *ui.Printer, info *statusInfo) {
	p.Print(func(sh ui.Sheet) string {
		var b strings.Builder
		// La etiqueta se rellena antes de darle color: los códigos no ocupan sitio.
		field := func(label, value string) {
			fmt.Fprintf(&b, "  %s %s\n", sh.Dim(fmt.Sprintf("%-11s", label)), value)
		}

		fmt.Fprintf(&b, "%s\n\n", sh.Title(ui.PhaseName{Name: "dotsmithy " + info.Version, Emoji: "🔨"}))
		fmt.Fprintf(&b, "%s\n", sh.Title(ui.PhaseName{Name: "Máquina", Emoji: "💻"}))
		field("perfil", sh.Strong(info.Profile))
		field("máquina", info.Machine)
		if len(info.Params) > 0 {
			field("dimensiones", paramList(info.Params))
		}
		field("capas", layerList(sh, info.Layers))

		fmt.Fprintf(&b, "\n%s\n", sh.Title(phaseContent))
		field("carpeta", ui.ShortPath(info.Content))
		if info.Remote != "" {
			field("remoto", info.Remote)
		}
		if v := contentVersion(sh, info.Git, " · "); v != "" {
			field("versión", v)
		}
		for _, n := range gitNotes(info.Git) {
			fmt.Fprintf(&b, "  %s\n", sh.Mark(n.state, n.text))
		}
		return b.String()
	})
}

// writeStatusShort escribe lo esencial en tres líneas: versión y perfil, capas, y
// contenido. De git solo cuenta lo pendiente, si hay algo.
func writeStatusShort(p *ui.Printer, info *statusInfo) {
	p.Print(func(sh ui.Sheet) string {
		sep := " " + sh.Dim("·") + " "
		who := "perfil " + sh.Strong(info.Profile)
		if len(info.Params) > 0 {
			who += " " + sh.Dim("("+paramList(info.Params)+")")
		}
		where := []string{ui.ShortPath(info.Content)}
		if v := contentVersion(sh, info.Git, " "); v != "" {
			where = append(where, v)
		}
		where = append(where, shortGitNote(sh, gitNotes(info.Git)))

		return sh.Title(ui.PhaseName{Name: "dotsmithy " + info.Version, Emoji: "🔨"}) + sep + who + "\n" +
			sh.Icon("📚", layerList(sh, info.Layers)) + "\n" +
			sh.Icon(phaseContent.Emoji, strings.Join(where, sep)) + "\n"
	})
}

// paramList escribe las dimensiones como «ux=desktop, identity=work».
func paramList(params []statusParam) string {
	parts := make([]string, 0, len(params))
	for _, p := range params {
		parts = append(parts, p.Dimension+"="+p.Value)
	}
	return strings.Join(parts, ", ")
}

// layerList escribe la pila de capas, de la primera a la que más manda.
func layerList(sh ui.Sheet, layers []string) string {
	return strings.Join(layers, " "+sh.Dim("→")+" ")
}

// contentVersion dice en qué rama y commit está el contenido. Vacío si no es un repo
// git o aún no tiene commits.
func contentVersion(sh ui.Sheet, g *statusGit, sep string) string {
	if g == nil || g.Commit == "" {
		return ""
	}
	return fmt.Sprintf("%s%s%s (%s)", g.Branch, sep, sh.Accent(shortCommit(g.Commit)), g.Date)
}

// gitNote es algo que contar del contenido como repo git.
type gitNote struct {
	state ui.State
	text  string
}

// gitNotes cuenta qué hay pendiente en el contenido como repo git: cambios sin commitear
// y commits por subir. Habla solo de lo de esta máquina: status no hace fetch, así que no
// sabe si en el remoto hay algo nuevo, y el texto no debe darlo a entender.
func gitNotes(g *statusGit) []gitNote {
	if g == nil {
		return []gitNote{{ui.None, "no es un repo git"}}
	}
	var notes []gitNote
	if g.Commit == "" {
		notes = append(notes, gitNote{ui.None, "aún no tiene commits"})
	}
	if g.Changes == 0 {
		notes = append(notes, gitNote{ui.Done, "sin cambios locales"})
	} else {
		notes = append(notes, gitNote{ui.Warn, ui.Count(g.Changes, "fichero", "ficheros") + " con cambios sin commitear"})
	}
	switch {
	case g.Upstream == "":
		notes = append(notes, gitNote{ui.None, "sin rama remota configurada"})
	case g.Ahead > 0:
		notes = append(notes, gitNote{ui.Warn, ui.Count(g.Ahead, "commit", "commits") + " por subir"})
	default:
		notes = append(notes, gitNote{ui.Done, "sin commits por subir"})
	}
	return notes
}

// shortGitNote resume las notas en una: los avisos si los hay, y si no, la última, que
// es la que habla de lo que queda por subir.
func shortGitNote(sh ui.Sheet, notes []gitNote) string {
	var pending []string
	for _, n := range notes {
		if n.state == ui.Warn {
			pending = append(pending, n.text)
		}
	}
	if len(pending) > 0 {
		return sh.Mark(ui.Warn, strings.Join(pending, ", "))
	}
	last := notes[len(notes)-1]
	if last.state == ui.Done {
		return sh.Mark(ui.Done, "nada por subir")
	}
	return sh.Mark(last.state, last.text)
}

// shortCommit abrevia un hash a 7 caracteres, como hace git.
func shortCommit(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}

// writeStatusEnv escribe líneas VAR=valor que se pueden cargar con «source» en
// bash. Las dimensiones usan el mismo nombre de variable que en los hooks.
func writeStatusEnv(w io.Writer, info *statusInfo) {
	kv := func(k, v string) { fmt.Fprintf(w, "%s=%s\n", k, shellQuote(v)) }
	kv("DOTS_PROFILE", info.Profile)
	kv("DOTS_MACHINE", info.Machine)
	for _, p := range info.Params {
		kv(hooks.ParamVar(p.Dimension), p.Value)
	}
	kv("DOTS_LAYERS", strings.Join(info.Layers, " "))
	kv("DOTS_CONTENT_DIR", info.Content)
	kv("DOTS_VERSION", info.Version)
}

// writeStatusJSON escribe la información como un objeto JSON indentado.
func writeStatusJSON(w io.Writer, info *statusInfo) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(info)
}

// shellQuote entrecomilla un valor con comillas simples para que bash lo lea
// tal cual (espacios, $, comillas...). Si dentro hay una comilla
// simple, se cierra el entrecomillado, se escapa la comilla y se vuelve a abrir.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

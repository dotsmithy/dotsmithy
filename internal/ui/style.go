package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

// State es el estado de una línea o de una fase. Cada uno tiene su símbolo.
type State int

const (
	Info    State = iota // información, o lo que haría en dry-run
	Done                 // hecho
	Same                 // ya estaba al día
	New                  // nuevo
	Changed              // cambiado
	Warn                 // aviso: algo ha ido mal, pero se sigue
	Fail                 // error: aquí se ha parado
	None                 // nada que hacer, o sin hacer
)

// Códigos ANSI. Son los colores básicos, así que siguen el tema de la terminal.
const (
	bold   = "\x1b[1m"
	dim    = "\x1b[2m"
	red    = "\x1b[31m"
	green  = "\x1b[32m"
	yellow = "\x1b[33m"
	cyan   = "\x1b[36m"
	reset  = "\x1b[0m"
)

// look es cómo se pinta un estado.
type look struct {
	symbol string
	color  string
}

var looks = map[State]look{
	Info:    {"·", ""},
	Done:    {"✓", green},
	Same:    {"=", dim},
	New:     {"+", green},
	Changed: {"~", yellow},
	Warn:    {"!", yellow},
	Fail:    {"✗", red},
	None:    {"-", dim},
}

// stream es una salida (stdout o stderr) y si admite color.
type stream struct {
	w     io.Writer
	color bool
}

// newStream decide si w admite color: solo en una terminal de verdad, sin
// NO_COLOR y sin TERM=dumb. stdout y stderr se miran por separado, porque puede
// estar redirigida solo una.
func newStream(w io.Writer) stream {
	return stream{w: w, color: isTerminal(w) && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"}
}

// isTerminal indica si w es una terminal.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// paint envuelve s en los estilos dados, si la salida admite color.
func (s stream) paint(text string, styles ...string) string {
	codes := strings.Join(styles, "")
	if !s.color || codes == "" {
		return text
	}
	return codes + text + reset
}

// symbol devuelve el símbolo de un estado, con su color.
func (s stream) symbol(st State) string {
	return s.paint(looks[st].symbol, looks[st].color)
}

// Count escribe una cantidad con su palabra en singular o en plural.
func Count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// formatElapsed escribe una duración como se lee: «3,2 s» o «1 min 48 s».
func formatElapsed(d time.Duration) string {
	// Se redondea a décimas antes de elegir formato, para no escribir «60,0 s».
	d = d.Round(100 * time.Millisecond)
	if d < time.Minute {
		return strings.Replace(fmt.Sprintf("%.1f s", d.Seconds()), ".", ",", 1)
	}
	secs := int(d.Round(time.Second).Seconds())
	return fmt.Sprintf("%d min %d s", secs/60, secs%60)
}

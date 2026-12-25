package ui

import "fmt"

// Sheet da estilo a lo que un comando enseña sin hacer nada, como la ficha de «dots
// status»: datos sueltos, sin fases, resumen ni log. Quien la usa compone el texto, y
// aquí se decide si lleva color y emojis.
type Sheet struct{ s stream }

// Print escribe en la salida normal lo que componga render.
func (p *Printer) Print(render func(sh Sheet) string) {
	fmt.Fprint(p.out.w, render(Sheet{p.out}))
}

// Title es un título, con su emoji si se usan.
func (sh Sheet) Title(n PhaseName) string {
	if sh.s.emoji && n.Emoji != "" {
		return n.Emoji + " " + sh.s.paint(n.Name, bold)
	}
	return sh.s.paint(n.Name, bold)
}

// Icon pone delante de text el emoji, si se usan.
func (sh Sheet) Icon(emoji, text string) string {
	return sh.s.title(PhaseName{Name: text, Emoji: emoji})
}

// Strong destaca un dato.
func (sh Sheet) Strong(text string) string { return sh.s.paint(text, bold) }

// Dim atenúa lo que acompaña: etiquetas y separadores.
func (sh Sheet) Dim(text string) string { return sh.s.paint(text, dim) }

// Accent marca un identificador, como un commit.
func (sh Sheet) Accent(text string) string { return sh.s.paint(text, yellow) }

// Mark es una frase con el icono de su estado delante.
func (sh Sheet) Mark(st State, text string) string { return sh.s.symbol(st) + " " + text }

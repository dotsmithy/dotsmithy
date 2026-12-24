package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/term"
)

// barLines es lo que ocupa la barra: una línea de separación y la de texto.
const barLines = 2

// minBarRows es la altura mínima de la terminal para poner la barra. Con menos,
// estorba más que ayuda.
const minBarRows = 12

// bar es la barra fija del final de la terminal, con la fase en curso.
//
// Funciona como la de apt: se le dice a la terminal que solo haga scroll en las
// líneas de arriba (la región de scroll), y las de abajo quedan quietas. Los
// programas que lanza dots siguen escribiendo directamente en la terminal. La barra
// se repinta entre programa y programa, y al cambiar el tamaño de la ventana.
type bar struct {
	mu     sync.Mutex
	out    stream
	size   func() (cols, rows int, err error)
	cols   int
	rows   int
	active bool // la región de scroll está puesta
	closed bool // ya no se vuelve a poner

	step, title, label string // "[5/8]", "Paquetes" y el programa en marcha
}

// newBar prepara la barra sobre out, o devuelve nil si ahí no se puede poner: hace
// falta una terminal de verdad que entienda las regiones de scroll.
func newBar(out stream) *bar {
	f, ok := out.w.(*os.File)
	if !ok || !isTerminal(f) {
		return nil
	}
	if t := os.Getenv("TERM"); t == "" || t == "dumb" || t == "linux" {
		return nil
	}
	return &bar{out: out, size: func() (int, int, error) { return term.GetSize(int(f.Fd())) }}
}

// set cambia el texto y lo pinta. Si hace falta, pone antes la barra.
func (b *bar) set(step, title, label string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.step, b.title, b.label = step, title, label
	if !b.active {
		b.place("")
		return
	}
	b.send(b.draw())
}

// refresh vuelve a poner la barra tras un programa, por si la ha quitado (los que
// usan la pantalla completa lo hacen).
func (b *bar) refresh() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.place("")
}

// resized recoloca la barra al cambiar el tamaño de la ventana.
func (b *bar) resized() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	// Lo que hay por debajo del cursor es la barra antigua: fuera.
	b.place("\x1b[J")
}

// stop quita la barra y deja la terminal como estaba. Se puede llamar varias veces.
func (b *bar) stop() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	b.remove()
}

// place mide la terminal, reserva las últimas líneas y pinta la barra. extra se
// envía con el cursor ya en su sitio, antes de pintar.
func (b *bar) place(extra string) {
	if b.closed || b.title == "" {
		return
	}
	cols, rows, err := b.size()
	if err != nil || rows < minBarRows {
		b.remove()
		return
	}
	b.cols, b.rows, b.active = cols, rows, true
	// Primero se hace hueco: bajar dos líneas (ESC D, que no toca la columna, por si
	// un programa ha acabado sin salto de línea) hace scroll si el cursor está al
	// final. Fijar la región mueve el cursor, así que se guarda y se recupera (ESC 7
	// y ESC 8), y se vuelve a subir lo bajado.
	b.send(strings.Repeat("\x1bD", barLines) +
		fmt.Sprintf("\x1b7\x1b[1;%dr\x1b8\x1b[%dA", rows-barLines, barLines) +
		extra + b.draw())
}

// remove quita la región de scroll y borra las líneas de la barra.
func (b *bar) remove() {
	if !b.active {
		return
	}
	b.active = false
	b.send(fmt.Sprintf("\x1b7\x1b[r\x1b[%d;1H\x1b[J\x1b8", b.rows-barLines+1))
}

// draw devuelve lo que pinta la barra, dejando el cursor donde estaba. Va sin
// ajuste de línea (?7l) para que un texto largo no se salga de la suya.
func (b *bar) draw() string {
	head := b.step + " " + b.title
	text := b.out.paint(b.step, cyan) + " " + b.out.paint(b.title, bold)
	if room := b.cols - textWidth(head) - 3; b.label != "" && room > 1 {
		text += b.out.paint(" · "+truncate(b.label, room), dim)
	}
	return fmt.Sprintf("\x1b7\x1b[?7l\x1b[%d;1H\x1b[2K%s\x1b[%d;1H\x1b[2K%s\x1b[?7h\x1b8",
		b.rows-1, b.out.paint(strings.Repeat("─", b.cols), dim), b.rows, text)
}

// send lo escribe todo de una vez, para que no se cuele nada en medio.
func (b *bar) send(s string) { _, _ = io.WriteString(b.out.w, s) }

// runeWidth es cuántas columnas ocupa r. Basta con distinguir los emojis que usa
// dots; lo que se quede corto lo corta la terminal.
func runeWidth(r rune) int {
	if r >= 0x1F000 || (r >= 0x2600 && r <= 0x27BF && r != '✓' && r != '✗') {
		return 2
	}
	return 1
}

func textWidth(s string) int {
	n := 0
	for _, r := range s {
		n += runeWidth(r)
	}
	return n
}

// truncate deja s en una línea de como mucho width columnas, con «…» si se corta.
func truncate(s string, width int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	if textWidth(s) <= width {
		return s
	}
	var out strings.Builder
	used := 0
	for _, r := range s {
		if used += runeWidth(r); used > width-1 {
			break
		}
		out.WriteRune(r)
	}
	return out.String() + "…"
}

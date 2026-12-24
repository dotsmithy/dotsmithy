package ui

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// miniTerm es una terminal en miniatura: entiende lo justo (texto, saltos de línea,
// región de scroll y lo que usa la barra) para comprobar qué se vería.
type miniTerm struct {
	cols, rows   int
	cells        [][]rune
	x, y         int
	savedX       int
	savedY       int
	top, bottom  int // región de scroll, desde 0
	noWrap       bool
	unknownSeqs  []string
	scrolledAway []string // líneas que han salido por arriba
}

func newMiniTerm(cols, rows int) *miniTerm {
	m := &miniTerm{cols: cols, rows: rows, bottom: rows - 1}
	for range rows {
		m.cells = append(m.cells, blankLine(cols))
	}
	return m
}

func blankLine(cols int) []rune { return []rune(strings.Repeat(" ", cols)) }

// index baja una línea y, si está al final de la región, hace scroll en ella.
func (m *miniTerm) index() {
	switch {
	case m.y == m.bottom:
		m.scrolledAway = append(m.scrolledAway, strings.TrimRight(string(m.cells[m.top]), " "))
		copy(m.cells[m.top:m.bottom], m.cells[m.top+1:m.bottom+1])
		m.cells[m.bottom] = blankLine(m.cols)
	case m.y < m.rows-1:
		m.y++
	}
}

func (m *miniTerm) Write(b []byte) (int, error) {
	in := []rune(string(b))
	for i := 0; i < len(in); i++ {
		switch r := in[i]; {
		case r == '\n':
			m.x = 0
			m.index()
		case r == '\r':
			m.x = 0
		case r == '\x1b' && in[i+1] == '[':
			j := i + 2
			for in[j] < '@' || in[j] > '~' {
				j++
			}
			m.csi(string(in[i+2:j]), in[j])
			i = j
		case r == '\x1b':
			i++
			switch in[i] {
			case 'D':
				m.index()
			case '7':
				m.savedX, m.savedY = m.x, m.y
			case '8':
				m.x, m.y = m.savedX, m.savedY
			default:
				m.unknownSeqs = append(m.unknownSeqs, string(in[i]))
			}
		default:
			if m.x >= m.cols {
				if m.noWrap {
					m.x = m.cols - 1
				} else {
					m.x = 0
					m.index()
				}
			}
			m.cells[m.y][m.x] = r
			m.x++
		}
	}
	return len(b), nil
}

func (m *miniTerm) csi(args string, final rune) {
	n := func(i, def int) int {
		parts := strings.Split(args, ";")
		if i < len(parts) {
			if v, err := strconv.Atoi(parts[i]); err == nil {
				return v
			}
		}
		return def
	}
	switch final {
	case 'r':
		m.top, m.bottom, m.x, m.y = n(0, 1)-1, n(1, m.rows)-1, 0, 0
	case 'H':
		m.y, m.x = n(0, 1)-1, n(1, 1)-1
	case 'A':
		m.y = max(0, m.y-n(0, 1))
	case 'K':
		m.cells[m.y] = blankLine(m.cols)
	case 'J':
		copy(m.cells[m.y][m.x:], blankLine(m.cols-m.x))
		for y := m.y + 1; y < m.rows; y++ {
			m.cells[y] = blankLine(m.cols)
		}
	case 'h', 'l':
		m.noWrap = final == 'l'
	default:
		m.unknownSeqs = append(m.unknownSeqs, args+string(final))
	}
}

// line devuelve la línea y (desde 0), sin espacios al final.
func (m *miniTerm) line(y int) string { return strings.TrimRight(string(m.cells[y]), " ") }

// text devuelve todo lo que se ha escrito: lo que ya salió por arriba y lo visible.
func (m *miniTerm) text() string {
	lines := append([]string{}, m.scrolledAway...)
	for y := range m.rows {
		lines = append(lines, m.line(y))
	}
	return strings.Join(lines, "\n")
}

// testBar crea una barra sobre una terminal en miniatura.
func testBar(cols, rows int) (*bar, *miniTerm) {
	m := newMiniTerm(cols, rows)
	return &bar{out: stream{w: m}, size: func() (int, int, error) { return m.cols, m.rows, nil }}, m
}

// writeLines escribe las líneas from..to en la terminal, como haría un programa.
func writeLines(m *miniTerm, from, to int) {
	for i := from; i <= to; i++ {
		fmt.Fprintf(m, "línea %d\n", i)
	}
}

// wantLines comprueba que las líneas 1..n han salido enteras, en orden y una vez.
func wantLines(t *testing.T, m *miniTerm, n int) {
	t.Helper()
	var got []string
	for _, l := range strings.Split(m.text(), "\n") {
		if strings.HasPrefix(l, "línea ") {
			got = append(got, l)
		}
	}
	for i := 1; i <= n; i++ {
		if len(got) != n || got[i-1] != fmt.Sprintf("línea %d", i) {
			t.Fatalf("quiero las líneas 1 a %d seguidas; tengo %d: %q", n, len(got), got)
		}
	}
}

func TestBarraSeQuedaFijaYNoSeComeNada(t *testing.T) {
	// Con el cursor arriba, en medio y ya al final de la pantalla.
	for _, before := range []int{0, 5, 11, 40} {
		b, m := testBar(40, 12)
		writeLines(m, 1, before)
		b.set("[5/8]", "Paquetes", "sudo dnf install -y tmux")
		writeLines(m, before+1, before+30)

		if got := m.line(11); got != "[5/8] Paquetes · sudo dnf install -y tm…" {
			t.Errorf("con %d líneas antes: la barra dice %q", before, got)
		}
		if got := m.line(10); got != strings.Repeat("─", 40) {
			t.Errorf("con %d líneas antes: la separación es %q", before, got)
		}
		b.refresh()
		b.set("[6/8]", "Hooks", "")
		writeLines(m, before+31, before+33)
		b.stop()
		writeLines(m, before+34, before+36)

		wantLines(t, m, before+36)
		if strings.Contains(m.text(), "Hooks") || strings.Contains(m.text(), "─") {
			t.Errorf("al quitarla no debería quedar rastro de la barra:\n%s", m.text())
		}
		if m.top != 0 || m.bottom != 11 {
			t.Errorf("la región de scroll debería volver a ser toda la pantalla; es %d-%d", m.top, m.bottom)
		}
		if len(m.unknownSeqs) > 0 {
			t.Errorf("secuencias que no conozco: %q", m.unknownSeqs)
		}
	}
}

func TestBarraVuelveSiUnProgramaLaQuita(t *testing.T) {
	b, m := testBar(40, 12)
	b.set("[4/8]", "Hooks", "x.sh")
	writeLines(m, 1, 20)
	// Un programa a pantalla completa suelta la región y deja el cursor al final.
	fmt.Fprint(m, "\x1b[r\x1b[12;1H")
	b.refresh()
	writeLines(m, 21, 25)
	if got := m.line(11); got != "[4/8] Hooks · x.sh" {
		t.Errorf("la barra debería haber vuelto; hay %q", got)
	}
}

func TestBarraRespetaUnaLineaSinTerminar(t *testing.T) {
	b, m := testBar(40, 12)
	b.set("[4/8]", "Hooks", "x.sh")
	writeLines(m, 1, 20)
	fmt.Fprint(m, "sin salto")
	b.refresh()
	fmt.Fprint(m, "|sigue\n")
	if !strings.Contains(m.text(), "sin salto|sigue") {
		t.Errorf("se ha perdido la línea a medias:\n%s", m.text())
	}
}

func TestBarraNoSaleEnUnaTerminalBaja(t *testing.T) {
	b, m := testBar(40, minBarRows-1)
	b.set("[4/8]", "Hooks", "x.sh")
	if b.active || strings.TrimSpace(m.text()) != "" {
		t.Errorf("no cabe, no debería pintarse:\n%s", m.text())
	}
}

func TestBarraSoloEnUnaTerminal(t *testing.T) {
	if newBar(newStream(&strings.Builder{})) != nil {
		t.Error("sin terminal no debería haber barra")
	}
	// Una barra nil vale: no hace nada.
	var b *bar
	b.set("", "x", "")
	b.refresh()
	b.resized()
	b.stop()
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		in    string
		width int
		want  string
	}{
		{"corto", 10, "corto"},
		{"demasiado largo", 6, "demas…"},
		{"a\nb\x1b", 10, "a b "},
		{"📦📦📦", 5, "📦📦…"},
	}
	for _, c := range cases {
		if got := truncate(c.in, c.width); got != c.want {
			t.Errorf("truncate(%q, %d): quiero %q, tengo %q", c.in, c.width, c.want, got)
		}
	}
}

package ui

import (
	"bytes"
	"testing"
)

func TestSheet(t *testing.T) {
	render := func(sh Sheet) string {
		return sh.Title(PhaseName{"Contenido", "📥"}) + "|" + sh.Icon("📚", "capas") + "|" +
			sh.Dim("x") + sh.Accent("y") + sh.Strong("z") + "|" + sh.Mark(Warn, "ojo")
	}
	for _, tc := range []struct {
		name         string
		color, emoji bool
		want         string
	}{
		{"sin nada", false, false, "Contenido|capas|xyz|! ojo"},
		{"con emojis", false, true, "📥 Contenido|📚 capas|xyz|🚧 ojo"},
		{"con color", true, false, bold + "Contenido" + reset + "|capas|" + dim + "x" + reset +
			yellow + "y" + reset + bold + "z" + reset + "|" + yellow + "!" + reset + " ojo"},
	} {
		var out bytes.Buffer
		p := NewPrinter(&out, &out, false)
		p.out.color, p.out.emoji = tc.color, tc.emoji
		p.Print(render)
		if got := out.String(); got != tc.want {
			t.Errorf("%s:\n tengo %q\nquiero %q", tc.name, got, tc.want)
		}
	}
}

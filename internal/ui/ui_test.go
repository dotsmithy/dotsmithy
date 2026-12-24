package ui

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// names crea nombres de fase sin emoji.
func names(list ...string) []PhaseName {
	var out []PhaseName
	for _, n := range list {
		out = append(out, PhaseName{Name: n})
	}
	return out
}

// fakePrinter crea un Printer sobre buffers, con un reloj parado: todo pasa 1,5 s
// después de Start.
func fakePrinter(verbose bool) (p *Printer, out, errw *bytes.Buffer) {
	out, errw = &bytes.Buffer{}, &bytes.Buffer{}
	p = NewPrinter(out, errw, verbose)
	start := time.Unix(0, 0)
	started := false
	p.now = func() time.Time {
		if !started {
			started = true
			return start
		}
		return start.Add(1500 * time.Millisecond)
	}
	return p, out, errw
}

func wantOutput(t *testing.T, got, want string) {
	t.Helper()
	if want = strings.TrimPrefix(want, "\n"); got != want {
		t.Errorf("salida inesperada:\n--- quiero\n%s\n--- tengo\n%s", want, got)
	}
}

func TestRunQueVaBien(t *testing.T) {
	p, out, errw := fakePrinter(false)
	run := p.Start(Options{Command: "dots update", Phases: names("Enlaces", "Paquetes"), Success: "todo aplicado"})

	ph := run.Next()
	ph.Line(New, "/a -> /b")
	ph.Same("/c")
	ph.Same("/d")
	ph.SameTotal()
	ph.End(Done, "1 nuevo, 2 ya al día")
	run.Next().Nothing("no hay ninguno")

	if err := run.Finish(nil); err != nil {
		t.Fatal(err)
	}
	wantOutput(t, out.String(), `
[1/2] Enlaces
  + /a -> /b
  = 2 ya al día

[2/2] Paquetes
  - no hay ninguno

── Resumen de dots update ──
  ✓ Enlaces                1 nuevo, 2 ya al día
  - Paquetes               no hay ninguno

listo: todo aplicado en 1,5 s.
`)
	if errw.Len() != 0 {
		t.Errorf("si va bien no debería salir nada por stderr: %s", errw)
	}
}

func TestRunQueFalla(t *testing.T) {
	p, out, errw := fakePrinter(false)
	run := p.Start(Options{Command: "dots update", Phases: names("Enlaces", "Hooks", "Paquetes"), Hint: "vuelve a lanzarlo"})
	run.Next().End(Same, "3 ya al día")
	cause := run.Next().Block("20-roto.sh", func() error { return exec.Command("false").Run() })

	err := run.Finish(cause)
	if !errors.Is(err, cause) {
		t.Fatalf("Finish debería conservar el error original; tengo %v", err)
	}
	p.Failure(err)
	wantOutput(t, out.String(), `
[1/3] Enlaces

[2/3] Hooks
  ┌ 20-roto.sh
  └ ✗ ha fallado (exit status 1)

── Resumen de dots update ──
  = Enlaces                3 ya al día
  ✗ Hooks                  ha fallado
  - Paquetes               sin hacer

`)
	wantOutput(t, errw.String(), `
ups, algo ha fallado en la fase 2 de 3 (Hooks), a los 1,5 s:
exit status 1
vuelve a lanzarlo
`)
}

func TestRunQueFallaEnLaPrimeraFaseNoSugiereRepetir(t *testing.T) {
	p, _, errw := fakePrinter(false)
	run := p.Start(Options{Phases: names("Contenido", "Enlaces"), Hint: "vuelve a lanzarlo"})
	run.Next()
	p.Failure(run.Finish(errors.New("sin red")))
	if strings.Contains(errw.String(), "vuelve a lanzarlo") {
		t.Errorf("no hay nada hecho todavía, sobra el consejo:\n%s", errw)
	}
}

func TestAvisosNoHacenFallarPeroSeVen(t *testing.T) {
	p, out, errw := fakePrinter(false)
	run := p.Start(Options{Command: "dots update", Phases: names("Contenido", "Externals")})
	ph := run.Next()
	run.Warn("tienes hooks en la raíz")
	ph.End(Same, "sin cambios")
	ph = run.Next()
	ph.Line(Warn, "~/x: clone falló")
	ph.Detail("fatal: uno\nfatal: dos")
	ph.End(Same, "1 ha fallado")
	run.Advise("Prueba otra vez.")

	if err := run.Finish(nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"  ! ~/x: clone falló\n      fatal: uno\n      fatal: dos\n",
		"  ! Contenido              sin cambios\n",
		"  ! Externals              1 ha fallado\n",
		"listo, pero con 2 avisos, en 1,5 s. Prueba otra vez.\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("falta %q en:\n%s", want, out)
		}
	}
	wantOutput(t, errw.String(), "  ! tienes hooks en la raíz\n")
}

func TestUnaSolaFaseNoLlevaNumeroNiTabla(t *testing.T) {
	p, out, _ := fakePrinter(false)
	run := p.Start(Options{Command: "dots link", Phases: names("Enlaces")})
	run.Next().End(Done, "1 nuevo")
	_ = run.Finish(nil)
	wantOutput(t, out.String(), "Enlaces\n\nlisto: 1 nuevo, en 1,5 s.\n")

	// Y si falla, el error sale tal cual, sin decir la fase.
	p, _, errw := fakePrinter(false)
	run = p.Start(Options{Phases: names("Enlaces")})
	run.Next()
	p.Failure(run.Finish(errors.New("hay 1 conflicto")))
	wantOutput(t, errw.String(), "ups, algo ha fallado: hay 1 conflicto\n")
}

func TestDryRunLoDiceAlEmpezarYAlAcabar(t *testing.T) {
	p, out, _ := fakePrinter(false)
	run := p.Start(Options{Command: "dots init", Phases: names("Contenido", "Enlaces"), DryRun: true})
	run.Next().End(Info, "lo clonaría")
	run.Skip("no puedo previsualizarlo")
	_ = run.Finish(nil)
	wantOutput(t, out.String(), `
dry-run: te enseño lo que haría, sin tocar nada.

[1/2] Contenido

── Resumen de dots init (dry-run, no he tocado nada) ──
  · Contenido              lo clonaría
  - Enlaces                no puedo previsualizarlo

dry-run: no he tocado nada.
`)
}

func TestVerboseEnsenaLoQueYaEstaba(t *testing.T) {
	p, out, _ := fakePrinter(true)
	ph := p.Start(Options{Phases: names("Enlaces")}).Next()
	ph.Same("/c")
	ph.SameTotal()
	wantOutput(t, out.String(), "Enlaces\n  = /c\n  = 1 ya al día\n")
	if ph.Count(Same) != 1 {
		t.Errorf("SameTotal no debería alterar el recuento; tengo %d", ph.Count(Same))
	}
}

func TestFaseNilNoEscribePeroEjecuta(t *testing.T) {
	var ph *Phase
	ran := false
	if err := ph.Block("x", func() error { ran = true; return nil }); err != nil || !ran {
		t.Errorf("Block debería ejecutar igual; ran=%v err=%v", ran, err)
	}
	ph.Line(New, "x")
	ph.Same("x")
	ph.SameTotal()
	ph.Tally(New)
	ph.Detail("x")
	ph.Raw("x")
	ph.Nothing("x")
}

func TestSinTerminalNoHayColor(t *testing.T) {
	// Un fichero y /dev/null no son terminales, aunque /dev/null sea un dispositivo.
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	if newStream(null).color || newStream(&bytes.Buffer{}).color {
		t.Error("solo debería haber color en una terminal")
	}
}

func TestElColorSoloRefuerza(t *testing.T) {
	plain, colored := stream{}, stream{color: true}
	for st, l := range looks {
		if got := plain.symbol(st); got != l.symbol {
			t.Errorf("sin color quiero %q, tengo %q", l.symbol, got)
		}
		if got := colored.symbol(st); !strings.Contains(got, l.symbol) {
			t.Errorf("con color debería seguir el símbolo %q; tengo %q", l.symbol, got)
		}
	}
	if got := colored.paint("x", bold, red); got != "\x1b[1m\x1b[31mx\x1b[0m" {
		t.Errorf("paint: tengo %q", got)
	}
}

func TestFormatElapsed(t *testing.T) {
	cases := map[time.Duration]string{
		3240 * time.Millisecond:  "3,2 s",
		59960 * time.Millisecond: "1 min 0 s",
		108 * time.Second:        "1 min 48 s",
	}
	for d, want := range cases {
		if got := formatElapsed(d); got != want {
			t.Errorf("formatElapsed(%v): quiero %q, tengo %q", d, want, got)
		}
	}
}
